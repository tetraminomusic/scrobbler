package daemon

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEventTrace(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".scrobbler-events.log")
	var console bytes.Buffer
	h := eventTraceHandler{
		console: slog.NewTextHandler(&console, nil),
		trace:   slog.NewTextHandler(&eventTraceFile{path: path}, &slog.HandlerOptions{Level: slog.LevelDebug}),
	}
	old := slog.Default()
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(old) })

	slog.Info("starting")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("trace must be opt-in, stat error = %v", err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}

	tracePlaybackLine("\x04hagodaemon\t[demuxer] content URI: /data/mnt/external/MUSIC/song.flac")
	tracePlaybackLine("\x04hagodaemon\t[PLYRSRVC|PlayerServiceService.cc:466|PlayController_SeekTime] Enter")
	tracePlaybackLine("\x04scrobbler\t[demuxer] content URI: feedback")
	slog.Debug("status", "elapsed", 12)
	slog.Info("sent to scrobbler")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"song.flac", "PlayController_SeekTime", "elapsed=12", "sent to scrobbler"} {
		if !strings.Contains(string(data), entry) {
			t.Errorf("missing %q from trace", entry)
		}
	}
	if strings.Contains(string(data), "feedback") || strings.Contains(console.String(), "song.flac") || strings.Contains(console.String(), "elapsed=12") {
		t.Fatal("trace data leaked to the wrong log")
	}

	const oldLimit = 1024 * 1024
	if err := os.Truncate(path, oldLimit-1); err != nil {
		t.Fatal(err)
	}
	slog.Error("playback error after 1 MiB")
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) <= oldLimit || !bytes.Contains(data[oldLimit-1:], []byte("playback error after 1 MiB")) {
		t.Fatal("trace must append errors beyond the former size limit")
	}
}
