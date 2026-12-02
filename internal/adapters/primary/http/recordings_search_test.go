package http

import (
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githubixx/vdradmin-go/internal/application/services"
	"github.com/githubixx/vdradmin-go/internal/domain"
	"github.com/githubixx/vdradmin-go/internal/ports"
)

func TestRecordings_EpisodeOrders(t *testing.T) {
	recording := func(id, folder, title string, day int) domain.Recording {
		date := time.Date(2025, time.November, day, 0, 0, 0, 0, time.UTC)
		return domain.Recording{
			Path:     id,
			DiskPath: filepath.Join("/video", folder, date.Format("2006-01-02")+".00.00.39-0.rec"),
			Title:    title,
			Date:     date,
		}
	}
	h := newRecordingsTestHandler(t, []domain.Recording{
		recording("1", "Alpha/_", "Alpha Pilot", 1),
		recording("2", "Alpha/_", "Alpha Finale", 30),
		recording("3", "Bravo", "Bravo Pilot", 10),
		recording("4", "Bravo", "Bravo Special", 17),
		recording("5", "Bravo", "Bravo Finale", 20),
		recording("6", "Charlie", "Charlie Pilot", 5),
		recording("7", "Charlie", "Charlie Finale", 12),
		recording("8", "Other/Bravo", "Same folder name, different path", 1),
		recording("9", "Single", "Alpha Pilot", 1),
		{Path: "10", Title: "Alpha Pilot"},
		{Path: "11", Title: "Alpha Pilot"},
		recording("12", "Charlie", "Duplicate directory", 12),
	})
	for _, tt := range []struct {
		sort  string
		order []string
	}{
		{"episodes_count", []string{"Bravo", "Alpha", "Charlie"}},
		{"episodes_name", []string{"Alpha", "Bravo", "Charlie"}},
		{"episodes_name_desc", []string{"Charlie", "Bravo", "Alpha"}},
		{"episodes_date", []string{"Bravo", "Charlie", "Alpha"}},
		{"episodes_date_oldest", []string{"Alpha", "Charlie", "Bravo"}},
	} {
		t.Run(tt.sort, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/recordings?sort="+tt.sort, nil)
			rw := httptest.NewRecorder()
			h.RecordingList(rw, req)
			body := rw.Body.String()
			if rw.Code != http.StatusOK || strings.Count(body, `class="recording-item ui-item"`) != 7 ||
				strings.Count(body, `class="recording-episode-group"`) != 3 {
				t.Fatalf("expected three episode groups with seven recordings, got status %d and body %s", rw.Code, body)
			}
			if !strings.Contains(body, `value="`+tt.sort+`" selected`) {
				t.Errorf("sort option %s was not selected", tt.sort)
			}
			prev := -1
			for _, name := range tt.order {
				offset := strings.Index(body, "<h2>"+name+"</h2>")
				if offset <= prev {
					t.Fatalf("expected group order %v", tt.order)
				}
				prev = offset
			}
		})
	}

	form := url.Values{"sort": {"episodes_count"}, "q": {"Finale"}}
	req := httptest.NewRequest(http.MethodPost, "/recordings/refresh", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rw := httptest.NewRecorder()
	h.RecordingRefresh(rw, req)
	body := rw.Body.String()
	if rw.Code != http.StatusOK || strings.Count(body, `class="recording-item ui-item"`) != 3 ||
		!strings.Contains(body, "3 episodes") || !strings.Contains(body, "First recorded: 2025-11-10") ||
		!strings.Contains(body, "<h3>Bravo Finale</h3>") || strings.Contains(body, "<h3>Bravo Pilot</h3>") {
		t.Fatalf("refresh should show matching episodes while retaining each group's total count and first date: %s", body)
	}
}

func newRecordingsTestHandler(t *testing.T, recordings []domain.Recording) *Handler {
	t.Helper()
	recordingService := services.NewRecordingService(ports.NewMockVDRClient().WithRecordings(recordings), 0)
	parsed := template.Must(ParsePageTemplates(
		filepath.Join(repoRoot(t), "web", "templates", "_nav.html"),
		filepath.Join(repoRoot(t), "web", "templates", "recordings.html"),
	))
	h := NewHandler(slog.New(slog.NewTextHandler(io.Discard, nil)), parsed, nil, nil, recordingService, nil)
	h.SetUIThemeDefault("light")
	h.SetTemplates(map[string]*template.Template{"recordings.html": parsed})
	return h
}

func TestRecordings_SearchThresholdAndFiltering(t *testing.T) {
	h := newRecordingsTestHandler(t, []domain.Recording{
		{Path: "1", Title: "Foo Bar", Subtitle: "Pilot", Channel: "ARD"},
		{Path: "2", Title: "Something Else", Subtitle: "Foo In Subtitle", Channel: "ZDF"},
		{Path: "path-token-zzz", Title: "Another One", Subtitle: "Other", Channel: "3sat"},
	})

	// Below threshold: should not filter (still shows both).
	{
		req := httptest.NewRequest(http.MethodGet, "/recordings?q=fo&sort=date", nil)
		rw := httptest.NewRecorder()
		h.RecordingList(rw, req)

		if rw.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rw.Code)
		}
		body := rw.Body.String()
		if !strings.Contains(body, "Foo Bar") || !strings.Contains(body, "Something Else") || !strings.Contains(body, "Another One") {
			t.Fatalf("expected both recordings to be present below threshold")
		}
	}

	// At/above threshold: should filter (default: title only).
	{
		req := httptest.NewRequest(http.MethodGet, "/recordings?q=foo&sort=date", nil)
		rw := httptest.NewRecorder()
		h.RecordingList(rw, req)

		if rw.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rw.Code)
		}
		body := rw.Body.String()
		if !strings.Contains(body, "Foo Bar") {
			t.Fatalf("expected matching recording to be present")
		}
		if strings.Contains(body, "Something Else") {
			t.Fatalf("did not expect non-matching recording to be present")
		}
		if strings.Contains(body, "Another One") {
			t.Fatalf("did not expect non-matching recording to be present")
		}
		if !strings.Contains(body, "id=\"recording-search\"") || !strings.Contains(body, "value=\"foo\"") {
			t.Fatalf("expected search input to render with current query")
		}
	}

	// When including subtitle: should match recordings with subtitle containing query.
	{
		req := httptest.NewRequest(http.MethodGet, "/recordings?q=foo&in_subtitle=1&sort=date", nil)
		rw := httptest.NewRecorder()
		h.RecordingList(rw, req)

		if rw.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rw.Code)
		}
		body := rw.Body.String()
		if !strings.Contains(body, "Foo Bar") || !strings.Contains(body, "Something Else") {
			t.Fatalf("expected both title-match and subtitle-match to be present")
		}
		if !strings.Contains(body, "name=\"in_subtitle\"") || !strings.Contains(body, "checked") {
			t.Fatalf("expected include-subtitle option to be rendered as checked")
		}
	}

	// When including path: should match recordings by path token.
	{
		req := httptest.NewRequest(http.MethodGet, "/recordings?q=tok&in_path=1&sort=date", nil)
		rw := httptest.NewRecorder()
		h.RecordingList(rw, req)

		if rw.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d", rw.Code)
		}
		body := rw.Body.String()
		if !strings.Contains(body, "Another One") {
			t.Fatalf("expected path-match recording to be present")
		}
		if strings.Contains(body, "Foo Bar") {
			t.Fatalf("did not expect other recordings to be present")
		}
	}
}
