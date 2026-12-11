// Package wallet 提供与 App 端 walletapi 一致的 BIP39/BIP44(BTY) 密钥派生。
//
// 派生规则（与 App 的 Walletapi.NewWalletFromMnemonic_v2(BTY, mnem) 一致）：
//
//	mnemonic --BIP39--> seed --BIP32--> m/44'/0x80003333'/0'/0/0
//
// 地址为 chain33 1x 地址（btcbase，version 0x00）。
package wallet

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"

	"github.com/33cn/chain33/common/address"
	"github.com/btcsuite/btcd/btcec"
	"github.com/tyler-smith/go-bip39"
)

const (
	// BtyCoinType 与 App walletapi 的 TypeTransfer["BTY"] 一致（0x80003333）。
	BtyCoinType uint32 = 0x80003333

	purpose        uint32 = 44 | 0x80000000
	account        uint32 = 0x80000000
	change         uint32 = 0
	addressIndex   uint32 = 0
	DerivationPath        = "m/44'/0x3333'/0'/0/0"
)

var (
	ErrInvalidMnemonic = errors.New("invalid mnemonic")
	ErrInvalidPath     = errors.New("invalid derivation path")
)

// Key 是派生出的链账号密钥。
type Key struct {
	PrivateKey []byte // 32 字节 secp256k1 私钥
	PublicKey  []byte // 33 字节压缩公钥
	Address    string // chain33 1x 地址
}

// GenerateMnemonic 生成 BIP39 助记词。bitSize=128 时 12 个单词。
func GenerateMnemonic(bitSize int) (string, error) {
	if bitSize != 128 && bitSize != 160 && bitSize != 256 {
		return "", fmt.Errorf("unsupported mnemonic bit size: %d", bitSize)
	}
	entropy, err := bip39.NewEntropy(bitSize)
	if err != nil {
		return "", err
	}
	return bip39.NewMnemonic(entropy)
}

// ValidateMnemonic 校验助记词（单词与校验和）。
func ValidateMnemonic(mnemonic string) bool {
	return bip39.IsMnemonicValid(mnemonic)
}

// DeriveBTYKey 由助记词派生 BTY 链账号密钥（与 App walletapi 一致）。
func DeriveBTYKey(mnemonic string) (*Key, error) {
	if !ValidateMnemonic(mnemonic) {
		return nil, ErrInvalidMnemonic
	}
	seed, err := bip39.NewSeedWithErrorChecking(mnemonic, "")
	if err != nil {
		return nil, fmt.Errorf("bip39 seed: %w", err)
	}
	priv, err := derivePrivateKey(seed, []uint32{purpose, BtyCoinType, account, change, addressIndex})
	if err != nil {
		return nil, err
	}
	privKey, pubKey := btcec.PrivKeyFromBytes(btcec.S256(), pad32(priv.Bytes()))
	compressed := pubKey.SerializeCompressed()
	return &Key{
		PrivateKey: pad32(privKey.Serialize()),
		PublicKey:  compressed,
		Address:    address.PubKeyToAddr(compressed),
	}, nil
}

// PrivateKeyHex 返回 64 位十六进制私钥，便于与现有工具/签名服务对接。
func (k *Key) PrivateKeyHex() string { return hex.EncodeToString(k.PrivateKey) }

// PublicKeyHex 返回 66 位十六进制压缩公钥。
func (k *Key) PublicKeyHex() string { return hex.EncodeToString(k.PublicKey) }

// derivePrivateKey 执行 BIP32 CKDpriv。
func derivePrivateKey(seed []byte, path []uint32) (*big.Int, error) {
	if len(path) == 0 {
		return nil, ErrInvalidPath
	}
	mac := hmac.New(sha512.New, []byte("Bitcoin seed"))
	mac.Write(seed)
	sum := mac.Sum(nil)
	key := new(big.Int).SetBytes(sum[:32])
	chainCode := sum[32:]

	curveN := btcec.S256().N
	for _, index := range path {
		var data []byte
		if index >= 0x80000000 {
			// 硬化子密钥：0x00 || ser256(k_par)
			data = append([]byte{0x00}, pad32(key.Bytes())...)
		} else {
			// 非硬化：serP(point(k_par))
			_, pub := btcec.PrivKeyFromBytes(btcec.S256(), pad32(key.Bytes()))
			data = pub.SerializeCompressed()
		}
		data = append(data, byte(index>>24), byte(index>>16), byte(index>>8), byte(index))

		mac = hmac.New(sha512.New, chainCode)
		mac.Write(data)
		sum = mac.Sum(nil)
		il := new(big.Int).SetBytes(sum[:32])
		key = new(big.Int).Add(il, key)
		key.Mod(key, curveN)
		if key.Sign() == 0 {
			return nil, errors.New("invalid derived key")
		}
		chainCode = sum[32:]
	}
	return key, nil
}

func pad32(b []byte) []byte {
	if len(b) >= 32 {
		return b[len(b)-32:]
	}
	out := make([]byte, 32)
	copy(out[32-len(b):], b)
	return out
}
