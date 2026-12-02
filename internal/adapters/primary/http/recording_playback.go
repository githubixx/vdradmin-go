package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/githubixx/vdradmin-go/internal/application/archive"
	"github.com/githubixx/vdradmin-go/internal/application/playback"
	"github.com/githubixx/vdradmin-go/internal/domain"
)

func (h *Handler) ShutdownRecordingPlayback() {
	if h != nil && h.recordingPlayback != nil {
		h.recordingPlayback.Shutdown()
	}
}

func (h *Handler) RecordingPlaybackStart(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if h.cfg == nil || h.vdrClient == nil || h.recordingPlayback == nil || strings.TrimSpace(h.cfg.VDR.VideoDir) == "" {
		http.Error(w, "Recording playback is not configured.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid playback request.", http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(r.PostForm.Get("recording"))
	if strings.ContainsAny(id, "\r\n\x00") || h.validateRecordingPath(id) != nil {
		http.Error(w, "Invalid recording.", http.StatusBadRequest)
		return
	}
	dir, err := h.vdrClient.GetRecordingDir(r.Context(), id)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && strings.TrimSpace(dir) == "") {
		http.Error(w, "Recording not found.", http.StatusNotFound)
		return
	}
	if err != nil {
		h.logger.Error("resolve recording for playback", "error", err)
		http.Error(w, "Could not resolve the recording through VDR.", http.StatusBadGateway)
		return
	}
	segments, err := recordingPlaybackSegments(h.cfg.VDR.VideoDir, dir)
	if err != nil {
		h.logger.Warn("recording unavailable for playback", "error", err)
		http.Error(w, "No usable recording segments. Check that the recording is mounted and readable.", http.StatusUnprocessableEntity)
		return
	}
	viewer, err := h.recordingPlayback.Start(id, segments)
	switch {
	case errors.Is(err, playback.ErrBusy):
		http.Error(w, "Recording playback is busy. Please try again later.", http.StatusServiceUnavailable)
	case errors.Is(err, playback.ErrUnavailable):
		h.logger.Warn("recording playback unavailable", "error", err)
		http.Error(w, "Recording playback requires FFmpeg on the server.", http.StatusServiceUnavailable)
	case err != nil:
		h.handleError(w, r, err)
	default:
		http.Redirect(w, r, "/recordings/play/"+viewer, http.StatusSeeOther)
	}
}

func (h *Handler) RecordingPlaybackStop(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if done := h.recordingPlayback.Release(r.PathValue("viewer")); done != nil {
		select {
		case <-done:
		case <-r.Context().Done():
			return
		}
	}
	if r.URL.Query().Get("background") == "1" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/recordings", http.StatusSeeOther)
}

func (h *Handler) RecordingPlaybackSeek(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid seek request.", http.StatusBadRequest)
		return
	}
	offset, err := strconv.ParseFloat(r.PostForm.Get("position"), 64)
	if err != nil {
		http.Error(w, "Invalid seek position.", http.StatusBadRequest)
		return
	}
	switch err := h.recordingPlayback.Seek(r.PathValue("viewer"), offset); {
	case errors.Is(err, playback.ErrExpired):
		http.NotFound(w, r)
	case errors.Is(err, playback.ErrSeek):
		http.Error(w, "Cannot seek to that position.", http.StatusUnprocessableEntity)
	case errors.Is(err, playback.ErrBusy), errors.Is(err, playback.ErrUnavailable):
		http.Error(w, "Recording playback is unavailable. Please try again later.", http.StatusServiceUnavailable)
	case err != nil:
		h.handleError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func recordingPlaybackSegments(videoDir, recordingDir string) ([]string, error) {
	if !filepath.IsAbs(videoDir) || !filepath.IsAbs(recordingDir) {
		return nil, errors.New("video directory and recording directory must be absolute")
	}
	root, err := filepath.EvalSymlinks(videoDir)
	if err != nil {
		return nil, fmt.Errorf("resolve video directory: %w", err)
	}
	dir, err := filepath.EvalSymlinks(recordingDir)
	if err != nil {
		return nil, fmt.Errorf("resolve recording directory: %w", err)
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return nil, errors.New("recording directory is outside the video directory")
	}
	segments, err := archive.DiscoverSegments(dir)
	if err != nil {
		return nil, err
	}
	for _, path := range segments {
		if strings.ContainsAny(path, "\r\n") {
			return nil, errors.New("recording segment path contains a line break")
		}
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect recording segment: %w", err)
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("recording segment is not a nonempty regular file: %q", path)
		}
	}
	return segments, nil
}

func (h *Handler) RecordingPlaybackPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	viewer := r.PathValue("viewer")
	if _, ok := h.recordingPlayback.Status(viewer); !ok {
		http.NotFound(w, r)
		return
	}
	h.renderTemplate(w, r, "recording_playback.html", map[string]any{
		"PlaybackURL": "/recordings/play/" + viewer,
	})
}

func (h *Handler) RecordingPlaybackStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	status, ok := h.recordingPlayback.Status(r.PathValue("viewer"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(status); err != nil {
		h.logger.Warn("write recording playback status", "error", err)
	}
}

func (h *Handler) RecordingPlaybackMedia(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	name := r.PathValue("media")
	file, err := h.recordingPlayback.OpenMediaVersion(r.PathValue("viewer"), r.PathValue("version"), name)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.handleError(w, r, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		h.handleError(w, r, err)
		return
	}
	if name == "index.m3u8" {
		w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
		http.ServeContent(w, r, name, time.Time{}, file)
		return
	}
	w.Header().Set("Content-Type", "video/mp2t")
	http.ServeContent(w, r, name, info.ModTime(), file)
}
