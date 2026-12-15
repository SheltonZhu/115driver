package ec115

import (
	"strings"
	"testing"
)

// Decrypt must reject a non-ECDH body (e.g. a short plain-text error response from
// the 115 gateway) with a diagnosable error instead of a panic. Before the fix the
// unvalidated length prefix decoded to a value larger than the body and the slice
// panicked with "slice bounds out of range [:N] with capacity 144".
func TestDecryptRejectsNonEcdhShortBody(t *testing.T) {
	c, err := NewEcdhCipher()
	if err != nil {
		t.Fatalf("NewEcdhCipher: %v", err)
	}
	for name, body := range map[string][]byte{
		"empty":          {},
		"short-json":     []byte(`{"state":false,"code":910001,"msg":"access too frequent"}`),
		"short-text":     []byte(`Internal Server Error`),
		"html-snippet":   []byte(`<html><body>403 Forbidden</body></html>`),
		"144-zero-bytes": make([]byte, 144),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := c.Decrypt(append([]byte(nil), body...))
			if err == nil {
				t.Fatalf("expected error for non-ECDH body, got nil")
			}
			if strings.Contains(err.Error(), "slice bounds out of range") {
				t.Errorf("Decrypt should validate length before slicing, got panic-derived error: %v", err)
			}
			t.Logf("err = %v", err)
		})
	}
}
