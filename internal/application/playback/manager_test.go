package playback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagerLifecycle(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "original")
	publish, finish := filepath.Join(dir, "publish"), filepath.Join(dir, "finish")
	t.Setenv("PLAYBACK_TEST_PUBLISH", publish)
	t.Setenv("PLAYBACK_TEST_FINISH", finish)
	fakeFFmpeg(t, dir, `
while [ ! -f "$PLAYBACK_TEST_PUBLISH" ]; do sleep 0.02; done
printf 'video' > segment-000000.ts
printf '#EXTM3U\nsegment-000000.ts\n' > index.m3u8
while [ ! -f "$PLAYBACK_TEST_FINISH" ]; do sleep 0.02; done
printf '#EXT-X-ENDLIST\n' >> index.m3u8
`)
	m := testManager(t, dir)
	m.limits.running = 1
	m.limits.jobs = 1

	id := start(t, m, "recording", source)
	if status, ok := m.Status(id); !ok || status.State != StatePreparing {
		t.Fatalf("initial status = %+v, %v", status, ok)
	}
	if duplicate := start(t, m, "recording", source); duplicate == id || jobDir(t, m, duplicate) != jobDir(t, m, id) {
		t.Fatal("duplicate start did not get a distinct viewer for the same encode")
	}
	if _, err := m.Start("other", []string{source}); !errors.Is(err, ErrBusy) {
		t.Fatalf("second recording during encode = %v, want ErrBusy", err)
	}
	assertMissing(t, m, id, playlistName)

	writeFile(t, publish, "")
	awaitState(t, m, id, StatePlayable)
	if got := readMedia(t, m, id, playlistName); strings.Contains(got, "#EXT-X-ENDLIST") {
		t.Fatalf("playlist ended during encode: %s", got)
	}
	for _, name := range []string{"../" + playlistName, "./" + playlistName, "/" + playlistName, firstSegment + ".tmp", "segment-0.ts", "segment-999999.ts", "input.concat"} {
		assertMissing(t, m, id, name)
	}
	assertMissing(t, m, "unknown-job", playlistName)

	writeFile(t, finish, "")
	awaitState(t, m, id, StateComplete)
	if duplicate := start(t, m, "recording", source); duplicate == id || jobDir(t, m, duplicate) != jobDir(t, m, id) {
		t.Fatal("completed output was not reused for a distinct viewer")
	}
	previousDir := jobDir(t, m, id)
	writeFile(t, source, "replaced with different size")
	replacement := start(t, m, "recording", source)
	if replacement == id {
		t.Fatal("changed input reused stale output")
	}
	if _, ok := m.Status(id); ok {
		t.Fatal("retained job limit did not evict previous job")
	}
	assertRemoved(t, previousDir)
	awaitState(t, m, replacement, StateComplete)
	replacementDir := jobDir(t, m, replacement)
	m.Shutdown()
	assertMissing(t, m, replacement, playlistName)
	assertRemoved(t, replacementDir)
}

func TestReleaseStopsEncoderWhenLastViewerLeaves(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	fakeFFmpeg(t, dir, `touch running; exec /bin/sleep 120`)
	m := testManager(t, dir)
	first := start(t, m, "recording", source)
	second := start(t, m, "recording", source)
	encodeDir := jobDir(t, m, first)
	waitFor(t, func() bool {
		_, err := os.Stat(filepath.Join(encodeDir, "running"))
		return err == nil
	}, "fake encoder did not start")

	if m.Release(first) != nil {
		t.Fatal("releasing one of two viewers stopped the encoder")
	}
	if m.Release(first) != nil {
		t.Fatal("releasing the same viewer again stopped the encoder")
	}
	if _, ok := m.Status(first); ok {
		t.Fatal("released viewer can still access playback")
	}
	if status, ok := m.Status(second); !ok || status.State != StatePreparing {
		t.Fatalf("remaining viewer lost its encode: %+v, %v", status, ok)
	}
	stopped := m.Release(second)
	if stopped == nil {
		t.Fatal("last viewer did not cancel the encode")
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("encoder did not stop promptly")
	}
	assertRemoved(t, encodeDir)
}

func TestRadioPublishesBeforeConversionCompletes(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	probe := `#!/bin/sh
case " $* " in
    *" format=duration "*) printf '120\n' ;;
    *) printf '%s\n' '{"streams":[{"index":0,"codec_type":"audio","codec_name":"aac_latm","channels":2,"sample_rate":"48000","channel_layout":"stereo","time_base":"1/90000"}]}' ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(probe), 0700); err != nil {
		t.Fatal(err)
	}
	fakeFFmpeg(t, dir, `
printf 'audio' > segment-000000.ts
printf '#EXTM3U\n#EXTINF:4,\nsegment-000000.ts\n' > index.m3u8
exec /bin/sleep 120
`)
	m := testManager(t, dir)
	viewer := start(t, m, "radio", source)
	awaitState(t, m, viewer, StatePlayable)
	if status, _ := m.Status(viewer); !status.AudioOnly || status.Duration != 120 {
		t.Fatalf("radio did not publish its full timeline while converting: %+v", status)
	}
	if got := readMedia(t, m, viewer, firstSegment); got != "audio" {
		t.Fatalf("could not read the first audio segment: %q", got)
	}
	if done := m.Release(viewer); done == nil {
		t.Fatal("leaving did not cancel the unfinished radio conversion")
	} else {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("radio conversion did not stop promptly")
		}
	}
}

func TestSeekSwitchesOnlyOneViewerAndReusesItsSlot(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	fakeFFmpeg(t, dir, `
printf 'video' > segment-000000.ts
printf '#EXTM3U\nsegment-000000.ts\n' > index.m3u8
exec /bin/sleep 120
`)
	m := testManager(t, dir)
	m.limits.jobs = 2
	first := start(t, m, "recording", source)
	second := start(t, m, "recording", source)
	awaitState(t, m, first, StatePlayable)
	original := jobDir(t, m, first)
	m.mu.Lock()
	m.findViewer(first).timeline = &timeline{parts: []float64{90}, total: 90}
	m.mu.Unlock()
	if err := m.Seek(first, 90); !errors.Is(err, ErrSeek) {
		t.Fatalf("seek at end = %v, want ErrSeek", err)
	}
	if err := m.Seek(first, 60); err != nil {
		t.Fatal(err)
	}
	awaitState(t, m, first, StatePlayable)
	status, _ := m.Status(first)
	if status.Offset != 60 || status.Duration != 90 || status.Version == "" {
		t.Fatalf("wrong replacement stream: %+v", status)
	}
	if status, _ := m.Status(second); status.State != StatePlayable || status.Version != "" {
		t.Fatalf("seek interrupted the other viewer: %+v", status)
	}
	assertMissing(t, m, first, playlistName)
	file, err := m.OpenMediaVersion(first, status.Version, playlistName)
	if err != nil {
		t.Fatal(err)
	}
	_ = file.Close()

	firstReplacement := jobDir(t, m, first)
	if err := m.Seek(first, 10); err != nil {
		t.Fatal(err)
	}
	awaitState(t, m, first, StatePlayable)
	assertRemoved(t, firstReplacement)
	f, err := m.OpenMediaVersion(first, status.Version, playlistName)
	if f != nil {
		_ = f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old version accepted: %v", err)
	}
	current := jobDir(t, m, first)
	if done := m.Release(first); done == nil {
		t.Fatal("release did not cancel the replacement")
	} else {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("replacement did not stop promptly")
		}
	}
	assertRemoved(t, current)
	if jobDir(t, m, second) != original {
		t.Fatal("the other viewer lost its original stream")
	}
}

func TestAbandonedViewerCancelsEncoder(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	fakeFFmpeg(t, dir, `exec /bin/sleep 120`)
	m := testManager(t, dir)
	id := start(t, m, "recording", source)
	encodeDir := jobDir(t, m, id)
	m.mu.Lock()
	m.findViewer(id).viewers[id] = time.Now().Add(-activeViewerIdle)
	m.mu.Unlock()
	waitFor(t, func() bool {
		_, err := os.Stat(encodeDir)
		return errors.Is(err, os.ErrNotExist)
	}, "abandoned viewer's encoder did not stop")
}

func TestManagerFailureAndShutdown(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	m := testManager(t, dir)
	t.Setenv("PATH", dir)
	if _, err := m.Start("recording", []string{source}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("missing FFmpeg = %v, want ErrUnavailable", err)
	}
	entries, err := filepath.Glob(filepath.Join(dir, "vdradmin-playback-*"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("missing encoder created directories: %v, %v", entries, err)
	}
	fakeFFmpeg(t, dir, `printf 'invalid input\n' >&2; exit 1`)
	for _, invalid := range []string{"relative.ts", dir, filepath.Join(dir, "with\nnewline.ts")} {
		if _, err := m.Start("recording", []string{invalid}); err == nil {
			t.Fatalf("accepted invalid source %q", invalid)
		}
	}
	id := start(t, m, "recording", source)
	awaitState(t, m, id, StateFailed)
	assertRemoved(t, jobDir(t, m, id))
	assertMissing(t, m, id, playlistName)

	running := filepath.Join(dir, "running")
	t.Setenv("PLAYBACK_TEST_RUNNING", running)
	fakeFFmpeg(t, dir, `printf '%s' "$$" > "$PLAYBACK_TEST_RUNNING"; exec /bin/sleep 120`)
	retry := start(t, m, "recording", source)
	if retry == id {
		t.Fatal("failed job was reused")
	}
	waitFor(t, func() bool {
		_, err := os.Stat(running)
		return err == nil
	}, "fake encoder did not start")
	runningDir := jobDir(t, m, retry)
	done := make(chan struct{})
	go func() { m.Shutdown(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not stop active FFmpeg")
	}
	assertRemoved(t, runningDir)
	if _, ok := m.Status(retry); ok {
		t.Fatal("active job still retained after shutdown")
	}
}

func TestBudgetCountsTemporaryFiles(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	fakeFFmpeg(t, dir, `
dd if=/dev/zero of=segment-000001.ts.tmp bs=1024 count=8 2>/dev/null
exec /bin/sleep 120
`)
	m := testManager(t, dir)
	m.limits.bytes = 4096
	id := start(t, m, "recording", source)
	awaitState(t, m, id, StateFailed)
	assertRemoved(t, jobDir(t, m, id))
}

func TestManagerEvictsExpiredJobs(t *testing.T) {
	dir := scratchDir(t)
	source := filepath.Join(dir, "source.ts")
	writeFile(t, source, "source")
	fakeFFmpeg(t, dir, `
printf 'video' > segment-000000.ts
printf '#EXTM3U\nsegment-000000.ts\n#EXT-X-ENDLIST\n' > index.m3u8
`)
	m := testManager(t, dir)
	idle := start(t, m, "idle", source)
	old := start(t, m, "old", source)
	awaitState(t, m, idle, StateComplete)
	awaitState(t, m, old, StateComplete)
	idleDir, oldDir := jobDir(t, m, idle), jobDir(t, m, old)
	m.mu.Lock()
	m.findViewer(idle).accessed = time.Now().Add(-m.limits.idle)
	m.findViewer(old).started = time.Now().Add(-m.limits.age)
	m.mu.Unlock()
	waitFor(t, func() bool {
		_, idleErr := os.Stat(idleDir)
		_, oldErr := os.Stat(oldDir)
		return errors.Is(idleErr, os.ErrNotExist) && errors.Is(oldErr, os.ErrNotExist)
	}, "monitor did not remove idle and old jobs")
	assertMissing(t, m, idle, playlistName)
	assertMissing(t, m, old, playlistName)
}

func TestFFmpegMultiFileRecording(t *testing.T) {
	for _, executable := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(executable); err != nil {
			t.Skipf("%s is not installed", executable)
		}
	}
	dir := scratchDir(t)
	paths := []string{filepath.Join(dir, "01 'first'.ts"), filepath.Join(dir, "02 second.ts")}
	for i, path := range paths {
		runTool(t, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x96:rate=25",
			"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=%d:sample_rate=48000", 440+220*i),
			"-t", "5.2", "-c:v", "mpeg2video", "-flags", "+ilme+ildct", "-vf", "setfield=tff",
			"-g", "12", "-c:a", "mp2", "-f", "mpegts", path)
	}
	m := testManager(t, dir)
	started := time.Now()
	id := start(t, m, "recording", paths...)
	awaitState(t, m, id, StateComplete)
	if elapsed := time.Since(started); elapsed < 5*time.Second {
		t.Fatalf("10 seconds of MPEG-2 were encoded without pacing (took %s)", elapsed)
	}
	if status, _ := m.Status(id); status.Duration < 10 || status.Duration > 11 {
		t.Fatalf("wrong full timeline for two 5.2-second parts: %+v", status)
	}
	manifest := readMedia(t, m, id, playlistName)
	for _, tag := range []string{"#EXT-X-PLAYLIST-TYPE:EVENT", "#EXT-X-INDEPENDENT-SEGMENTS", "#EXT-X-ENDLIST"} {
		if !strings.Contains(manifest, tag) {
			t.Fatalf("manifest missing %s:\n%s", tag, manifest)
		}
	}
	if count := strings.Count(manifest, "#EXTINF:"); count != 3 {
		t.Fatalf("wanted 3 segments spanning both 5.2-second input files, got %d:\n%s", count, manifest)
	}
	for i := range 3 {
		name := fmt.Sprintf("segment-%06d.ts", i)
		if !strings.Contains(manifest, "\n"+name+"\n") {
			t.Fatalf("manifest missing %s:\n%s", name, manifest)
		}
		f, err := m.OpenMedia(id, name)
		if err != nil {
			t.Fatal(err)
		}
		path := f.Name()
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		probeSegment(t, path)
		output := runTool(t, "ffmpeg", "-v", "error", "-xerror", "-i", path, "-ss", "0.5",
			"-map", "0:v:0", "-frames:v", "1", "-f", "framecrc", "-")
		if !strings.Contains(string(output), "\n0,") {
			t.Fatalf("seek did not decode a video frame in %s:\n%s", path, output)
		}
	}
	output := runTool(t, "ffmpeg", "-v", "error", "-xerror", "-ss", "8.5",
		"-i", filepath.Join(jobDir(t, m, id), playlistName), "-map", "0:v:0", "-frames:v", "1", "-f", "framecrc", "-")
	if !strings.Contains(string(output), "\n0,") {
		t.Fatalf("playlist seek past the source-file boundary did not decode a video frame:\n%s", output)
	}
}

func TestFFmpegCopiesCompatibleVideo(t *testing.T) {
	for _, executable := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(executable); err != nil {
			t.Skipf("%s is not installed", executable)
		}
	}
	for _, audio := range []string{"aac", "mp2"} {
		t.Run(audio, func(t *testing.T) {
			dir := scratchDir(t)
			parts := []string{filepath.Join(dir, "00001.ts"), filepath.Join(dir, "00002.ts")}
			for i, path := range parts {
				writeCompatibleRecording(t, path, audio, 440+220*i)
			}
			m := testManager(t, dir)
			id := start(t, m, "recording", parts...)
			awaitState(t, m, id, StateComplete)
			jobDir := jobDir(t, m, id)
			first := filepath.Join(jobDir, firstSegment)
			hash := func(path, stream string) string {
				return string(runTool(t, "ffmpeg", "-v", "error", "-i", path, "-map", stream,
					"-c", "copy", "-t", "1", "-f", "streamhash", "-"))
			}
			if got, want := hash(first, "0:v:0"), hash(parts[0], "0:v:0"); got != want {
				t.Fatalf("video packets were not preserved: %q, want %q", got, want)
			}
			if audio == "aac" {
				if got, want := hash(first, "0:a:0"), hash(parts[0], "0:a:0"); got != want {
					t.Fatalf("AAC packets were not preserved: %q, want %q", got, want)
				}
			}
			manifest := readMedia(t, m, id, playlistName)
			if count := strings.Count(manifest, "#EXTINF:"); count != 3 {
				t.Fatalf("wanted 3 HLS segments across the source boundary, got %d:\n%s", count, manifest)
			}
			for i := range 3 {
				path := filepath.Join(jobDir, fmt.Sprintf("segment-%06d.ts", i))
				probeSegment(t, path)
				output := runTool(t, "ffmpeg", "-v", "error", "-xerror", "-i", path, "-ss", "0.5",
					"-map", "0:v:0", "-frames:v", "1", "-f", "framecrc", "-")
				if !strings.Contains(string(output), "\n0,") {
					t.Fatalf("could not decode independently from HLS segment %d:\n%s", i, output)
				}
			}
			const target = 7.75
			if err := m.Seek(id, target); err != nil {
				t.Fatal(err)
			}
			awaitState(t, m, id, StateComplete)
			status, _ := m.Status(id)
			if status.Version == "" || status.Offset < 5.2 || status.Offset >= 10.4 || status.Offset == target {
				t.Fatalf("seek did not report the actual keyframe in the second part: %+v", status)
			}
			file, err := m.OpenMediaVersion(id, status.Version, firstSegment)
			if err != nil {
				t.Fatal(err)
			}
			path := file.Name()
			_ = file.Close()
			packetHashes := func(path, interval string) string {
				return strings.TrimSpace(string(runTool(t, "ffprobe", "-v", "error", "-select_streams", "v:0",
					"-read_intervals", interval, "-show_packets", "-show_data_hash", "sha256", "-show_entries", "packet=data_hash", "-of", "csv=p=0", path)))
			}
			if got, part := packetHashes(path, "%+#3"), packetHashes(parts[1], "%"); got == "" || !strings.Contains(part, got) {
				t.Fatalf("seek re-encoded or changed copied video packets: %q", got)
			}
			probeSegment(t, path)
		})
	}
}

func TestFFmpegUnplayableCopyFallsBack(t *testing.T) {
	for _, executable := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(executable); err != nil {
			t.Skipf("%s is not installed", executable)
		}
	}
	dir := scratchDir(t)
	source := filepath.Join(dir, "00001.ts")
	writeCompatibleRecording(t, source, "aac", 440)
	fakeFFmpeg(t, dir, `
case " $* " in
    *" -c:v copy "*)
        printf 'invalid copy' > segment-000000.ts
        printf 'stale copy' > segment-000001.ts
        printf '#EXTM3U\nsegment-000000.ts\n' > index.m3u8
        ;;
    *" -f framecrc "*)
        exit 1
        ;;
    *" -c:v libx264 "*)
        test ! -e segment-000000.ts && test ! -e segment-000001.ts && test ! -e index.m3u8 || exit 1
        printf 'encoded video' > segment-000000.ts
        printf '#EXTM3U\nsegment-000000.ts\n#EXT-X-ENDLIST\n' > index.m3u8
        ;;
    *) exit 1 ;;
esac
`)
	m := testManager(t, dir)
	id := start(t, m, "recording", source)
	awaitState(t, m, id, StateComplete)
	if got := readMedia(t, m, id, firstSegment); got != "encoded video" {
		t.Fatalf("published invalid copied video instead of fallback: %q", got)
	}
	assertMissing(t, m, id, "segment-000001.ts")
}

func writeCompatibleRecording(t *testing.T, path, audio string, frequency int) {
	t.Helper()
	runTool(t, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=160x96:rate=25",
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=%d:sample_rate=48000", frequency),
		"-t", "5.2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-profile:v", "high",
		"-g", "25", "-sc_threshold", "0", "-x264-params", "open-gop=0:repeat-headers=1",
		"-c:a", audio, "-b:a", "128k", "-f", "mpegts", path)
}

func probeSegment(t *testing.T, path string) {
	t.Helper()
	output := runTool(t, "ffprobe", "-v", "error", "-show_packets", "-show_streams", "-show_entries",
		"packet=codec_type,flags:stream=codec_name,pix_fmt,field_order", "-of", "json", path)
	var info struct {
		Streams []struct {
			Codec string `json:"codec_name"`
			Pixel string `json:"pix_fmt"`
			Field string `json:"field_order"`
		}
		Packets []struct {
			Type  string `json:"codec_type"`
			Flags string `json:"flags"`
		}
	}
	if err := json.Unmarshal(output, &info); err != nil {
		t.Fatal(err)
	}
	if len(info.Streams) != 2 || info.Streams[0].Codec != "h264" || info.Streams[0].Pixel != "yuv420p" ||
		info.Streams[0].Field != "progressive" || info.Streams[1].Codec != "aac" {
		t.Fatalf("unexpected stream formats in %s: %+v", path, info.Streams)
	}
	for _, packet := range info.Packets {
		if packet.Type == "video" {
			if !strings.Contains(packet.Flags, "K") {
				t.Fatalf("first video packet is not a keyframe in %s: %s", path, packet.Flags)
			}
			return
		}
	}
	t.Fatalf("no video packets in %s", path)
}

func runTool(t *testing.T, name string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			t.Fatalf("%s: %v\n%s", name, err, exit.Stderr)
		}
		t.Fatalf("%s: %v", name, err)
	}
	return output
}

func scratchDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(".", ".playback-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	dir, err = filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func testManager(t *testing.T, dir string) *Manager {
	t.Helper()
	t.Setenv("TMPDIR", dir)
	m := NewManager(nil)
	t.Cleanup(m.Shutdown)
	return m
}

func fakeFFmpeg(t *testing.T, dir, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func writeFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T, m *Manager, recordingID string, paths ...string) string {
	t.Helper()
	id, err := m.Start(recordingID, paths)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func awaitState(t *testing.T, m *Manager, id, want string) {
	t.Helper()
	waitFor(t, func() bool {
		status, ok := m.Status(id)
		if !ok || (status.State == StateFailed && want != StateFailed) {
			t.Fatalf("wanted %s, got %+v, %v", want, status, ok)
		}
		return status.State == want
	}, "job did not reach "+want)
}

func waitFor(t *testing.T, condition func() bool, failure string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal(failure)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func jobDir(t *testing.T, m *Manager, id string) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.findViewer(id); j != nil {
		return j.dir
	}
	t.Fatalf("unknown job %q", id)
	return ""
}

func assertRemoved(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s still exists: %v", path, err)
	}
}

func assertMissing(t *testing.T, m *Manager, id, name string) {
	t.Helper()
	f, err := m.OpenMedia(id, name)
	if f != nil {
		_ = f.Close()
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("OpenMedia %s = %v, want os.ErrNotExist", name, err)
	}
}

func readMedia(t *testing.T, m *Manager, id, name string) string {
	t.Helper()
	f, err := m.OpenMedia(id, name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
