package audioplayer

import (
	"fmt"
	"scrobbler/parser"
	"scrobbler/playerevents"
	"testing"
)

func TestBeepPlaybackOnMicroSD(t *testing.T) {
	const musicURI = "/data/mnt/external/MUSIC/song.mp3"
	const musicID = "TK_MUSIC_PID_324_PKT_131072_QUE_5_3"
	const beepID = "TK_BEEP_PID_333_PKT_131072_QUE_5_2"
	entries := make(chan parser.Event, 1)
	emitted := make(chan playerevents.PlayerEvent, 4)
	pp := parser.LogParser{}
	pp.Subscribe(&entries)
	p := New().WithResolver(&DumbResolver{duration: 208}).WithClock(&staticClock{}).
		WithPlayerEventEmitter(emitted).WithState(StateLoaded)
	parse := func(line string) {
		t.Helper()
		if err := pp.Parse(line); err != nil {
			t.Fatal(err)
		}
		select {
		case event := <-entries:
			p.consumeEvent(event, func(err error) {
				if err != nil {
					t.Fatal(err)
				}
			})
		default:
		}
	}
	pair := func(demux, render int, from, to string) {
		t.Helper()
		transition := fmt.Sprintf("componentOnStateChange: [OMX_State%s]->[OMX_State%s]", from, to)
		parse(fmt.Sprintf("[DmcOmxDemuxerCmp.c:5568] [tid:%d] %s", demux, transition))
		parse(fmt.Sprintf("[DmcAndroidAudioRendererCmp.c:1567] [tid:%d] %s", render, transition))
	}
	tick := func(count int) {
		t.Helper()
		for i := 0; i < count; i++ {
			if err := p.Tick(); err != nil {
				t.Fatal(err)
			}
		}
	}
	startBeep := func() {
		parse("[DmcOmxDemuxerCmp.c:2487] [tid:866] content URI: /opt2/systemsound/WM_BEEP_Start.wav")
		pair(866, 868, "Loaded", "Idle")
		pair(866, 868, "Idle", "Pause")
		parse("[I| 319|SS |SoundServiceImpl.cc:298] Track[" + beepID + "] has been created")
		pair(866, 868, "Pause", "Executing")
		parse("[GapPlayerCmdHandlerPlay.c:533] [tid:424] Preparing next track.")
	}
	endBeep := func() {
		parse("[DmcAndroidAudioRendererCmp.c:1305] [tid:868] EOS received. nFilledLen = [0], nTimeStamp = [0]")
		pair(866, 868, "Executing", "Idle")
		pair(866, 868, "Idle", "Loaded")
		parse("[I| 319|SS |SoundServiceImpl.cc:348] Track[" + beepID + "] has been destroyed")
	}

	parse("[DmcOmxDemuxerCmp.c:2487] [tid:861] content URI: " + musicURI)
	pair(861, 864, "Loaded", "Idle")
	startBeep()
	tick(1)
	if p.CurrentTrack.PlayingFor != 0 || p.Preparing {
		t.Fatalf("beep started the music clock or preloading: %+v", p.CurrentTrack)
	}
	endBeep()
	pair(861, 864, "Idle", "Pause")
	parse("[I| 319|SS |SoundServiceImpl.cc:298] Track[" + musicID + "] has been created")
	pair(861, 864, "Pause", "Executing")
	tick(60)

	startBeep()
	pair(861, 864, "Executing", "Pause")
	tick(10)
	if p.CurrentTrack.PlayingFor != 60 {
		t.Fatalf("music time advanced during pause: %d", p.CurrentTrack.PlayingFor)
	}
	pair(861, 864, "Pause", "Executing")
	endBeep()
	tick(43)
	if len(emitted) != 0 {
		t.Fatal("track was logged before the threshold")
	}
	tick(1)
	tick(104)
	parse("[DmcAndroidAudioRendererCmp.c:1305] [tid:864] EOS received. nFilledLen = [0], nTimeStamp = [208000000]")
	pair(861, 864, "Executing", "Idle")
	pair(861, 864, "Idle", "Loaded")
	parse("[I| 319|SS |SoundServiceImpl.cc:348] Track[" + musicID + "] has been destroyed")
	if len(emitted) != 1 {
		t.Fatalf("emitted %d events, want one play", len(emitted))
	}
	got := (<-emitted).(playerevents.PlayerEventTrackListened).Content
	if !got.Rating || got.Track != musicURI || got.StartedAt != 12345 {
		t.Fatalf("wrong play: %+v", got)
	}
}
