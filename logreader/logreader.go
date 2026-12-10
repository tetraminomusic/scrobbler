package logreader

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// The original Android logger header is 20 bytes. A zero value in the
// header-size field denotes this version, where the field was padding.
const HeaderLength = 20

func BufRead(f *bufio.Reader, messages chan []byte) error {
	for {
		buffer := make([]byte, 5*1024)
		// The driver returns one log entry per read.
		n, err := f.Read(buffer)
		if n > 0 {
			messages <- buffer[:n]
		}
		if err != nil {
			return err
		}
	}
}

// Read delivers entries while the source is open and closes entries on return.
func Read(source *bufio.Reader, entries chan string, readFunc func(*bufio.Reader, chan []byte) error, errCh chan error) {
	defer close(entries)
	messages := make(chan []byte)
	readErr := make(chan error, 1)
	go func() {
		defer close(messages)
		readErr <- readFunc(source, messages)
	}()

	for packet := range messages {
		line, err := decodeEntry(packet)
		if err != nil {
			errCh <- err
			continue
		}
		entries <- line
	}
	if err := <-readErr; err != nil && !errors.Is(err, io.EOF) {
		errCh <- err
	}
}

func decodeEntry(packet []byte) (string, error) {
	if len(packet) < HeaderLength {
		return "", fmt.Errorf("truncated logger header: %d bytes", len(packet))
	}
	payloadLength := int(binary.LittleEndian.Uint16(packet[:2]))
	headerLength := int(binary.LittleEndian.Uint16(packet[2:4]))
	if headerLength == 0 {
		headerLength = HeaderLength
	}
	if headerLength < HeaderLength || payloadLength == 0 || headerLength+payloadLength > len(packet) {
		return "", fmt.Errorf("invalid logger entry: header %d, payload %d, received %d bytes", headerLength, payloadLength, len(packet))
	}

	msg := bytes.TrimRight(packet[headerLength:headerLength+payloadLength], "\x00")
	msg = bytes.ReplaceAll(msg, []byte("\n"), []byte(" "))
	msg = bytes.ReplaceAll(msg, []byte("\x00"), []byte("\t"))
	return string(msg), nil
}
