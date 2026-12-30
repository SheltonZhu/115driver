package ec115

import (
	"bytes"
	"crypto/aes"
	"crypto/elliptic"
	"math/big"
	"testing"
)

// TestNewEcdhCipherLeadingZeroSharedSecret uses a fixed P-224 private scalar
// (k = 190, i.e. 0xbe) whose shared secret X-coordinate with remotePubKey starts
// with 0x00 (0x0043b524..., so big.Int.Bytes() returns 27 bytes instead of 28),
// and verifies that key and iv are derived from the fixed-width 28-byte
// big-endian X-coordinate expected by the 115 server.
func TestNewEcdhCipherLeadingZeroSharedSecret(t *testing.T) {
	curve := elliptic.P224()
	rx := new(big.Int).SetBytes(remotePubKey[:p224BaseLen])
	ry := new(big.Int).SetBytes(remotePubKey[p224BaseLen:])

	priv := []byte{0xbe} // smallest scalar k >= 1 where (k * remotePubKey).X < 2^216
	sx, _ := curve.ScalarMult(rx, ry, priv)
	if len(sx.Bytes()) != p224BaseLen-1 {
		t.Fatalf("expected 27-byte unpadded X-coordinate, got %d bytes", len(sx.Bytes()))
	}

	px, py := curve.ScalarBaseMult(priv)
	c, err := newEcdhCipherFromKey(curve, priv, px, py)
	if err != nil {
		t.Fatalf("newEcdhCipherFromKey: %v", err)
	}

	wantSecret := make([]byte, p224BaseLen)
	sx.FillBytes(wantSecret)

	wantKey := wantSecret[:aes.BlockSize]
	wantIV := wantSecret[len(wantSecret)-aes.BlockSize:]

	if !bytes.Equal(c.key, wantKey) {
		t.Errorf("key mismatch:\ngot:  %x\nwant: %x", c.key, wantKey)
	}
	if !bytes.Equal(c.iv, wantIV) {
		t.Errorf("iv mismatch:\ngot:  %x\nwant: %x", c.iv, wantIV)
	}
	if c.key[0] != 0x00 {
		t.Errorf("expected key[0] == 0x00 for leading-zero shared secret, got 0x%02x", c.key[0])
	}
	if len(c.pubKey) != p224BaseLen+2 {
		t.Errorf("pubKey len = %d, want %d", len(c.pubKey), p224BaseLen+2)
	}
}

func TestNewEcdhCipherNormalSharedSecret(t *testing.T) {
	curve := elliptic.P224()
	rx := new(big.Int).SetBytes(remotePubKey[:p224BaseLen])
	ry := new(big.Int).SetBytes(remotePubKey[p224BaseLen:])

	priv := []byte{0x01}
	sx, _ := curve.ScalarMult(rx, ry, priv)
	if len(sx.Bytes()) != p224BaseLen {
		t.Fatalf("expected 28-byte X-coordinate, got %d bytes", len(sx.Bytes()))
	}

	px, py := curve.ScalarBaseMult(priv)
	c, err := newEcdhCipherFromKey(curve, priv, px, py)
	if err != nil {
		t.Fatalf("newEcdhCipherFromKey: %v", err)
	}

	wantSecret := sx.Bytes()
	if !bytes.Equal(c.key, wantSecret[:aes.BlockSize]) {
		t.Errorf("key mismatch:\ngot:  %x\nwant: %x", c.key, wantSecret[:aes.BlockSize])
	}
	if !bytes.Equal(c.iv, wantSecret[len(wantSecret)-aes.BlockSize:]) {
		t.Errorf("iv mismatch:\ngot:  %x\nwant: %x", c.iv, wantSecret[len(wantSecret)-aes.BlockSize:])
	}
}
