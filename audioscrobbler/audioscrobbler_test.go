package audioscrobbler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileLogRecoversAfterWriteFailure(t *testing.T) {
	original := Filename
	t.Cleanup(func() { Filename = original })
	Filename = t.TempDir()
	log := &FileLog{}
	if err := log.New("test", "NW-A55"); err != nil {
		t.Fatal(err)
	}
	if err := log.Add("unwritable"); err == nil {
		t.Fatal("expected a write error when log path is a directory")
	}

	Filename = filepath.Join(Filename, ".scrobbler.log")
	for _, record := range []string{"first track", "second track"} {
		if err := log.Add(record); err != nil {
			t.Fatal(err)
		}
	}
	content, err := os.ReadFile(Filename)
	if err != nil {
		t.Fatal(err)
	}
	want := Header + "#CLIENT/test on NW-A55\nfirst track\nsecond track\n"
	if string(content) != want {
		t.Fatalf("log = %q, want %q", content, want)
	}
}
