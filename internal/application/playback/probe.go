package playback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type playbackMode string

const (
	modeEncode      playbackMode = "encode"
	modeCopy        playbackMode = "copy"
	modeAudioEncode playbackMode = "audio-encode"
	modeRadio       playbackMode = "radio"

	playbackProbeTimeout = 8 * time.Second
	playbackProbeBytes   = 1 << 20
	// Allow a little timestamp/frame-rate rounding around the 4s HLS target.
	maxPlaybackKeyGap = 4.1
)

type playbackStreams struct {
	Streams []playbackStream `json:"streams"`
}

type playbackStream struct {
	Index       *int   `json:"index"`
	Type        string `json:"codec_type"`
	Disposition struct {
		AttachedPic *int `json:"attached_pic"`
	} `json:"disposition"`
	playbackStreamParams
}

type playbackStreamParams struct {
	Codec         string `json:"codec_name"`
	Profile       string `json:"profile"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	PixelFormat   string `json:"pix_fmt"`
	FieldOrder    string `json:"field_order"`
	Level         int    `json:"level"`
	SAR           string `json:"sample_aspect_ratio"`
	TimeBase      string `json:"time_base"`
	SampleRate    string `json:"sample_rate"`
	Channels      int    `json:"channels"`
	ChannelLayout string `json:"channel_layout"`
}

type playbackLayout struct {
	videoIndex, audioIndex int
	video, audio           playbackStreamParams
}

type playbackPackets struct {
	Packets []playbackPacket `json:"packets"`
}

type playbackPacket struct {
	Index *int   `json:"stream_index"`
	PTS   string `json:"pts_time"`
	DTS   string `json:"dts_time"`
	Flags string `json:"flags"`
}

func choosePlaybackMode(ctx context.Context, segments []string) (playbackMode, error) {
	if len(segments) == 0 {
		return modeEncode, nil
	}
	ctx, cancel := context.WithTimeout(ctx, playbackProbeTimeout)
	defer cancel()
	probe, err := exec.LookPath("ffprobe")
	if err != nil {
		return modeEncode, fmt.Errorf("find ffprobe for playback: %w", err)
	}

	var first playbackLayout
	mode := modeCopy
	for i, path := range segments {
		input, err := filepath.Abs(path)
		if err != nil {
			return modeEncode, fmt.Errorf("resolve playback source %q: %w", path, err)
		}
		var metadata playbackStreams
		if err := runPlaybackProbe(ctx, probe, input, "metadata", &metadata,
			"-show_streams", "-show_entries",
			"stream=index,codec_type,codec_name,profile,width,height,pix_fmt,field_order,level,sample_aspect_ratio,time_base,sample_rate,channels,channel_layout:stream_disposition=attached_pic",
		); err != nil {
			return modeEncode, err
		}
		layout, compatible, err := metadata.layout()
		if err != nil {
			return modeEncode, fmt.Errorf("ffprobe metadata for %q: %w", input, err)
		}
		if !compatible || (i != 0 && layout != first) {
			return modeEncode, nil
		}
		if i == 0 {
			first = layout
			if layout.videoIndex < 0 {
				mode = modeRadio
			} else if layout.audioIndex >= 0 && !layout.audio.copyableAudio() {
				mode = modeAudioEncode
			}
		}
		if mode == modeRadio {
			continue
		}

		var sample playbackPackets
		if err := runPlaybackProbe(ctx, probe, input, "packet sample", &sample,
			"-read_intervals", "%+12", "-select_streams", "V:0",
			"-show_packets", "-show_entries", "packet=stream_index,pts_time,dts_time,flags",
		); err != nil {
			return modeEncode, err
		}
		suitable, err := sample.suitable(layout.videoIndex)
		if err != nil {
			return modeEncode, fmt.Errorf("ffprobe packet sample for %q: %w", input, err)
		}
		if !suitable {
			return modeEncode, nil
		}
	}
	return mode, nil
}

func (s playbackStreams) layout() (playbackLayout, bool, error) {
	if s.Streams == nil {
		return playbackLayout{}, false, errors.New("missing streams array")
	}
	layout := playbackLayout{videoIndex: -1, audioIndex: -1}
	prev := -1
	// The concat demuxer pairs streams by index. Match the first actual video
	// and first audio in stream order, including their absolute indices.
	for _, stream := range s.Streams {
		if stream.Index == nil || *stream.Index <= prev || stream.Type == "" {
			return layout, false, errors.New("invalid or out-of-order stream metadata")
		}
		prev = *stream.Index
		switch stream.Type {
		case "video":
			if layout.videoIndex >= 0 {
				continue
			}
			attached := stream.Disposition.AttachedPic
			if attached == nil || (*attached != 0 && *attached != 1) {
				return layout, false, nil
			}
			if *attached == 0 {
				layout.videoIndex, layout.video = *stream.Index, stream.playbackStreamParams
			}
		case "audio":
			if layout.audioIndex < 0 {
				layout.audioIndex, layout.audio = *stream.Index, stream.playbackStreamParams
			}
		}
	}
	if layout.videoIndex < 0 {
		return layout, layout.audioIndex >= 0 && layout.audio.usableAudio(), nil
	}
	if !layout.video.compatibleVideo() {
		return layout, false, nil
	}
	return layout, layout.audioIndex < 0 || layout.audio.usableAudio(), nil
}

func (s playbackStreamParams) compatibleVideo() bool {
	if s.Codec != "h264" || s.Width <= 0 || s.Height <= 0 || s.FieldOrder != "progressive" ||
		(s.PixelFormat != "yuv420p" && s.PixelFormat != "yuvj420p") || !knownPlaybackTimeBase(s.TimeBase) {
		return false
	}
	switch s.Profile {
	case "Baseline", "Constrained Baseline", "Main", "High", "Progressive High", "Constrained High":
	default:
		return false
	}
	switch s.Level {
	case 9, 10, 11, 12, 13, 20, 21, 22, 30, 31, 32, 40, 41, 42:
		return true
	default:
		return false
	}
}

func (s playbackStreamParams) usableAudio() bool {
	return s.Codec != "" && s.Codec != "unknown" && s.Codec != "none" && s.Channels > 0 &&
		positivePlaybackInt(s.SampleRate) && knownPlaybackTimeBase(s.TimeBase) &&
		s.ChannelLayout != "" && s.ChannelLayout != "unknown"
}

func (s playbackStreamParams) copyableAudio() bool {
	return s.Codec == "aac" && s.Profile == "LC" && ((s.Channels == 1 && s.ChannelLayout == "mono") ||
		(s.Channels == 2 && s.ChannelLayout == "stereo"))
}

func knownPlaybackTimeBase(s string) bool {
	num, den, ok := strings.Cut(s, "/")
	return ok && positivePlaybackInt(num) && positivePlaybackInt(den)
}

func positivePlaybackInt(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

func (s playbackPackets) suitable(videoIndex int) (bool, error) {
	if s.Packets == nil {
		return false, errors.New("missing packets array")
	}
	var lastDTS, lastKeyDTS, lastKeyPTS float64
	keys := 0
	for i, p := range s.Packets {
		if p.Index == nil || *p.Index < 0 {
			return false, errors.New("invalid packet stream index")
		}
		if *p.Index != videoIndex || p.Flags == "" || strings.ContainsAny(p.Flags, "CD") {
			return false, nil
		}
		key := strings.ContainsRune(p.Flags, 'K')
		dts, dtsOK := playbackTimestamp(p.DTS)
		pts, ptsOK := playbackTimestamp(p.PTS)
		// Non-key PTS need not be monotonic in decode order (B-frames).
		if !dtsOK || !ptsOK || (i == 0 && !key) ||
			(i > 0 && (dts <= lastDTS || dts-lastKeyDTS > maxPlaybackKeyGap)) {
			return false, nil
		}
		lastDTS = dts
		if key {
			if keys > 0 && (pts <= lastKeyPTS || pts-lastKeyPTS > maxPlaybackKeyGap) {
				return false, nil
			}
			lastKeyDTS, lastKeyPTS = dts, pts
			keys++
		}
	}
	return keys >= 2, nil
}

func playbackTimestamp(s string) (float64, bool) {
	value, err := strconv.ParseFloat(s, 64)
	return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func runPlaybackProbe(ctx context.Context, probe, path, operation string, out any, args ...string) error {
	cmd := exec.CommandContext(ctx, probe, append(append([]string{
		"-v", "error", "-protocol_whitelist", "file",
		"-probesize", "5000000", "-analyzeduration", "5000000", "-of", "json",
	}, args...), "-i", path)...)
	cmd.WaitDelay = 250 * time.Millisecond
	var stdout playbackProbeOutput
	var stderr diagnostic
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ctx.Err()
	} else if stdout.full {
		err = errors.New("output exceeds probe size limit")
	} else if err == nil {
		err = json.Unmarshal(stdout.data, out)
	}
	if err != nil {
		if detail := strings.TrimSpace(string(stderr)); detail != "" {
			return fmt.Errorf("ffprobe %s for %q: %w: %s", operation, path, err, detail)
		}
		return fmt.Errorf("ffprobe %s for %q: %w", operation, path, err)
	}
	return nil
}

type playbackProbeOutput struct {
	data []byte
	full bool
}

func (b *playbackProbeOutput) Write(p []byte) (int, error) {
	if len(p) > playbackProbeBytes-len(b.data) {
		b.full = true
		return 0, errors.New("output exceeds probe size limit")
	}
	b.data = append(b.data, p...)
	return len(p), nil
}
