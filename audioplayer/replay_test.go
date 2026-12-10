package audioplayer

import (
	"scrobbler/parser"
	"scrobbler/playerevents"
	"testing"
)

func TestResumeAndRepeat(t *testing.T) {
	const uri = "/data/mnt/external/MUSIC/song.mp3"
	emitted := make(chan playerevents.PlayerEvent, 8)
	p := New().WithResolver(&DumbResolver{}).WithClock(&staticClock{}).
		WithPlayerEventEmitter(emitted).WithState(StateExecuting)
	tick := func(count int) {
		t.Helper()
		for i := 0; i < count; i++ {
			if err := p.Tick(); err != nil {
				t.Fatal(err)
			}
		}
	}
	state := func(from, to int) {
		t.Helper()
		if err := p.SetState(from, to); err != nil {
			t.Fatal(err)
		}
	}
	p.SetContentURI(uri)
	p.CreateTrack("first")
	tick(3)
	state(StateExecuting, StatePause)
	p.DestroyTrack("first")
	if len(emitted) != 0 {
		t.Fatal("released audio stream was logged as a skip while paused")
	}
	p.CreateTrack("resumed")
	state(StatePause, StateExecuting)
	tick(2)
	if len(emitted) != 1 {
		t.Fatal("resumed playback did not reach the threshold using time before the pause")
	}
	p.SetContentURI(uri)
	tick(6)
	if len(emitted) != 1 {
		t.Fatal("duplicate announcement created another play")
	}
	p.Stop() // EOS on repeat-one.
	tick(5)
	state(StateExecuting, StatePause)
	state(StatePause, StateIdle)
	state(StateIdle, StateLoaded)
	p.SetContentURI(uri) // Explicit selection reopens the same file.
	state(StateLoaded, StateIdle)
	state(StateIdle, StatePause)
	state(StatePause, StateExecuting)
	tick(5)

	if len(emitted) != 3 {
		t.Fatalf("got %d plays, want three separate passes", len(emitted))
	}
	for i := 0; i < 3; i++ {
		got := (<-emitted).(playerevents.PlayerEventTrackListened).Content
		if got.Track != uri || !got.Rating || got.StartedAt != int64(12345+i) {
			t.Errorf("pass %d: %+v", i+1, got)
		}
	}
}

func TestResumeAndGaplessAdvance(t *testing.T) {
	const first = "/data/mnt/external/MUSIC/01.mp3"
	const next = "/data/mnt/external/MUSIC/02.mp3"
	emitted := make(chan playerevents.PlayerEvent, 8)
	p := New().WithResolver(&DumbResolver{}).WithClock(&staticClock{}).
		WithPlayerEventEmitter(emitted).WithState(StateExecuting)
	tick := func(count int) {
		t.Helper()
		for i := 0; i < count; i++ {
			if err := p.Tick(); err != nil {
				t.Fatal(err)
			}
		}
	}
	report := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	p.SetContentURI(first)
	p.CreateTrack("first")
	tick(4)
	report(p.SetState(StateExecuting, StatePause))
	p.DestroyTrack("first")
	p.CreateTrack("resumed")
	report(p.SetState(StatePause, StateExecuting))
	p.consumeEvent(parser.EventPreparing{}, report)
	p.SetContentURI(next)
	tick(3)
	p.consumeEvent(parser.EventEndOfStream{}, report)
	tick(5)
	p.consumeEvent(parser.EventEndOfStream{}, report)
	if len(emitted) != 2 || p.CurrentTrack.ContentURI != next || p.NextTrack.ContentURI != "" {
		t.Fatalf("unexpected gapless advance: %d plays, current %+v, next %+v", len(emitted), p.CurrentTrack, p.NextTrack)
	}
	for _, uri := range []string{first, next} {
		got := (<-emitted).(playerevents.PlayerEventTrackListened).Content
		if !got.Rating || got.Track != uri {
			t.Errorf("want play for %s, got %+v", uri, got)
		}
	}
}
