package daemon

import (
	"fmt"
	"os"
	"scrobbler/parser"
	"strings"
	"time"
)

const outputTracePath = "/data/mnt/internal/scrobbler-audio-output.log"
const outputTraceLimit = 64 * 1024
const playbackStarted = "Playback executing"

// Use the message prefixes found in the stock NW-A55 sound, wired headphone
// and Bluetooth transmitter services. The live values still need validating
// against playback on each output.
func outputTraceEvent(line string) string {
	tag, message, ok := strings.Cut(line, "\t")
	if !ok || len(tag) < 2 || tag[1:] != "hagodaemon" {
		return ""
	}
	if strings.Contains(message, "DmcAndroidAudioRendererCmp.c:") &&
		strings.HasSuffix(strings.TrimSpace(parser.GetPlayerState(message)), "->[OMX_StateExecuting]") {
		return playbackStarted
	}
	for _, prefix := range [...]string{
		"Handles OutputDevice[", "Handles Path[",
		"Status change avsrcStatus_(", "A2DP stopped.", "Exec StopStreaming",
		"jack status se", "jack status btl",
	} {
		if i := strings.Index(message, prefix); i >= 0 {
			return message[i:]
		}
	}
	return ""
}

func recordOutputTrace(path, event string, now time.Time) {
	if event == "" {
		return
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if event == playbackStarted {
		const switchState = "/sys/class/switch/cxd3778gf_h2w/state"
		if state, err := os.ReadFile(switchState); err == nil {
			event += " jack_state=" + strings.TrimSpace(string(state))
		}
	}
	entry := fmt.Sprintf("%s %s\n", now.Format(time.RFC3339), event)
	if int64(len(entry)) <= outputTraceLimit-info.Size() {
		_, _ = file.WriteString(entry)
	}
}
