// Package custody 提供链账号助记词的信封加密（envelope encryption）。
//
// 结构：
//
//	助记词 --AES-256-GCM(DEK, AAD=mnemonic|userID|version)--> cipher
//	DEK    --KMS/KEK 包裹(AAD=dek|userID|version)--------------> wrappedDEK
//
// 数据库只存 cipher 与 wrappedDEK；明文助记词与 DEK 只在内存中出现。
package custody

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"strconv"
)

var (
	ErrInvalidKEK     = errors.New("invalid KEK: need 32 bytes (hex or base64)")
	ErrDecrypt        = errors.New("custody: decrypt failed")
	ErrProviderNotSet = errors.New("custody: key provider not configured")
)

const (
	nonceSize = 12
	keySize   = 32
)

// KeyProvider 抽象 KMS/HSM 或本地 KEK。
// aad 为附加认证数据（加密上下文），必须参与加解密校验。
type KeyProvider interface {
	WrapDEK(aad, dek []byte) ([]byte, error)
	UnwrapDEK(aad, wrapped []byte) ([]byte, error)
	EncryptData(aad, plain []byte) ([]byte, error)
	DecryptData(aad, ciphertext []byte) ([]byte, error)
}

// LocalKEK 用进程内的 32 字节 KEK 做 AES-256-GCM，适合开发/测试。
// 生产环境应使用云 KMS/HSM 实现 KeyProvider。
type LocalKEK struct {
	key []byte
}

func NewLocalKEK(key string) (*LocalKEK, error) {
	raw, err := parseKey(key)
	if err != nil {
		return nil, err
	}
	return &LocalKEK{key: raw}, nil
}

func (l *LocalKEK) WrapDEK(aad, dek []byte) ([]byte, error)       { return l.seal(aad, dek) }
func (l *LocalKEK) UnwrapDEK(aad, wrapped []byte) ([]byte, error) { return l.open(aad, wrapped) }
func (l *LocalKEK) EncryptData(aad, plain []byte) ([]byte, error) { return l.seal(aad, plain) }
func (l *LocalKEK) DecryptData(aad, ciphertext []byte) ([]byte, error) {
	return l.open(aad, ciphertext)
}

func (l *LocalKEK) seal(aad, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(l.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, nonceSize+len(plain)+gcm.Overhead())
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plain, aad)
	return out, nil
}

func (l *LocalKEK) open(aad, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < nonceSize {
		return nil, ErrDecrypt
	}
	block, err := aes.NewCipher(l.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce, body := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plain, err := gcm.Open(nil, nonce, body, aad)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

// KMSClient 抽象云 KMS 的最小接口；Encrypt/Decrypt 的 context 为加密上下文。
type KMSClient interface {
	Encrypt(context, plaintext []byte) ([]byte, error)
	Decrypt(context, ciphertext []byte) ([]byte, error)
}

// KMSKeyProvider 用 KMS 完成 DEK 包裹与数据加密。
type KMSKeyProvider struct {
	client KMSClient
}

func NewKMSKeyProvider(client KMSClient) (*KMSKeyProvider, error) {
	if client == nil {
		return nil, ErrProviderNotSet
	}
	return &KMSKeyProvider{client: client}, nil
}

func (k *KMSKeyProvider) WrapDEK(aad, dek []byte) ([]byte, error) {
	return k.client.Encrypt(aad, dek)
}
func (k *KMSKeyProvider) UnwrapDEK(aad, wrapped []byte) ([]byte, error) {
	return k.client.Decrypt(aad, wrapped)
}
func (k *KMSKeyProvider) EncryptData(aad, plain []byte) ([]byte, error) {
	return k.client.Encrypt(aad, plain)
}
func (k *KMSKeyProvider) DecryptData(aad, ciphertext []byte) ([]byte, error) {
	return k.client.Decrypt(aad, ciphertext)
}

// SealedSecret 是助记词的密文与包裹后的 DEK（均为 base64）。
type SealedSecret struct {
	CipherB64     string
	DEKWrappedB64 string
}

// Envelope 执行助记词的信封加密/解密。
type Envelope struct {
	provider KeyProvider
}

func NewEnvelope(provider KeyProvider) (*Envelope, error) {
	if provider == nil {
		return nil, ErrProviderNotSet
	}
	return &Envelope{provider: provider}, nil
}

func mnemonicAAD(userID string, keyVersion int) []byte {
	return []byte("mnemonic|" + userID + "|" + strconv.Itoa(keyVersion))
}

func dekAAD(userID string, keyVersion int) []byte {
	return []byte("dek|" + userID + "|" + strconv.Itoa(keyVersion))
}

func phoneAAD(userID string) []byte {
	return []byte("phone|" + userID)
}

// EncryptMnemonic 生成随机 DEK，加密助记词并包裹 DEK。
func (e *Envelope) EncryptMnemonic(userID string, keyVersion int, mnemonic string) (*SealedSecret, error) {
	if userID == "" || mnemonic == "" {
		return nil, errors.New("custody: empty userID or mnemonic")
	}
	dek := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, err
	}
	cipherBytes, err := sealWithKey(dek, mnemonicAAD(userID, keyVersion), []byte(mnemonic))
	if err != nil {
		return nil, err
	}
	wrapped, err := e.provider.WrapDEK(dekAAD(userID, keyVersion), dek)
	if err != nil {
		return nil, err
	}
	return &SealedSecret{
		CipherB64:     base64.StdEncoding.EncodeToString(cipherBytes),
		DEKWrappedB64: base64.StdEncoding.EncodeToString(wrapped),
	}, nil
}

// DecryptMnemonic 解包 DEK 并解出助记词。
func (e *Envelope) DecryptMnemonic(userID string, keyVersion int, cipherB64, wrappedB64 string) (string, error) {
	cipherBytes, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return "", ErrDecrypt
	}
	wrapped, err := base64.StdEncoding.DecodeString(wrappedB64)
	if err != nil {
		return "", ErrDecrypt
	}
	dek, err := e.provider.UnwrapDEK(dekAAD(userID, keyVersion), wrapped)
	if err != nil {
		return "", ErrDecrypt
	}
	if len(dek) != keySize {
		return "", ErrDecrypt
	}
	plain, err := openWithKey(dek, mnemonicAAD(userID, keyVersion), cipherBytes)
	if err != nil {
		return "", ErrDecrypt
	}
	return string(plain), nil
}

// EncryptPhone 加密手机号（用于展示/找回），AAD 绑定 userID。
func (e *Envelope) EncryptPhone(userID, phone string) (string, error) {
	if userID == "" || phone == "" {
		return "", errors.New("custody: empty userID or phone")
	}
	sealed, err := e.provider.EncryptData(phoneAAD(userID), []byte(phone))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptPhone 解密手机号。
func (e *Envelope) DecryptPhone(userID, cipherB64 string) (string, error) {
	sealed, err := base64.StdEncoding.DecodeString(cipherB64)
	if err != nil {
		return "", ErrDecrypt
	}
	plain, err := e.provider.DecryptData(phoneAAD(userID), sealed)
	if err != nil {
		return "", ErrDecrypt
	}
	return string(plain), nil
}

func sealWithKey(key, aad, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, nonceSize+len(plain)+gcm.Overhead())
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plain, aad)
	return out, nil
}

func openWithKey(key, aad, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < nonceSize {
		return nil, ErrDecrypt
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce, body := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, body, aad)
}

func parseKey(key string) ([]byte, error) {
	if key == "" {
		return nil, ErrInvalidKEK
	}
	if raw, err := hex.DecodeString(key); err == nil && len(raw) == keySize {
		return raw, nil
	}
	if raw, err := base64.StdEncoding.DecodeString(key); err == nil && len(raw) == keySize {
		return raw, nil
	}
	return nil, ErrInvalidKEK
}
