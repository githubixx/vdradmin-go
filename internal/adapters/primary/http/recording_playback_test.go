package http

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githubixx/vdradmin-go/internal/infrastructure/config"
)

func TestRecordingPlaybackRoutesRequireAdmin(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := NewHandler(logger, nil, nil, nil, nil, nil)
	t.Cleanup(handler.ShutdownRecordingPlayback)
	mux := SetupRoutes(handler, &config.AuthConfig{
		Enabled: true, AdminUser: "admin", AdminPass: "password",
		GuestEnabled: true, GuestUser: "viewer", GuestPass: "password",
	}, logger, t.TempDir())

	for _, path := range []string{"", "/job", "/job/status", "/job/index.m3u8", "/job/segment-000000.ts", "/job/media/version/index.m3u8", "/job/stop", "/job/seek"} {
		t.Run(path, func(t *testing.T) {
			method := http.MethodGet
			if path == "" || path == "/job/stop" || path == "/job/seek" {
				method = http.MethodPost
			}
			for user, want := range map[string]int{"": http.StatusUnauthorized, "viewer": http.StatusForbidden} {
				req := httptest.NewRequest(method, "/recordings/play"+path, nil)
				if user != "" {
					req.SetBasicAuth(user, "password")
				}
				got := httptest.NewRecorder()
				mux.ServeHTTP(got, req)
				if got.Code != want {
					t.Errorf("user %q: status = %d, want %d", user, got.Code, want)
				}
			}
		})
	}

	for _, path := range []string{"/recordings/play", "/recordings/play/viewer/stop", "/recordings/play/viewer/seek"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("recording=1"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.SetBasicAuth("admin", "password")
		got := httptest.NewRecorder()
		mux.ServeHTTP(got, req)
		if got.Code != http.StatusForbidden {
			t.Errorf("cross-site POST %s: status = %d, want 403", path, got.Code)
		}
	}
}

func TestRecordingPlaybackSegments(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "video")
	dir := filepath.Join(root, "example.rec")
	outside := filepath.Join(parent, "outside.rec")
	for _, path := range []string{dir, outside} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := recordingPlaybackSegments(root, dir); err == nil {
		t.Fatal("accepted a recording with no .ts files")
	}
	for _, path := range []string{"00002.ts", "00001.ts", "info"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{filepath.Join(dir, "00001.ts"), filepath.Join(dir, "00002.ts")}
	got, err := recordingPlaybackSegments(root, dir)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("segments = %v, %v; want %v", got, err, want)
	}
	escaped := filepath.Join(root, "link.rec")
	if err := os.Symlink(outside, escaped); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, outside, escaped} {
		if _, err := recordingPlaybackSegments(root, path); err == nil {
			t.Errorf("accepted recording directory %q", path)
		}
	}
	if err := os.Symlink(want[0], filepath.Join(dir, "00003.ts")); err != nil {
		t.Fatal(err)
	}
	if _, err := recordingPlaybackSegments(root, dir); err == nil {
		t.Error("accepted a symlink as a recording segment")
	}
}
