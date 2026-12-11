package wallet

import (
	"encoding/hex"
	"strings"
	"testing"
)

// 向量来自 App 端 walletapi：
// NewWalletFromMnemonic_v2(BTY, mnem).NewKeyPriv(0)/NewKeyPub(0)/NewAddress(0)
const vectorMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestDeriveBTYKeyVector(t *testing.T) {
	key, err := DeriveBTYKey(vectorMnemonic)
	if err != nil {
		t.Fatalf("DeriveBTYKey: %v", err)
	}
	if got, want := hex.EncodeToString(key.PrivateKey), "e26dc9426b11ab982db2ca8558f5e7e6c4d0107322843865204b99851d32403f"; got != want {
		t.Fatalf("private key mismatch:\n got %s\nwant %s", got, want)
	}
	if got, want := hex.EncodeToString(key.PublicKey), "03419a2135b0ffbcd7a06b00c8c7b9d484eaf8de986fa180fb3021ecbf94dee90f"; got != want {
		t.Fatalf("public key mismatch:\n got %s\nwant %s", got, want)
	}
	if got, want := key.Address, "1aW9d1GMxsx64JnHDpTYYV9cJKZ3P64Px"; got != want {
		t.Fatalf("address mismatch:\n got %s\nwant %s", got, want)
	}
}

func TestGenerateMnemonic(t *testing.T) {
	mnemonic, err := GenerateMnemonic(128)
	if err != nil {
		t.Fatalf("GenerateMnemonic: %v", err)
	}
	if words := strings.Fields(mnemonic); len(words) != 12 {
		t.Fatalf("expected 12 words, got %d: %q", len(words), mnemonic)
	}
	if !ValidateMnemonic(mnemonic) {
		t.Fatalf("generated mnemonic is invalid: %q", mnemonic)
	}
	key, err := DeriveBTYKey(mnemonic)
	if err != nil {
		t.Fatalf("derive generated mnemonic: %v", err)
	}
	if key.Address == "" || len(key.PrivateKey) != 32 || len(key.PublicKey) != 33 {
		t.Fatalf("unexpected key: %+v", key)
	}
}

func TestInvalidMnemonic(t *testing.T) {
	if _, err := DeriveBTYKey("not a valid mnemonic"); err == nil {
		t.Fatal("expected error for invalid mnemonic")
	}
}
