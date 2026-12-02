// Package playback prepares temporary HLS media for completed VDR recordings.
package playback

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	// ErrBusy means all encoding slots or retained job slots are occupied.
	ErrBusy = errors.New("recording playback is busy")
	// ErrUnavailable means FFmpeg could not be found.
	ErrUnavailable = errors.New("recording playback requires ffmpeg")
	ErrExpired     = errors.New("recording playback session expired")
	ErrSeek        = errors.New("recording playback cannot seek to that position")
)

const (
	StatePreparing = "preparing"
	StatePlayable  = "playable"
	StateComplete  = "complete"
	StateFailed    = "failed"

	defaultMaxRunning = 2
	defaultMaxJobs    = 8
	defaultMaxBytes   = 8 << 30
	defaultIdle       = 15 * time.Minute
	defaultMaxAge     = 6 * time.Hour
	activeViewerIdle  = 2 * time.Minute
	maxViewersPerJob  = 64
	monitorInterval   = time.Second

	playlistName = "index.m3u8"
	firstSegment = "segment-000000.ts"
)

var segmentName = regexp.MustCompile(`^segment-[0-9]{6,10}\.ts$`)

// Status describes the current stage of a playback job.
type Status struct {
	State     string  `json:"state"`
	AudioOnly bool    `json:"audioOnly,omitempty"`
	Duration  float64 `json:"duration,omitempty"`
	Offset    float64 `json:"offset,omitempty"`
	Version   string  `json:"version,omitempty"`
}

type timeline struct {
	parts []float64
	total float64
}

type limits struct {
	running, jobs int
	bytes         int64
	idle, age     time.Duration
}

type job struct {
	id, recordingID, dir string
	source               [sha256.Size]byte
	started, accessed    time.Time
	state                string
	canPublish           bool
	audioOnly            bool
	segments             []string
	timeline             *timeline
	mode                 playbackMode
	offset               float64
	version              string
	cancel               context.CancelFunc // nil after the encoder exits
	done                 chan struct{}
	viewers              map[string]time.Time
	discard              bool
	stopErr              error
	bytes                int64
}

// Manager owns FFmpeg processes and their temporary HLS output.
type Manager struct {
	mu       sync.Mutex
	jobs     map[string]*job
	limits   limits
	logger   *slog.Logger
	stop     chan struct{}
	closed   bool
	watching bool
	wg       sync.WaitGroup
}

// NewManager creates a manager without creating files or starting processes.
func NewManager(logger *slog.Logger) *Manager {
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		jobs:   make(map[string]*job),
		limits: limits{defaultMaxRunning, defaultMaxJobs, defaultMaxBytes, defaultIdle, defaultMaxAge},
		logger: logger,
		stop:   make(chan struct{}),
	}
}

// Start schedules an encode for prevalidated absolute paths in recording order.
// It returns a distinct viewer ID even when reusing an existing encode.
func (m *Manager) Start(recordingID string, segments []string) (string, error) {
	segments = append([]string(nil), segments...)
	source, err := sourceFingerprint(segments)
	if err != nil {
		return "", err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "", ErrUnavailable
	}
	now := time.Now()
	m.expire(now)
	running := 0
	for _, j := range m.jobs {
		if j.version == "" && !j.discard && j.stopErr == nil && j.state != StateFailed && j.recordingID == recordingID && j.source == source {
			return j.addViewer(now)
		}
		if j.cancel != nil {
			running++
		}
	}
	if running >= m.limits.running {
		return "", ErrBusy
	}
	viewer := rand.Text()
	if err := m.startJob(viewer, recordingID, segments, source, nil, 0, now, nil); err != nil {
		return "", err
	}
	return viewer, nil
}

// Seek moves only this viewer to a new stream. It keeps the viewer ID stable
// for navigation cleanup while assigning a fresh URL to each encode.
func (m *Manager) Seek(viewer string, offset float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	j := m.activeJob(viewer, now)
	if j == nil {
		return ErrExpired
	}
	if j.timeline == nil || j.stopErr != nil || (j.state != StatePlayable && j.state != StateComplete) ||
		math.IsNaN(offset) || offset < 0 || offset >= j.timeline.total {
		return ErrSeek
	}
	running := 0
	for _, other := range m.jobs {
		if other.cancel != nil && (other != j || len(j.viewers) > 1) {
			running++
		}
	}
	if running >= m.limits.running {
		return ErrBusy
	}
	return m.startJob(viewer, j.recordingID, j.segments, j.source, j.timeline, offset, now, j)
}

// startJob runs with the manager lock held.
func (m *Manager) startJob(viewer, recordingID string, segments []string, source [sha256.Size]byte,
	timing *timeline, offset float64, now time.Time, previous *job) error {
	exclusive := previous != nil && len(previous.viewers) == 1
	var stale *job
	if !exclusive && len(m.jobs) >= m.limits.jobs {
		stale = m.oldestFinished(previous != nil)
	}
	if !exclusive && len(m.jobs) >= m.limits.jobs && stale == nil {
		return ErrBusy
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	dir, err := os.MkdirTemp("", "vdradmin-playback-")
	if err != nil {
		return fmt.Errorf("create playback directory: %w", err)
	}
	if stale != nil {
		m.evict(stale)
	}
	var predecessor <-chan struct{}
	if previous != nil {
		delete(previous.viewers, viewer)
		if exclusive {
			if previous.cancel != nil {
				predecessor = previous.done
			}
			m.evict(previous)
			delete(m.jobs, previous.id)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{
		id: rand.Text(), recordingID: recordingID, dir: dir, source: source,
		started: now, accessed: now, state: StatePreparing, cancel: cancel,
		segments: segments, timeline: timing, offset: offset,
		done: make(chan struct{}), viewers: make(map[string]time.Time),
	}
	if previous != nil {
		j.version = j.id
		j.mode = previous.mode
	}
	j.touchViewer(viewer, now)
	m.jobs[j.id] = j
	if !m.watching {
		m.watching = true
		m.wg.Go(m.monitor)
	}
	m.wg.Go(func() {
		defer close(j.done)
		if predecessor != nil {
			<-predecessor
		}
		m.encode(ctx, ffmpeg, j)
	})
	return nil
}

func (j *job) addViewer(now time.Time) (string, error) {
	if len(j.viewers) >= maxViewersPerJob {
		return "", ErrBusy
	}
	id := rand.Text()
	j.touchViewer(id, now)
	return id, nil
}

func (j *job) touchViewer(id string, now time.Time) {
	j.viewers[id] = now
	j.accessed = now
}

func sourceFingerprint(segments []string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte
	if len(segments) == 0 {
		return sum, errors.New("recording playback requires segments")
	}
	h := sha256.New()
	for _, path := range segments {
		if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") {
			return sum, errors.New("invalid playback source path")
		}
		info, err := os.Lstat(path)
		if err != nil {
			return sum, fmt.Errorf("stat playback source: %w", err)
		}
		if !info.Mode().IsRegular() {
			return sum, errors.New("playback source is not a regular file")
		}
		_, _ = fmt.Fprintf(h, "%q %d %d\n", path, info.Size(), info.ModTime().UnixNano())
	}
	h.Sum(sum[:0])
	return sum, nil
}

// Status returns the current state and refreshes the job's idle timer.
func (m *Manager) Status(viewer string) (Status, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	j := m.activeJob(viewer, now)
	if j == nil {
		return Status{}, false
	}
	j.touchViewer(viewer, now)
	status := Status{State: j.state, AudioOnly: j.audioOnly, Offset: j.offset, Version: j.version}
	if j.timeline != nil {
		status.Duration = j.timeline.total
	}
	return status, true
}

// OpenMedia opens a published playlist or segment. The caller closes the file.
func (m *Manager) OpenMedia(viewer, name string) (*os.File, error) {
	return m.OpenMediaVersion(viewer, "", name)
}

// OpenMediaVersion rejects requests left over from a previous seek.
func (m *Manager) OpenMediaVersion(viewer, version, name string) (*os.File, error) {
	if name != playlistName && !segmentName.MatchString(name) {
		return nil, os.ErrNotExist
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	j := m.activeJob(viewer, now)
	if j == nil || j.version != version || j.stopErr != nil || (j.state != StatePlayable && j.state != StateComplete) {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(filepath.Join(j.dir, name))
	if err == nil {
		j.touchViewer(viewer, now)
	}
	return f, err
}

// Release removes one viewer and immediately cancels an unfinished encode
// when no viewers remain. If it cancels, done closes after FFmpeg exits.
func (m *Manager) Release(viewer string) <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.findViewer(viewer)
	if j == nil {
		return nil
	}
	delete(j.viewers, viewer)
	if j.cancel != nil && len(j.viewers) == 0 {
		m.evict(j)
		return j.done
	}
	return nil
}

func (m *Manager) findViewer(viewer string) *job {
	for _, j := range m.jobs {
		if _, ok := j.viewers[viewer]; ok {
			return j
		}
	}
	return nil
}

func (m *Manager) activeJob(viewer string, now time.Time) *job {
	j := m.findViewer(viewer)
	if m.closed || j == nil || j.discard {
		return nil
	}
	if m.expired(j, now) {
		m.evict(j)
		return nil
	}
	return j
}

// Shutdown stops encoding and removes all playback output before returning.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	if !m.closed {
		m.closed = true
		close(m.stop)
		for _, j := range m.jobs {
			if j.cancel != nil {
				m.evict(j)
			}
		}
	}
	m.mu.Unlock()
	m.wg.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		m.evict(j)
	}
}

func (m *Manager) monitor() {
	ticker := time.NewTicker(monitorInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-ticker.C:
			m.mu.Lock()
			if !m.closed {
				m.expire(time.Now())
				m.enforceBudget()
				for _, j := range m.jobs {
					if !j.discard && j.stopErr == nil && j.state == StatePreparing && j.canPublish && hasMedia(j.dir) {
						j.state = StatePlayable
					}
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *Manager) expired(j *job, now time.Time) bool {
	return now.Sub(j.accessed) >= m.limits.idle || now.Sub(j.started) >= m.limits.age
}

func (m *Manager) expire(now time.Time) {
	for _, j := range m.jobs {
		if j.discard {
			continue
		}
		idle := m.limits.idle
		if j.cancel != nil {
			idle = activeViewerIdle
		}
		for viewer, accessed := range j.viewers {
			if now.Sub(accessed) >= idle {
				delete(j.viewers, viewer)
			}
		}
		if m.expired(j, now) || (j.cancel != nil && len(j.viewers) == 0) {
			m.evict(j)
		}
	}
}

func (m *Manager) evict(j *job) {
	if j.cancel != nil {
		j.discard = true
		j.cancel()
		return
	}
	m.removeFiles(j)
	delete(m.jobs, j.id)
}

func (m *Manager) removeFiles(j *job) {
	if err := os.RemoveAll(j.dir); err != nil {
		m.logger.Warn("remove recording playback files", "job", j.id, "error", err)
	}
}

func (m *Manager) oldestFinished(unusedOnly bool) *job {
	var oldest *job
	for _, j := range m.jobs {
		if j.cancel == nil && (!unusedOnly || len(j.viewers) == 0) && (oldest == nil || j.accessed.Before(oldest.accessed)) {
			oldest = j
		}
	}
	return oldest
}

// enforceBudget samples live files (including .tmp files) and reclaims finished
// output before stopping an active encoder. It is not a filesystem quota.
func (m *Manager) enforceBudget() {
	var total int64
	for _, j := range m.jobs {
		if j.discard || j.stopErr != nil {
			continue
		}
		if j.cancel != nil {
			size, err := directoryBytes(j.dir)
			if err != nil {
				j.stopErr = err
				j.cancel()
				continue
			}
			j.bytes = size
		}
		total += j.bytes
	}
	for total > m.limits.bytes {
		if j := m.oldestFinished(false); j != nil {
			total -= j.bytes
			m.evict(j)
			continue
		}
		var victim *job
		for _, j := range m.jobs {
			if j.cancel == nil || j.discard || j.stopErr != nil || j.bytes == 0 {
				continue
			}
			if j.bytes > m.limits.bytes {
				victim = j
				break
			}
			if victim == nil || j.started.After(victim.started) {
				victim = j
			}
		}
		total -= victim.bytes
		victim.stopErr = fmt.Errorf("playback output exceeds %d-byte storage budget", m.limits.bytes)
		victim.cancel()
	}
}

func directoryBytes(dir string) (int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var size int64
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, os.ErrNotExist) {
			continue // FFmpeg concurrently publishes or replaces a temporary file.
		}
		if err != nil {
			return 0, err
		}
		size += info.Size()
	}
	return size, nil
}
