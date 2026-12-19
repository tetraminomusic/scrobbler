package audioplayer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"reflect"
	"scrobbler/audioscrobbler"
	"scrobbler/parser"
	"scrobbler/playerevents"
	"scrobbler/resolver"
	"strings"
	"sync"
	"time"
)

const (
	// StateStart is an internal scrobbler-only state
	StateStart = iota
	// StateStorageUnmounted is an internal scrobbler-only state
	// no disc action allowed!
	StateStorageUnmounted
	// StateStorageMounted is an internal scrobbler-only state
	// disc action allowed after this state
	StateStorageMounted
	StateWaitForResources
	StatePause
	StateExecuting
	StateUnknown
	StateInvalid
	StateLoaded
	StateIdle
)

var State = map[string]int{
	"OMX_StateWaitForResources": StateWaitForResources,
	"OMX_StatePause":            StatePause,
	"OMX_StateExecuting":        StateExecuting,
	"OMX_StateUnknown":          StateUnknown,
	"OMX_StateInvalid":          StateInvalid,
	"OMX_StateLoaded":           StateLoaded,
	"OMX_StateIdle":             StateIdle,
}

var StateByID = map[int]string{
	StateStart:            "ScrobblerStart",
	StateStorageUnmounted: "ScrobblerStorageUnmounted",
	StateStorageMounted:   "ScrobblerStorageMounted",
	StateWaitForResources: "OMX_StateWaitForResources",
	StatePause:            "OMX_StatePause",
	StateExecuting:        "OMX_StateExecuting",
	StateUnknown:          "OMX_StateUnknown",
	StateInvalid:          "OMX_StateInvalid",
	StateLoaded:           "OMX_StateLoaded",
	StateIdle:             "OMX_StateIdle",
}

type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (*realClock) Now() time.Time                         { return time.Now() }
func (*realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

type Track struct {
	ContentURI string
	PlayingFor int
	TrackID    string
}

type seekReplay struct {
	active    bool
	ticks     int
	startedAt int64
}

const replayToleranceSeconds = 3

// AudioPlayer tracks audio player state by consuming log entries
type AudioPlayer struct {
	State                 int
	StateBefore           int
	CurrentTrack          *Track // currently playing file uri + playing duration
	NextTrack             *Track
	Preparing             bool              // if true, next event with content uri belongs to next track
	CurrentContent        *resolver.Content // database info for current track
	consumer              chan parser.Event
	emitter               chan playerevents.PlayerEvent
	minimumListenDuration int
	divider               int // listened = duration/divider
	resolver              resolver.Resolver
	scrobbler             audioscrobbler.Log
	lock                  sync.Mutex
	tickDuration          time.Duration
	clock                 Clock
	replay                seekReplay
	outputDevice          string
}

func New() *AudioPlayer {
	p := &AudioPlayer{
		State:          StateStart,
		StateBefore:    StateStart,
		CurrentTrack:   &Track{},
		NextTrack:      &Track{},
		Preparing:      false,
		CurrentContent: &resolver.Content{},
		consumer:       make(chan parser.Event),
		divider:        2,
		lock:           sync.Mutex{},
		tickDuration:   time.Second,
		emitter:        make(chan playerevents.PlayerEvent),
		clock:          &realClock{},
	}

	return p
}

func (p *AudioPlayer) WithResolver(r resolver.Resolver) *AudioPlayer {
	p.resolver = r
	return p
}

func (p *AudioPlayer) Resolve(uri string) (*resolver.Content, error) {
	if uri == "" {
		slog.Debug("empty uri")
		return &resolver.Content{}, nil
	}

	if p.resolver == nil {
		return &resolver.Content{}, fmt.Errorf("no resolver provided")
	}

	var err error
	var c *resolver.Content
	if c, err = p.resolver.Resolve(uri); err != nil {
		return nil, err
	}

	slog.Debug("resolved", "track", c.Track, "artist", c.Artist, "uri", uri)

	return c, nil
}

func (p *AudioPlayer) WithClock(clock Clock) *AudioPlayer {
	p.clock = clock
	return p
}

func (p *AudioPlayer) WithTickDuration(duration time.Duration) *AudioPlayer {
	p.tickDuration = duration
	return p
}

func (p *AudioPlayer) WithScrobbler(l audioscrobbler.Log) *AudioPlayer {
	p.scrobbler = l
	return p
}

func (p *AudioPlayer) WithListenPercent(percent int) *AudioPlayer {
	if percent <= 0 || percent > 100 {
		percent = 50
	}

	p.divider = 100 / percent

	return p
}

func (p *AudioPlayer) WithState(state int) *AudioPlayer {
	p.State = state
	return p
}

func (p *AudioPlayer) WithContent(c *resolver.Content) *AudioPlayer {
	p.CurrentContent = c
	return p
}

func (p *AudioPlayer) WithNextTrack(uri string, playingFor int) *AudioPlayer {
	p.NextTrack.ContentURI = uri
	p.NextTrack.PlayingFor = playingFor
	return p
}

func (p *AudioPlayer) WithCurrentTrack(uri string, playingFor int) *AudioPlayer {
	p.CurrentTrack.ContentURI = uri
	p.CurrentTrack.PlayingFor = playingFor
	return p
}

func (p *AudioPlayer) WithPlayerEventEmitter(peCh chan playerevents.PlayerEvent) *AudioPlayer {
	p.emitter = peCh
	return p
}

func (p *AudioPlayer) PlayerEventEmitter() chan playerevents.PlayerEvent {
	return p.emitter
}

func (p *AudioPlayer) Consumer() *chan parser.Event {
	return &p.consumer
}

func ErrHandler(e chan error) {
	var err error
	var ok bool
Loop:
	for {
		select {
		case err, ok = <-e:
			if !ok {
				break Loop
			}

			if err != nil {
				slog.Error("consume error", "error", err.Error())
			}
		}
	}
}

func (p *AudioPlayer) SetContentURI(uri string) {
	// Sony logs its built-in sounds as content URIs while music is playing.
	if parser.IsSystemSound(uri) {
		slog.Debug("ignoring system sound", "uri", uri)
		return
	}

	p.lock.Lock()
	defer p.lock.Unlock()

	// A gapless transition announces the next URI while the current track is playing.
	if p.Preparing && p.CurrentTrack.ContentURI != "" {
		p.NextTrack.ContentURI = uri
		p.Preparing = false
		return
	}

	p.Preparing = false
	if uri != p.CurrentTrack.ContentURI || (p.State == StateLoaded && p.CurrentTrack.PlayingFor > 0) {
		p.logSkippedTrack()
		p.resetPlayback(uri)
		*p.NextTrack = Track{}
	}
}

// Stop starts the next pass at EOS, using a queued URI at most once.
func (p *AudioPlayer) Stop() {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.advancePlayback()
}

func (p *AudioPlayer) advancePlayback() {
	uri := p.CurrentTrack.ContentURI
	if next := p.NextTrack.ContentURI; next != "" {
		uri = next
	}
	p.resetPlayback(uri)
	*p.NextTrack = Track{}
	p.Preparing = false
}

func (p *AudioPlayer) resetPlayback(uri string) {
	p.CurrentTrack.ContentURI = uri
	p.CurrentTrack.PlayingFor = 0
	p.CurrentContent = &resolver.Content{}
	p.minimumListenDuration = 0
	p.replay = seekReplay{}
}

func (p *AudioPlayer) noteSeek() {
	p.lock.Lock()
	defer p.lock.Unlock()
	// A seek marker has no destination. Record a candidate only after a play
	// was already counted. Any later seek replaces the candidate.
	p.replay = seekReplay{active: p.State != StateStorageUnmounted && p.CurrentContent.Rating &&
		p.CurrentContent.Duration >= 30 && p.tickDuration == time.Second}
}

func (p *AudioPlayer) endOfStream(positionUS int64) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.State == StateStorageUnmounted {
		return
	}
	if p.confirmedReplay(positionUS) {
		replayed := *p.CurrentContent
		replayed.StartedAt = p.replay.startedAt
		replayed.PlaybackOutput = p.playbackOutput()
		p.emitter <- playerevents.PlayerEventTrackListened{Content: replayed}
		slog.Info("sent to scrobbler after restarting via seek", "track", replayed.Track)
	} else {
		p.logSkippedTrack()
	}
	p.advancePlayback()
}

func (p *AudioPlayer) confirmedReplay(positionUS int64) bool {
	if !p.replay.active || p.replay.startedAt == 0 || p.replay.ticks < p.minimumListenDuration ||
		p.CurrentContent.Duration < 30 || p.tickDuration != time.Second || positionUS <= 0 {
		return false
	}
	const tolerance = replayToleranceSeconds * int64(time.Second/time.Microsecond)
	const conversion = int64(time.Second / time.Microsecond)
	// The renderer must have reached this track's real end. Nearly a full
	// track of playback after the last seek confirms a restart near the start.
	trackEnd := int64(p.CurrentContent.Duration) * conversion
	if positionUS < trackEnd-tolerance || positionUS > trackEnd+tolerance {
		return false
	}
	played := int64(p.replay.ticks) * conversion
	return played >= positionUS-tolerance && played <= positionUS+tolerance
}

func (p *AudioPlayer) Close() {
	p.lock.Lock()
	defer p.lock.Unlock()
}

// DestroyTrack releases the SoundService ID. Sony may release it on a pause
// timeout and later create a new ID without sending another content URI.
func (p *AudioPlayer) DestroyTrack(s string) {
	p.lock.Lock()
	defer p.lock.Unlock()

	if s == "" || s != p.CurrentTrack.TrackID {
		return
	}

	slog.Debug("destroyed track %s", "track", s)
	p.CurrentTrack.TrackID = ""
	if p.State == StatePause {
		return
	}
	if p.State != StateStorageUnmounted {
		p.logSkippedTrack()
	}
	p.resetPlayback("")
}

func (p *AudioPlayer) logSkippedTrack() {
	if !p.CurrentContent.Rating && p.CurrentContent.Valid() && p.CurrentTrack.PlayingFor > 2 {
		content := *p.CurrentContent
		content.PlaybackOutput = p.playbackOutput()
		e := playerevents.PlayerEventTrackListened{Content: content}
		p.emitter <- e
		slog.Info("sent to scrobbler as skipped", "uri", p.CurrentTrack.ContentURI)
	}
}

// CreateTrack event happens right before track starts playing
// so let's assume it is related to current track
func (p *AudioPlayer) CreateTrack(s string) {
	// SoundService IDs encode the stream type (for example TK_MUSIC_PID_…).
	if s == "" || (strings.HasPrefix(s, "TK_") && !strings.HasPrefix(s, "TK_MUSIC_")) {
		return
	}
	p.lock.Lock()
	p.CurrentTrack.TrackID = s
	p.lock.Unlock()
}

func (p *AudioPlayer) Snapshot() (int, Track, resolver.Content) {
	p.lock.Lock()
	defer p.lock.Unlock()
	return p.State, *p.CurrentTrack, *p.CurrentContent
}

var ErrUnknownEvent = errors.New("unknown event")

func (p *AudioPlayer) Consume(stop chan struct{}, errCh chan error) {
	var ticker *time.Ticker
	var ticks <-chan time.Time
	defer func() {
		if ticker != nil {
			ticker.Stop()
		}
	}()
	report := func(err error) { errCh <- err }

Consume:
	for {
		if p.needsTick() {
			if ticker == nil {
				ticker = time.NewTicker(p.tickDuration)
				ticks = ticker.C
			}
		} else if ticker != nil {
			ticker.Stop()
			ticker, ticks = nil, nil
		}
		select {

		case event, ok := <-p.consumer:
			if !ok {
				break Consume
			}
			if slog.Default().Enabled(context.Background(), slog.LevelDebug) {
				slog.Debug("player event in", "event", reflect.TypeOf(event), "data", fmt.Sprintf("%+v", event))
			}

			p.consumeEvent(event, report)
		case <-ticks:
			if err2 := p.Tick(); err2 != nil {
				errCh <- err2
			}
		case <-stop:
			break Consume
		}
	}

	p.Close()
}

func (p *AudioPlayer) needsTick() bool {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.State == StateStorageUnmounted || p.CurrentTrack.ContentURI == "" {
		return false
	}
	content := p.CurrentContent
	if !content.Attempted {
		return true
	}
	if p.State != StateExecuting {
		return false
	}
	// After the first L, only a new seek candidate needs elapsed ticks.
	return p.replay.active || (!content.Rating && content.Duration != 0 && content.Artist != "" && content.Track != "")
}

func (p *AudioPlayer) consumeEvent(event parser.Event, report func(error)) {
	switch event := event.(type) {
	case parser.EventOutputDevice:
		p.lock.Lock()
		p.outputDevice = event.Device
		p.lock.Unlock()
	case parser.EventPlayerStateChange:
		report(p.SetState(State[event.Before], State[event.After]))
	case parser.EventStorageUnmounting:
		report(p.SetState(p.StateBefore, StateStorageUnmounted))
		p.Stop()
	case parser.EventStorageMounted:
		report(p.SetState(p.StateBefore, StateStorageMounted))
	case parser.EventContentURI:
		p.SetContentURI(event.URI)
	case parser.EventEndOfStream:
		p.endOfStream(event.PositionUS)
	case parser.EventSeek:
		p.noteSeek()
	case parser.EventPreparing:
		p.Preparing = true
	case parser.EventTrackDestroyed:
		p.DestroyTrack(event.TrackID)
	case parser.EventTrackCreated:
		p.CreateTrack(event.TrackID)
	default:
		report(fmt.Errorf("%w: %T", ErrUnknownEvent, event))
	}
}

var ErrStorageUnmounted = errors.New("attempting to set state while storage is unmounted, ignoring")

func (p *AudioPlayer) SetState(before int, after int) error {
	p.lock.Lock()
	defer p.lock.Unlock()

	if p.State == StateStorageUnmounted {
		if after != StateStorageMounted {
			return ErrStorageUnmounted
		}
	}

	if after == StateStorageUnmounted || after == StateStorageMounted {
		p.StateBefore = p.State
		p.State = after
		return nil
	}

	if p.State == StateStart {
		p.StateBefore = after
		p.State = after
		return nil
	}

	if p.State != before && p.State != StateStorageMounted && p.State != StateStorageUnmounted {
		return nil
	}

	if after == StateLoaded {
		p.Preparing = false
	}

	p.StateBefore = p.State
	p.State = after

	return nil
}

// Tick ticks every second
//
// If you change tracks faster than one per second, only last one will be recorded
func (p *AudioPlayer) Tick() error {
	p.lock.Lock()
	defer p.lock.Unlock()

	if !p.CurrentContent.Attempted && p.CurrentTrack.ContentURI != "" {
		slog.Debug("resolving", "contentURI", p.CurrentTrack.ContentURI)
		content, err := p.Resolve(p.CurrentTrack.ContentURI)
		if err != nil {
			p.CurrentContent = &resolver.Content{Attempted: true}
			return err
		}

		p.CurrentContent = content
		p.CurrentContent.Attempted = true
		p.minimumListenDuration = int(p.CurrentContent.Duration) / p.divider
		p.CurrentContent.Rating = false
	}

	track := ""
	if p.CurrentContent.Valid() {
		track = p.CurrentContent.Track
	}

	if p.CurrentTrack.ContentURI != "" {
		slog.Debug("status", "track", path.Base(p.CurrentTrack.ContentURI), "contentTitle", track, "elapsed", p.CurrentTrack.PlayingFor, "state", StateByID[p.State], "min", p.minimumListenDuration)
	}

	if p.State != StateExecuting || p.CurrentTrack.ContentURI == "" {
		return nil
	}

	if p.CurrentContent.StartedAt == 0 {
		p.CurrentContent.StartedAt = p.clock.Now().Unix()
	}

	p.CurrentTrack.PlayingFor++
	if p.replay.active {
		if p.replay.startedAt == 0 {
			p.replay.startedAt = p.clock.Now().Unix()
		}
		p.replay.ticks++
		if uint(p.replay.ticks) > p.CurrentContent.Duration+2*replayToleranceSeconds {
			// Even the latest plausible end timestamp is now too far behind.
			p.replay = seekReplay{}
		}
	}

	if !p.CurrentContent.Valid() {
		if slog.Default().Enabled(context.Background(), slog.LevelDebug) {
			slog.Debug("invalid track", "content", fmt.Sprintf("%+v", p.CurrentContent), "uri", p.CurrentTrack.ContentURI)
		}
		return nil
	}

	if (p.CurrentTrack.PlayingFor >= p.minimumListenDuration) && !p.CurrentContent.Rating {
		p.CurrentContent.Rating = true
		content := *p.CurrentContent
		content.PlaybackOutput = p.playbackOutput()
		event := playerevents.PlayerEventTrackListened{Content: content}
		p.emitter <- event

		slog.Info("sent to scrobbler", "track", p.CurrentContent.Track, "listened", p.CurrentContent.Rating, "for", p.CurrentTrack.PlayingFor)
	}

	return nil
}

// Device 5 explicitly selects Bluetooth. Device 2 and a missing route event
// can be classified as wired using the current analog jack state. USB and
// other explicitly selected routes remain unknown.
func (p *AudioPlayer) playbackOutput() string {
	if p.outputDevice == "5" || (p.outputDevice != "2" && p.outputDevice != "") {
		return classifyOutput(p.outputDevice, "")
	}
	state, _ := os.ReadFile("/sys/class/switch/cxd3778gf_h2w/state")
	return classifyOutput(p.outputDevice, strings.TrimSpace(string(state)))
}

func classifyOutput(device, jack string) string {
	if device == "5" {
		return "bluetooth"
	}
	if (device == "2" || device == "") && jack == "2" {
		return "wired"
	}
	return ""
}
