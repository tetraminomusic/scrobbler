package logreader

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
)

func loggerPacket(payload string, headerLen int) []byte {
	size := headerLen
	if size == 0 {
		size = HeaderLength
	}
	packet := make([]byte, size, size+len(payload))
	binary.LittleEndian.PutUint16(packet[0:2], uint16(len(payload)))
	binary.LittleEndian.PutUint16(packet[2:4], uint16(headerLen))
	return append(packet, payload...)
}

func TestReadRejectsTruncationAndContinues(t *testing.T) {
	// A 256-byte payload makes the first byte of the length field zero.
	payload := "\x04hagodaemon\x00" + strings.Repeat("x", 243) + "\x00"
	if len(payload) != 256 {
		t.Fatal("invalid fixture length")
	}
	packet := loggerPacket(payload, 0)
	readFailed := errors.New("device reader stopped")
	read := func(_ *bufio.Reader, messages chan []byte) error {
		messages <- packet[:8]
		messages <- packet[:len(packet)-1]
		messages <- packet
		messages <- loggerPacket("\x04hagodaemon\x00next\nline\x00", 24)
		return readFailed
	}
	entries := make(chan string, 2)
	readErrors := make(chan error, 3)
	Read(nil, entries, read, readErrors)

	for _, want := range []string{"\x04hagodaemon\t" + strings.Repeat("x", 243), "\x04hagodaemon\tnext line"} {
		if got, ok := <-entries; !ok || got != want {
			t.Fatalf("entry = %q, want %q", got, want)
		}
	}
	if _, ok := <-entries; ok {
		t.Fatal("entries channel still contains a record")
	}
	if len(readErrors) != 3 {
		t.Fatalf("received %d read errors, want 3", len(readErrors))
	}
	<-readErrors
	<-readErrors
	if err := <-readErrors; !errors.Is(err, readFailed) {
		t.Fatalf("read error = %v, want %v", err, readFailed)
	}
}

func TestBufReadSendsActualPacketLength(t *testing.T) {
	packet := loggerPacket("\x04sony\x00line\x00", 0)
	entries := make(chan []byte, 1)
	if err := BufRead(bufio.NewReader(bytes.NewReader(packet)), entries); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if got := <-entries; !bytes.Equal(got, packet) {
		t.Fatalf("received %d bytes, want %d", len(got), len(packet))
	}
}

func FuzzDecodeEntry(f *testing.F) {
	f.Add([]byte{})
	f.Add(loggerPacket("\x04sony\x00msg\x00", 0))
	f.Add(loggerPacket("\x04sony\x00msg\x00", 24))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = decodeEntry(data)
	})
}
