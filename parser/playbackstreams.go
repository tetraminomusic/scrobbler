package parser

import (
	"path"
	"strings"
)

const rendererSource = "[DmcAndroidAudioRendererCmp.c:"
const loadedState = "OMX_StateLoaded"

func IsSystemSound(uri string) bool {
	return strings.HasPrefix(path.Clean(strings.TrimPrefix(uri, "file://")), "/opt2/systemsound/")
}

type componentTransition struct {
	before string
	after  string
	system bool
}

// Sony logs a demuxer and a renderer for each playback chain. The URI identifies
// the demuxer. The renderer repeats its state transitions on a different thread.
type playbackStreams struct {
	systemDemuxers  map[string]bool
	systemRenderers map[string]bool
	lastDemux       componentTransition
	musicRenderer   string
}

func threadID(header string) string {
	_, tail, ok := strings.Cut(header, "[tid:")
	if !ok {
		return ""
	}
	id, _, ok := strings.Cut(tail, "]")
	if !ok {
		return ""
	}
	return id
}

func (s *playbackStreams) ignoreURI(header, uri string) bool {
	tid := threadID(header)
	if !IsSystemSound(uri) {
		delete(s.systemDemuxers, tid)
		return false
	}
	if tid != "" {
		if s.systemDemuxers == nil {
			s.systemDemuxers = make(map[string]bool)
		}
		s.systemDemuxers[tid] = true
	}
	return true
}

func (s *playbackStreams) systemSoundActive() bool {
	return len(s.systemDemuxers) != 0 || len(s.systemRenderers) != 0
}

func (s *playbackStreams) ignoreState(header, before, after string) bool {
	tid := threadID(header)
	if tid == "" {
		return s.systemSoundActive()
	}
	if !strings.Contains(header, rendererSource) {
		system := s.systemDemuxers[tid]
		s.lastDemux = componentTransition{before: before, after: after, system: system}
		if after == loadedState {
			delete(s.systemDemuxers, tid)
		}
		return system
	}

	system := s.systemRenderers[tid]
	if s.lastDemux.before == before && s.lastDemux.after == after {
		if s.lastDemux.system && tid != s.musicRenderer {
			if s.systemRenderers == nil {
				s.systemRenderers = make(map[string]bool)
			}
			s.systemRenderers[tid] = true
			system = true
		} else if !s.lastDemux.system && !system {
			s.musicRenderer = tid
		}
		s.lastDemux = componentTransition{}
	}
	if after == loadedState {
		delete(s.systemRenderers, tid)
		if tid == s.musicRenderer {
			s.musicRenderer = ""
		}
	}
	return system || (s.systemSoundActive() && tid != s.musicRenderer)
}

func (s *playbackStreams) ignoreEndOfStream(header string) bool {
	tid := threadID(header)
	return s.systemDemuxers[tid] || s.systemRenderers[tid] ||
		(s.systemSoundActive() && (tid == "" || tid != s.musicRenderer))
}
