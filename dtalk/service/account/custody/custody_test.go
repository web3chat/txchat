package custody

import (
	"encoding/base64"
	"strings"
	"testing"
)

const testKEK = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func newTestEnvelope(t *testing.T) *Envelope {
	t.Helper()
	provider, err := NewLocalKEK(testKEK)
	if err != nil {
		t.Fatalf("NewLocalKEK: %v", err)
	}
	env, err := NewEnvelope(provider)
	if err != nil {
		t.Fatalf("NewEnvelope: %v", err)
	}
	return env
}

func TestEnvelopeMnemonicRoundTrip(t *testing.T) {
	env := newTestEnvelope(t)
	mnemonic := "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	sealed, err := env.EncryptMnemonic("u_0011223344556677", 1, mnemonic)
	if err != nil {
		t.Fatalf("EncryptMnemonic: %v", err)
	}
	if sealed.CipherB64 == "" || sealed.DEKWrappedB64 == "" {
		t.Fatalf("empty sealed secret: %+v", sealed)
	}
	if strings.Contains(sealed.CipherB64, mnemonic) {
		t.Fatal("ciphertext contains plaintext mnemonic")
	}
	got, err := env.DecryptMnemonic("u_0011223344556677", 1, sealed.CipherB64, sealed.DEKWrappedB64)
	if err != nil {
		t.Fatalf("DecryptMnemonic: %v", err)
	}
	if got != mnemonic {
		t.Fatalf("mnemonic mismatch: got %q", got)
	}
}

func TestEnvelopeBindsUserAndVersion(t *testing.T) {
	env := newTestEnvelope(t)
	mnemonic := "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	sealed, err := env.EncryptMnemonic("u_0011223344556677", 1, mnemonic)
	if err != nil {
		t.Fatalf("EncryptMnemonic: %v", err)
	}
	if _, err := env.DecryptMnemonic("u_ffffffffffffffff", 1, sealed.CipherB64, sealed.DEKWrappedB64); err == nil {
		t.Fatal("expected failure for wrong userID")
	}
	if _, err := env.DecryptMnemonic("u_0011223344556677", 2, sealed.CipherB64, sealed.DEKWrappedB64); err == nil {
		t.Fatal("expected failure for wrong key version")
	}
}

func TestEnvelopeTamper(t *testing.T) {
	env := newTestEnvelope(t)
	mnemonic := "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	sealed, err := env.EncryptMnemonic("u_0011223344556677", 1, mnemonic)
	if err != nil {
		t.Fatalf("EncryptMnemonic: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(sealed.CipherB64)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0x01
	if _, err := env.DecryptMnemonic("u_0011223344556677", 1, base64.StdEncoding.EncodeToString(raw), sealed.DEKWrappedB64); err == nil {
		t.Fatal("expected failure for tampered ciphertext")
	}
}

func TestEnvelopePhone(t *testing.T) {
	env := newTestEnvelope(t)
	phone := "13800138000"
	cipher, err := env.EncryptPhone("u_0011223344556677", phone)
	if err != nil {
		t.Fatalf("EncryptPhone: %v", err)
	}
	got, err := env.DecryptPhone("u_0011223344556677", cipher)
	if err != nil {
		t.Fatalf("DecryptPhone: %v", err)
	}
	if got != phone {
		t.Fatalf("phone mismatch: got %q", got)
	}
	if _, err := env.DecryptPhone("u_ffffffffffffffff", cipher); err == nil {
		t.Fatal("expected failure for wrong userID")
	}
}

func TestInvalidKEK(t *testing.T) {
	if _, err := NewLocalKEK("short"); err == nil {
		t.Fatal("expected error for short KEK")
	}
}
