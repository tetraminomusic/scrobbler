package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOutputTrace(t *testing.T) {
	line := "\x04hagodaemon\t[SoundServiceEventHandler.cc] Handles OutputDevice[test]"
	event := outputTraceEvent(line)
	if event != "Handles OutputDevice[test]" {
		t.Fatal(event)
	}
	if outputTraceEvent("\x04scrobbler\tHandles OutputDevice[test]") != "" ||
		outputTraceEvent("\x04hagodaemon\tNow playing song.flac") != "" {
		t.Fatal("unrelated log line selected")
	}
	renderer := "\x04hagodaemon\t[DmcAndroidAudioRendererCmp.c:1567] [tid:17] componentOnStateChange: [OMX_StatePause]->[OMX_StateExecuting]\r"
	if outputTraceEvent(renderer) != playbackStarted {
		t.Fatal("renderer playback was not detected")
	}

	path := filepath.Join(t.TempDir(), "output.log")
	recordOutputTrace(path, event, time.Unix(1, 0).UTC())
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("trace started without an opt-in file")
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	recordOutputTrace(path, event, time.Unix(1, 0).UTC())
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != "1970-01-01T00:00:01Z Handles OutputDevice[test]\n" {
		t.Fatalf("unexpected output %q, %v", raw, err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", outputTraceLimit)), 0600); err != nil {
		t.Fatal(err)
	}
	recordOutputTrace(path, event, time.Unix(1, 0).UTC())
	if stat, err := os.Stat(path); err != nil || stat.Size() != outputTraceLimit {
		t.Fatal("trace exceeded its size limit", err)
	}
}
