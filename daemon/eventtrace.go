package daemon

import (
	"context"
	"log/slog"
	"os"
	"scrobbler/parser"
	"strings"
	"sync"
)

// Set at link time for the diagnostic package only.
var eventTracePath string

type eventTraceFile struct {
	mu   sync.Mutex
	path string
}

func (w *eventTraceFile) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	// A user-created file enables recording. Close it before USB can take
	// ownership of the volume. A failed trace must not stop playback logging.
	f, err := os.OpenFile(w.path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return len(p), nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return len(p), nil
	}
	return f.Write(p)
}

type eventTraceHandler struct {
	console slog.Handler
	trace   slog.Handler
}

func (h eventTraceHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.console.Enabled(ctx, level) || h.trace.Enabled(ctx, level)
}

func (h eventTraceHandler) Handle(ctx context.Context, r slog.Record) error {
	if h.trace.Enabled(ctx, r.Level) {
		_ = h.trace.Handle(ctx, r)
	}
	// The system log is also the input stream. Keep verbatim samples out of it.
	if r.Message != "Sony playback event" && h.console.Enabled(ctx, r.Level) {
		return h.console.Handle(ctx, r)
	}
	return nil
}

func (h eventTraceHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return eventTraceHandler{console: h.console.WithAttrs(attrs), trace: h.trace.WithAttrs(attrs)}
}

func (h eventTraceHandler) WithGroup(name string) slog.Handler {
	return eventTraceHandler{console: h.console.WithGroup(name), trace: h.trace.WithGroup(name)}
}

func tracePlaybackLine(line string) {
	tag, message, ok := strings.Cut(line, "\t")
	// The Android logger prepends a one-byte priority to the tag.
	if !ok || len(tag) < 2 || tag[1:] != "hagodaemon" {
		return
	}
	if strings.Contains(message, "|PlayController_SeekTime]") {
		slog.Debug("Sony playback event", "line", message)
		return
	}
	for marker := range parser.Markers {
		if strings.Contains(message, marker) {
			slog.Debug("Sony playback event", "line", message)
			return
		}
	}
}
