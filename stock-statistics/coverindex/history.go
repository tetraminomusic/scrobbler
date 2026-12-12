package main

import (
	"bytes"
	"strings"
)

// Return slices into the scanner buffer. Callers only retain strings for new
// tracks; repeated plays and skips do not allocate a row or a field array.
func listenedFields(line []byte) (prefix, length, stamp []byte, ok bool) {
	_, afterArtist, ok := bytes.Cut(line, []byte{'\t'})
	if !ok {
		return nil, nil, nil, false
	}
	_, afterAlbum, ok := bytes.Cut(afterArtist, []byte{'\t'})
	if !ok {
		return nil, nil, nil, false
	}
	title, afterTags, ok := bytes.Cut(afterAlbum, []byte{'\t'})
	if !ok || len(title) == 0 {
		return nil, nil, nil, false
	}
	_, afterNumber, ok := bytes.Cut(afterTags, []byte{'\t'})
	if !ok {
		return nil, nil, nil, false
	}
	length, tail, ok := bytes.Cut(afterNumber, []byte{'\t'})
	if !ok || !bytes.HasPrefix(tail, []byte("L\t")) {
		return nil, nil, nil, false
	}
	stamp, _, _ = bytes.Cut(tail[2:], []byte{'\t'})
	return line[:len(line)-len(afterTags)-1], length, stamp, true
}

func diaryTags(raw, emptyArtist string) tags {
	artist, rest, _ := strings.Cut(raw, "\t")
	album, title, _ := strings.Cut(rest, "\t")
	if artist == "" {
		artist = emptyArtist
	}
	if album == "" {
		album = "Без альбома"
	}
	return tags{artist, album, title}
}
