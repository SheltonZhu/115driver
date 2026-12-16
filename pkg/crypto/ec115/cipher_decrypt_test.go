package ec115

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/pierrec/lz4/v4"
)

// newFixedCipher returns an EcdhCipher with deterministic key/iv material so the
// decryption of a given non-ECDH body is reproducible. NewEcdhCipher derives a
// fresh random key per call, which made the rejection test below flaky: with
// some keys the garbage plaintext happens to form a lz4 block the decoder accepts.
func newFixedCipher() *EcdhCipher {
	key := make([]byte, 32)
	iv := make([]byte, aes.BlockSize)
	for i := range key {
		key[i] = byte(0x11 + i)
	}
	for i := range iv {
		iv[i] = byte(0xA0 + i)
	}
	return &EcdhCipher{key: key, iv: iv}
}

// Decrypt must reject a non-ECDH body (e.g. a short plain-text error response from
// the 115 gateway) with a diagnosable error instead of a panic. Before the fix the
// unvalidated length prefix decoded to a value larger than the body and the slice
// panicked with "slice bounds out of range [:N] with capacity 144".
func TestDecryptRejectsNonEcdhShortBody(t *testing.T) {
	c := newFixedCipher()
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

// A body whose decryption starts with 00 00 decodes a zero lz4 length. lz4.UncompressBlock
// accepts an empty source as (0, nil), so without an explicit guard Decrypt would return
// empty plaintext and a nil error for a non-ECDH response. Build that body deterministically
// by CBC-encrypting a block that starts with 00 00 under the fixed key.
func TestDecryptRejectsZeroLengthHeader(t *testing.T) {
	c := newFixedCipher()
	block, err := aes.NewCipher(c.key)
	if err != nil {
		t.Fatalf("NewCipher: %v", err)
	}
	plain := make([]byte, 2*aes.BlockSize) // starts with 00 00 => length header 0
	body := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, c.iv).CryptBlocks(body, plain)

	text, err := c.Decrypt(body)
	if err == nil {
		t.Fatalf("Decrypt returned %d bytes with nil error, want zero-length header rejection", len(text))
	}
	if !strings.Contains(err.Error(), "zero-length") {
		t.Errorf("Decrypt error = %v, want zero-length header error", err)
	}
}

// TestDecryptValidPayloadRoundTrip is the happy path for the length-header
// validation: a well-formed [2-byte little-endian lz4 length][lz4 block]
// payload — the shape the 115 gateway returns — must survive Encrypt/Decrypt
// unchanged, including payloads whose encrypted form spans multiple AES
// blocks.
func TestDecryptValidPayloadRoundTrip(t *testing.T) {
	c, err := NewEcdhCipher()
	if err != nil {
		t.Fatalf("NewEcdhCipher: %v", err)
	}
	original := append(
		[]byte(`{"status":1,"error":"0","data":{"upload_id":"115"}}`),
		bytes.Repeat([]byte("0123456789abcdef"), 64)...,
	) // > 16 bytes, so the encrypted form spans multiple AES blocks

	comp := make([]byte, lz4.CompressBlockBound(len(original)))
	n, err := lz4.CompressBlock(original, comp, nil)
	if err != nil {
		t.Fatalf("CompressBlock: %v", err)
	}
	payload := make([]byte, 2+n)
	binary.LittleEndian.PutUint16(payload[:2], uint16(n))
	copy(payload[2:], comp[:n])

	enc, err := c.Encrypt(payload)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if len(enc)%aes.BlockSize != 0 {
		t.Fatalf("Encrypt returned %d bytes, want a multiple of the AES block size", len(enc))
	}
	dec, err := c.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt(valid payload): %v", err)
	}
	if !bytes.Equal(dec, original) {
		t.Errorf("round-trip mismatch: got %d bytes %q, want %q", len(dec), dec, original)
	}
}
