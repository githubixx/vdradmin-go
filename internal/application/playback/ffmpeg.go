package playback

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/githubixx/vdradmin-go/internal/application/archive"
)

func (m *Manager) encode(ctx context.Context, ffmpeg string, j *job) {
	err := m.prepareRecording(ctx, ffmpeg, j)

	m.mu.Lock()
	defer m.mu.Unlock()
	if !j.discard && j.stopErr == nil && err == nil {
		m.enforceBudget()
	}
	j.cancel()
	j.cancel = nil
	if j.discard {
		m.evict(j)
		return
	}
	if j.stopErr != nil {
		err = j.stopErr
	}
	if err == nil && !hasMedia(j.dir) {
		err = errors.New("ffmpeg produced no playable recording media")
	}
	if err != nil {
		m.removeFiles(j)
		j.bytes = 0
		j.state = StateFailed
		m.logger.Warn("recording playback failed", "job", j.id, "recording", j.recordingID, "error", err)
		return
	}
	j.state = StateComplete
}

func hasMedia(dir string) bool {
	return hasOutput(dir, playlistName) && hasOutput(dir, firstSegment)
}

func hasOutput(dir, name string) bool {
	info, err := os.Stat(filepath.Join(dir, name))
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func (m *Manager) prepareRecording(ctx context.Context, ffmpeg string, j *job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var list string
	var err error
	if j.version != "" {
		list, err = archive.WriteTimedConcatList(j.dir, j.segments, j.timeline.parts)
	} else {
		list, err = archive.WriteConcatList(j.dir, j.segments)
	}
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(list) }()

	mode := j.mode
	offset := j.offset
	if j.version == "" {
		mode, err = choosePlaybackMode(ctx, j.segments)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			m.logger.Warn("could not probe recording; using playback encode", "job", j.id, "error", err)
		}
	}
	if j.version == "" {
		probeCtx, cancel := context.WithTimeout(ctx, playbackProbeTimeout)
		parts, err := archive.ProbeSegmentDurations(probeCtx, j.segments)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			m.logger.Warn("recording timeline unavailable; using sequential playback", "job", j.id, "error", err)
		} else {
			timing := &timeline{parts: parts}
			for _, seconds := range parts {
				timing.total += seconds
			}
			m.mu.Lock()
			j.timeline = timing
			m.mu.Unlock()
		}
	}
	publish := func(start float64) {
		m.mu.Lock()
		j.mode = mode
		j.offset = start
		j.audioOnly = mode == modeRadio
		j.canPublish = true
		m.mu.Unlock()
	}
	if mode == modeCopy || mode == modeAudioEncode {
		m.logger.Info("recording playback mode", "job", j.id, "mode", mode)
		copyOffset := offset
		if offset > 0 {
			// Leave room for a keyframe even when seeking near the end.
			copyOffset = min(offset, max(0, j.timeline.total-maxPlaybackKeyGap))
		}
		published, err := runCopy(ctx, ffmpeg, j.dir, list, mode, copyOffset, offset, publish)
		if err == nil || published || ctx.Err() != nil {
			return err
		}
		m.logger.Warn("recording copy failed before playback; using playback encode", "job", j.id, "error", err)
		if err := removeUnpublishedMedia(j.dir); err != nil {
			return fmt.Errorf("clean up failed recording copy: %w", err)
		}
		mode = modeEncode
	}
	m.logger.Info("recording playback mode", "job", j.id, "mode", mode)
	publish(offset)
	var stderr diagnostic
	cmd := playbackCommand(ctx, ffmpeg, j.dir, list, mode, offset, false)
	cmd.Stderr = &stderr
	return playbackCommandError(cmd.Run(), stderr)
}

func playbackCommand(ctx context.Context, ffmpeg, dir, list string, mode playbackMode, offset float64, preserveTimeline bool) *exec.Cmd {
	const segmentSeconds = "4"
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "warning"}
	if mode == modeEncode {
		args = append(args, "-readrate", "1.5", "-threads", "2", "-filter_threads", "2")
	}
	if offset > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.6f", offset))
	}
	if preserveTimeline {
		args = append(args, "-copyts", "-start_at_zero", "-noaccurate_seek")
	}
	args = append(args, "-protocol_whitelist", "file", "-f", "concat", "-safe", "0", "-i", filepath.Base(list))
	if mode == modeRadio {
		args = append(args, "-map", "0:a:0")
	} else {
		args = append(args, "-map", "0:V:0", "-map", "0:a:0?")
	}
	switch mode {
	case modeEncode:
		args = append(args,
			"-vf", "bwdif=mode=send_frame:parity=auto:deint=interlaced,scale=trunc(iw/2)*2:trunc(ih/2)*2",
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p", "-threads:v", "2",
			"-maxrate", "8M", "-bufsize", "16M", "-flags", "+cgop", "-sc_threshold", "0",
			"-force_key_frames", "expr:gte(t,n_forced*"+segmentSeconds+")")
	case modeCopy, modeAudioEncode:
		args = append(args, "-c:v", "copy")
	}
	if mode == modeCopy {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-b:a", "128k", "-ac", "2")
	}
	if preserveTimeline {
		args = append(args, "-avoid_negative_ts", "disabled", "-hls_segment_options", "mpegts_copyts=1")
	}
	args = append(args, "-f", "hls", "-hls_time", segmentSeconds, "-hls_playlist_type", "event", "-hls_list_size", "0",
		"-hls_flags", "independent_segments+temp_file", "-hls_segment_filename", "segment-%06d.ts", playlistName,
	)
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	cmd.Dir = dir
	return cmd
}

// Keep the initial copied segment private until it decodes when opened on its own.
func runCopy(ctx context.Context, ffmpeg, dir, list string, mode playbackMode, offset, target float64, publish func(float64)) (bool, error) {
	copyCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stderr diagnostic
	cmd := playbackCommand(copyCtx, ffmpeg, dir, list, mode, offset, target > 0)
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("start recording copy: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	validate := func() error {
		if err := validateCopiedSegment(ctx, ffmpeg, dir); err != nil {
			return err
		}
		start := 0.0
		if target > 0 {
			var err error
			start, err = copiedSeekPosition(ctx, filepath.Join(dir, firstSegment), target)
			if err != nil {
				return err
			}
		}
		publish(start)
		return nil
	}
	for {
		select {
		case err := <-done:
			if err != nil {
				return false, playbackCommandError(err, stderr)
			}
			if err := validate(); err != nil {
				return false, err
			}
			return true, nil
		case <-ticker.C:
			if !hasMedia(dir) {
				continue
			}
			if err := validate(); err != nil {
				cancel()
				<-done
				return false, err
			}
			err := <-done
			return true, playbackCommandError(err, stderr)
		case <-ctx.Done():
			<-done
			return false, ctx.Err()
		}
	}
}

func copiedSeekPosition(ctx context.Context, path string, target float64) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, playbackProbeTimeout)
	defer cancel()
	var sample playbackPackets
	if err := runPlaybackProbe(ctx, "ffprobe", path, "copied seek timestamp", &sample,
		"-select_streams", "V:0", "-read_intervals", "%+#1",
		"-show_packets", "-show_entries", "packet=pts_time,flags",
	); err != nil {
		return 0, err
	}
	if len(sample.Packets) != 1 {
		return 0, errors.New("copied seek produced no opening video packet")
	}
	p := sample.Packets[0]
	pts, valid := playbackTimestamp(p.PTS)
	if !valid || pts < 0 || math.Abs(pts-target) > maxPlaybackKeyGap ||
		!strings.ContainsRune(p.Flags, 'K') || strings.ContainsAny(p.Flags, "CD") {
		return 0, fmt.Errorf("copied seek opened at unexpected keyframe: %q for %.3fs", p.PTS, target)
	}
	return pts, nil
}

func validateCopiedSegment(ctx context.Context, ffmpeg, dir string) error {
	if !hasMedia(dir) {
		return errors.New("copy produced no playable HLS media")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-xerror",
		"-protocol_whitelist", "file", "-threads", "1", "-i", filepath.Join(dir, firstSegment),
		"-map", "0:V:0", "-an", "-frames:v", "1", "-f", "framecrc", "pipe:1")
	var output, stderr diagnostic
	cmd.Stdout, cmd.Stderr = &output, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("copied segment did not decode: %w", playbackCommandError(err, stderr))
	}
	if !strings.Contains(string(output), "\n0,") {
		return errors.New("copied segment did not decode a video frame")
	}
	return nil
}

func removeUnpublishedMedia(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(entry.Name(), ".tmp")
		if name == playlistName || segmentName.MatchString(name) {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

func playbackCommandError(err error, stderr diagnostic) error {
	if err != nil {
		return fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return nil
}

type diagnostic []byte

func (b *diagnostic) Write(p []byte) (int, error) {
	const maxDiagnosticBytes = 4096
	*b = append(*b, p[:min(len(p), maxDiagnosticBytes-len(*b))]...)
	return len(p), nil
}
