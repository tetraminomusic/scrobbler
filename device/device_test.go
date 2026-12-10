package device

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGetModelReturnsUsableFallbackForMalformedXML(t *testing.T) {
	original := Capabilities
	t.Cleanup(func() { Capabilities = original })
	Capabilities = filepath.Join(t.TempDir(), "capabilities.xml")
	if err := os.WriteFile(Capabilities, []byte("<devices><device>"), 0600); err != nil {
		t.Fatal(err)
	}
	model, err := GetModel()
	if err == nil || model == nil {
		t.Fatalf("expected fallback and decode error, got model %+v and error %v", model, err)
	}
	if model.Device.Identification.Model != "" {
		t.Errorf("unexpected model: %q", model.Device.Identification.Model)
	}
}
