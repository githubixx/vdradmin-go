package playback

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlaybackProbeDecisions(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
metadata=
for arg do
	if [ "$arg" = "-show_streams" ]; then metadata=yes; fi
	last=$arg
done
if [ "$metadata" = yes ]; then
	case "$PROBE_FIRST" in
		'!fail') printf '%s\n' 'cannot read source' >&2; exit 1;;
		'!overflow')
			i=0
			while [ "$i" -lt 1025 ]; do
				printf '%1024s' ''
				i=$((i + 1))
			done
			exit;;
	esac
	case "$last" in
		*/first.ts) printf '%s' "$PROBE_FIRST";;
		*/second.ts) printf '%s' "$PROBE_SECOND";;
	esac
else
	printf '%s' "$PROBE_PACKETS"
fi
`
	if err := os.WriteFile(filepath.Join(dir, "ffprobe"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	const cover = `{"index":0,"codec_type":"video","codec_name":"mjpeg","disposition":{"attached_pic":1}}`
	const video = `{"index":1,"codec_type":"video","codec_name":"h264","profile":"High","width":720,"height":576,"pix_fmt":"yuv420p","field_order":"progressive","level":31,"time_base":"1/90000","disposition":{"attached_pic":0}}`
	const aac = `{"index":2,"codec_type":"audio","codec_name":"aac","profile":"LC","sample_rate":"48000","channels":2,"channel_layout":"stereo","time_base":"1/90000"}`
	const mp2 = `{"index":2,"codec_type":"audio","codec_name":"mp2","sample_rate":"48000","channels":2,"channel_layout":"stereo","time_base":"1/90000"}`
	const packets = `{"packets":[{"stream_index":1,"pts_time":"1.48","dts_time":"1.4","flags":"K__"},{"stream_index":1,"pts_time":"5.48","dts_time":"5.4","flags":"K__"}]}`
	metadata := func(streams ...string) string {
		return `{"streams":[` + strings.Join(streams, ",") + `]}`
	}
	for _, tt := range []struct {
		name, first, second, packets string
		want                         playbackMode
		wantErr                      string
	}{
		{"first mapped streams", metadata(cover, video, aac, strings.Replace(mp2, `"index":2`, `"index":3`, 1)), "", packets, modeCopy, ""},
		{"silent video", metadata(cover, video), metadata(cover, video), packets, modeCopy, ""},
		{"matching non-AAC", metadata(cover, video, mp2), metadata(cover, video, mp2), packets, modeAudioEncode, ""},
		{"mixed codecs", metadata(cover, video, mp2), metadata(cover, video, aac), packets, modeEncode, ""},
		{"mixed presence", metadata(cover, video, aac), metadata(cover, video), packets, modeEncode, ""},
		{"shifted audio index", metadata(cover, video, mp2), metadata(cover, video, strings.Replace(mp2, `"index":2`, `"index":3`, 1)), packets, modeEncode, ""},
		{"unknown field order", metadata(cover, strings.Replace(video, "progressive", "unknown", 1)), "", packets, modeEncode, ""},
		{"HE-AAC", metadata(cover, video, strings.Replace(aac, `"LC"`, `"HE-AAC"`, 1)), "", packets, modeAudioEncode, ""},
		{"non-key start", metadata(cover, video, aac), "", strings.Replace(packets, "K__", "___", 1), modeEncode, ""},
		{"sparse keyframes", metadata(cover, video, aac), "", strings.Replace(packets, `"5.4"`, `"6.4"`, 1), modeEncode, ""},
		{"probe failure", "!fail", "", packets, modeEncode, "cannot read source"},
		{"oversized output", "!overflow", "", packets, modeEncode, "output exceeds probe size limit"},
		{"malformed metadata", `{`, "", packets, modeEncode, "ffprobe metadata"},
		{"malformed packets", metadata(cover, video, aac), "", `{}`, modeEncode, "missing packets array"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PROBE_FIRST", tt.first)
			t.Setenv("PROBE_SECOND", tt.second)
			t.Setenv("PROBE_PACKETS", tt.packets)
			paths := []string{"first.ts"}
			if tt.second != "" {
				paths = append(paths, "second.ts")
			}
			got, err := choosePlaybackMode(context.Background(), paths)
			if got != tt.want || (tt.wantErr == "" && err != nil) ||
				(tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr))) {
				t.Fatalf("choosePlaybackMode() = %s, %v; want %s, error containing %q", got, err, tt.want, tt.wantErr)
			}
		})
	}

	t.Run("expired deadline", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()
		if got, err := choosePlaybackMode(ctx, []string{"first.ts"}); got != modeEncode || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("choosePlaybackMode() = %s, %v; want encode, deadline exceeded", got, err)
		}
	})
	t.Run("missing executable", func(t *testing.T) {
		t.Setenv("PATH", "")
		if got, err := choosePlaybackMode(context.Background(), []string{"first.ts"}); got != modeEncode || !errors.Is(err, exec.ErrNotFound) {
			t.Fatalf("choosePlaybackMode() = %s, %v; want encode, executable not found", got, err)
		}
	})
}
