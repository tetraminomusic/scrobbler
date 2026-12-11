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

func TestEndOfStreamAccounting(t *testing.T) {
	const uri = "/data/mnt/external/MUSIC/song.mp3"
	for _, test := range []struct {
		name        string
		beforeSeek  int
		afterSeek   int
		endPosition int64
		want        []bool
	}{
		{"finish below threshold", 8, 0, 120000000, []bool{false}},
		{"track already counted", 70, 0, 120000000, []bool{true}},
		{"rewind to start and finish", 70, 119, 120000000, []bool{true, true}},
		{"seek to the middle and finish", 70, 67, 120000000, []bool{true}},
		{"unknown end position", 70, 119, 0, []bool{true}},
		{"position of another stream", 70, 119, 650000, []bool{true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			out := make(chan playerevents.PlayerEvent, 8)
			p := New().WithState(StateExecuting).WithClock(&staticClock{}).
				WithResolver(&DumbResolver{duration: 120}).WithPlayerEventEmitter(out)
			report := func(err error) {
				if err != nil {
					t.Fatal(err)
				}
			}
			tick := func(n int) {
				for i := 0; i < n; i++ {
					report(p.Tick())
				}
			}
			p.SetContentURI(uri)
			tick(test.beforeSeek)
			if test.afterSeek != 0 {
				p.consumeEvent(parser.EventSeek{}, report)
				report(p.SetState(StateExecuting, StatePause))
				tick(15)
				report(p.SetState(StatePause, StateExecuting))
				tick(test.afterSeek)
			}
			p.consumeEvent(parser.EventEndOfStream{PositionUS: test.endPosition}, report)
			p.consumeEvent(parser.EventEndOfStream{PositionUS: test.endPosition}, report)
			if len(out) != len(test.want) {
				t.Fatalf("got %d entries, want %d", len(out), len(test.want))
			}
			for i, want := range test.want {
				row := (<-out).(playerevents.PlayerEventTrackListened).Content
				if row.Track != uri || row.Rating != want || row.StartedAt != int64(12345+i) {
					t.Fatalf("entry %d: %+v", i, row)
				}
			}
		})
	}
}

func TestTickStopsAfterResolutionOnPause(t *testing.T) {
	p := New().WithState(StatePause).WithResolver(&DumbResolver{duration: 120})
	p.SetContentURI("/data/mnt/external/MUSIC/song.mp3")
	if !p.needsTick() {
		t.Fatal("first metadata lookup was suppressed")
	}
	if err := p.Tick(); err != nil {
		t.Fatal(err)
	}
	if p.needsTick() || p.CurrentTrack.PlayingFor != 0 {
		t.Fatal("paused song still uses the playback ticker")
	}
	if err := p.SetState(StatePause, StateExecuting); err != nil || !p.needsTick() {
		t.Fatal("the ticker did not resume")
	}
}

func TestTickerParksAfterCountAndResumesForSeekOrRepeat(t *testing.T) {
	p := New().WithState(StateExecuting).WithClock(&staticClock{}).
		WithResolver(&DumbResolver{duration: 120}).
		WithPlayerEventEmitter(make(chan playerevents.PlayerEvent, 8))
	p.SetContentURI("/data/mnt/external/MUSIC/song.mp3")
	tick := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			if !p.needsTick() {
				t.Fatal("ticker parked before the end of the active interval")
			}
			if err := p.Tick(); err != nil {
				t.Fatal(err)
			}
		}
	}
	tick(60)
	if p.needsTick() {
		t.Fatal("a counted track kept its ticker")
	}
	p.noteSeek()
	tick(127)
	if p.needsTick() {
		t.Fatal("a seek kept its ticker beyond the confirmation window")
	}
	p.noteSeek()
	tick(3)
	p.endOfStream(120000000)
	tick(60)
	if len(p.emitter) != 2 || p.needsTick() {
		t.Fatal("repeat did not emit exactly one new listen and park the ticker again")
	}
}
