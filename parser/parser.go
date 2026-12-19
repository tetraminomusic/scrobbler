package parser

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
)

var ContentURIMarker = "] content URI: "

// PlayerStateSourceLineMarker is used to prevent double state change, because PlayerStateMarker is duplicated in logs
//var PlayerStateSourceLineMarker = "DmcAndroidAudioRendererCmp.c"

// PlayerStateMarker is duplicated by android audio renderer and current demuxer which change all the time
var PlayerStateMarker = "componentOnStateChange: "

var PreparedTrackMarker = "] Preparing next track."

var EndOfStreamMarker = "] EOS received. nFilledLen ="
var SeekMarker = "|PlayController_SeekTime] Exit"

var StorageUnmountingMarker = "storage[Internal], status[Unmounting]"
var StorageMountedMarker = "storage[Internal], status[Mounted]"
var TrackDestroyedMarker = "] has been destroyed"
var TrackCreatedMarker = "] has been created"

const OutputDeviceMarker = "Handles OutputDevice[output_device="

var SoundServiceTrackSubstring = "] Track["

var Markers = map[string]func(string) string{
	ContentURIMarker:        GetContentPath,
	PlayerStateMarker:       GetPlayerState,
	PreparedTrackMarker:     PreparedTrack,
	EndOfStreamMarker:       EndOfStream,
	SeekMarker:              Seek,
	StorageUnmountingMarker: StorageUnmounting,
	StorageMountedMarker:    StorageMounted,
	TrackDestroyedMarker:    TrackDestroyed,
	TrackCreatedMarker:      TrackCreated,
	OutputDeviceMarker: func(s string) string {
		_, value, ok := strings.Cut(s, OutputDeviceMarker)
		if !ok {
			return ""
		}
		value, _, ok = strings.Cut(value, "]")
		if !ok {
			return ""
		}
		return value
	},
}

func EndOfStream(s string) string {
	if strings.Contains(s, EndOfStreamMarker) {
		return "1"
	}

	return ""
}

func Seek(s string) string {
	if strings.Contains(s, SeekMarker) {
		return "1"
	}
	return ""
}

func endPosition(value string) int64 {
	_, tail, ok := strings.Cut(value, "nTimeStamp = [")
	if !ok {
		return 0
	}
	number, _, ok := strings.Cut(tail, "]")
	if !ok {
		return 0
	}
	position, err := strconv.ParseInt(number, 10, 64)
	if err != nil || position <= 0 {
		return 0
	}
	return position
}

func PreparedTrack(s string) string {
	if strings.Contains(s, PreparedTrackMarker) {
		return "1"
	}

	return ""
}

func GetPlayerState(s string) string {
	if !strings.Contains(s, PlayerStateMarker) {
		return ""
	}

	end := strings.Index(s, PlayerStateMarker) + len(PlayerStateMarker)
	return s[end:]
}

func GetContentPath(s string) string {
	if !strings.Contains(s, ContentURIMarker) {
		return ""
	}

	start := strings.Index(s, ContentURIMarker)
	end := start + len(ContentURIMarker)

	return s[end:]
}

func StorageUnmounting(s string) string {
	if !strings.Contains(s, StorageUnmountingMarker) {
		return ""
	}

	return s
}

func StorageMounted(s string) string {
	if !strings.Contains(s, StorageMountedMarker) {
		return ""
	}

	return s
}

func TrackDestroyed(s string) string {
	return soundServiceTrackID(s, TrackDestroyedMarker)
}

func TrackCreated(s string) string {
	return soundServiceTrackID(s, TrackCreatedMarker)
}

func soundServiceTrackID(s, marker string) string {
	_, tail, ok := strings.Cut(s, SoundServiceTrackSubstring)
	if !ok {
		return ""
	}

	trackID, _, ok := strings.Cut(tail, marker)
	if !ok || strings.Contains(trackID, "]") {
		return ""
	}
	return trackID
}

func playerStateName(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 3 || value[0] != '[' || value[len(value)-1] != ']' {
		return "", false
	}
	name := value[1 : len(value)-1]
	return name, strings.HasPrefix(name, "OMX_State") && !strings.ContainsAny(name, "[]")
}

type Event interface {
	String()
}

type EventPreparing struct{}

func (e EventPreparing) String() {}

type EventContentURI struct {
	URI string
}

func (e EventContentURI) String() {}

type EventEndOfStream struct {
	PositionUS int64
}

func (e EventEndOfStream) String() {}

type EventSeek struct{}

func (EventSeek) String() {}

type EventPlayerStateChange struct {
	Before string
	After  string
}

func (e EventPlayerStateChange) String() {}

type EventStorageMounted struct{}

func (e EventStorageMounted) String() {}

type EventStorageUnmounting struct{}

func (e EventStorageUnmounting) String() {}

type EventTrackDestroyed struct {
	TrackID string
}

func (EventTrackDestroyed) String() {}

type EventTrackCreated struct {
	TrackID string
}

func (EventTrackCreated) String() {}

type EventOutputDevice struct{ Device string }

func (EventOutputDevice) String() {}

type LogParser struct {
	subs    []chan Event
	streams playbackStreams
}

func (l *LogParser) Subscribe(e *chan Event) {
	l.subs = append(l.subs, *e)
}

func (l *LogParser) Parse(s string) error {
	s = strings.TrimSuffix(s, "\r")
	mark := ""
	firstMarker := len(s)
	for marker := range Markers {
		if index := strings.Index(s, marker); index >= 0 && index < firstMarker {
			mark = marker
			firstMarker = index
		}
	}
	if mark == "" {
		return nil
	}
	value := Markers[mark](s)
	// URI and EOS markers start at the closing bracket of the thread ID.
	header := s[:firstMarker+1]

	var event Event
	switch mark {
	case PreparedTrackMarker:
		// Sony's prepare message has no URI or component thread. Ignore it
		// during a system sound so it cannot change the pending music track.
		if !l.streams.systemSoundActive() {
			event = EventPreparing{}
		}
	case ContentURIMarker:
		if value != "" && !l.streams.ignoreURI(header, value) {
			event = EventContentURI{URI: value}
		}
	case EndOfStreamMarker:
		if !l.streams.ignoreEndOfStream(header) {
			event = EventEndOfStream{PositionUS: endPosition(s[firstMarker:])}
		}
	case SeekMarker:
		event = EventSeek{}
	case PlayerStateMarker:
		from, to, separated := strings.Cut(value, "->")
		before, fromOK := playerStateName(from)
		after, toOK := playerStateName(to)
		if !separated || !fromOK || !toOK {
			return fmt.Errorf("malformed player state change: %q", value)
		}

		if !l.streams.ignoreState(header, before, after) {
			event = EventPlayerStateChange{Before: before, After: after}
		}
	case StorageMountedMarker:
		l.streams = playbackStreams{}
		event = EventStorageMounted{}
		slog.Debug("storage mounted")
	case StorageUnmountingMarker:
		event = EventStorageUnmounting{}
		slog.Debug("storage unmounting")
	case TrackDestroyedMarker:
		if value != "" {
			event = EventTrackDestroyed{TrackID: value}
		}
	case TrackCreatedMarker:
		if value != "" {
			event = EventTrackCreated{TrackID: value}
		}
	case OutputDeviceMarker:
		if value != "" {
			event = EventOutputDevice{Device: value}
		}
	}

	if event == nil {
		return nil
	}

	debug := slog.Default().Enabled(context.Background(), slog.LevelDebug)
	for n, sub := range l.subs {
		if debug {
			slog.Debug("parser sending", "event", reflect.TypeOf(event).String(), "subscriber", n, "data", fmt.Sprintf("%+v", event))
		}
		sub <- event
	}

	return nil
}
