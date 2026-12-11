package service

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system/crypto/secp256k1"

	"github.com/web3chat/txchat/dtalk/service/account/model"
)

// MsgKeyCertDomain 是消息身份公钥绑定证书的域分隔符版本。
const MsgKeyCertDomain = "tanxin-msg-key-v1"

const (
	certValidity   = 365 * 24 * time.Hour
	certNotBefore  = 5 * time.Minute
	maxDeviceIDLen = 64
)

var (
	ErrInvalidMsgPubKey = errors.New("account: invalid message public key")
	ErrInvalidDeviceID  = errors.New("account: invalid device id")
)

// MessageKeyView 是返回给 App 的消息公钥视图（不含任何私钥）。
type MessageKeyView struct {
	UserID      string `json:"user_id"`
	ChatAddress string `json:"chat_address"`
	DeviceID    string `json:"device_id"`
	PubKey      string `json:"pub_key"`
	Cert        string `json:"cert"`
	ChainPubKey string `json:"chain_pub_key"`
	KeyVersion  int32  `json:"key_version"`
}

// RegisterMessageKey 保存客户端生成的消息身份公钥，并用该账号的托管链密钥
// 签发「地址 + 公钥 + 设备」绑定证书。私钥不会上传。
func (s *Service) RegisterMessageKey(userID, deviceID, pubKey string, keyVersion int32) (*MessageKeyView, error) {
	acc, err := s.dao.GetAccountByUserID(userID)
	if err != nil {
		return nil, err
	}
	if acc == nil || acc.Status != model.AccountStatusNormal {
		return nil, ErrAccountNotFound
	}
	pubKey, err = normalizeMsgPubKey(pubKey)
	if err != nil {
		return nil, err
	}
	deviceID, err = normalizeDeviceID(deviceID)
	if err != nil {
		return nil, err
	}
	if keyVersion <= 0 {
		keyVersion = 1
	}

	chainKey, err := s.DeriveKey(userID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	notBefore := now.Add(-certNotBefore).Unix()
	notAfter := now.Add(certValidity).Unix()

	payload := certPayload(acc.ChatAddress, userID, pubKey, deviceID, keyVersion, notBefore, notAfter)
	cr, err := crypto.New("secp256k1")
	if err != nil {
		return nil, err
	}
	priv, err := cr.PrivKeyFromBytes(chainKey.PrivateKey)
	if err != nil {
		return nil, err
	}
	sig := priv.Sign([]byte(payload))
	cert := base64.StdEncoding.EncodeToString([]byte(payload)) + "." + hex.EncodeToString(sig.Bytes())

	k := &model.MessageKey{
		UserID:      userID,
		ChatAddress: acc.ChatAddress,
		DeviceID:    deviceID,
		PubKey:      pubKey,
		Cert:        cert,
		KeyVersion:  keyVersion,
		Status:      model.MessageKeyStatusActive,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.dao.UpsertMessageKey(k); err != nil {
		return nil, fmt.Errorf("save message key: %w", err)
	}
	s.audit(userID, "msgkey_register", "account-service", "", "", 0, "register message identity key")
	return &MessageKeyView{
		UserID:      userID,
		ChatAddress: acc.ChatAddress,
		DeviceID:    deviceID,
		PubKey:      pubKey,
		Cert:        cert,
		ChainPubKey: chainKey.PublicKeyHex(),
		KeyVersion:  keyVersion,
	}, nil
}

// GetMessageKeys 返回某地址所有生效中的消息公钥和绑定证书。
// 证书由该地址的托管链密钥签发，客户端可自行验签。
func (s *Service) GetMessageKeys(requesterUserID, address string) (string, []MessageKeyView, error) {
	acc, err := s.dao.GetAccountByChatAddress(strings.TrimSpace(address))
	if err != nil {
		return "", nil, err
	}
	if acc == nil {
		return "", nil, ErrAccountNotFound
	}
	chainKey, err := s.DeriveKey(acc.UserID)
	if err != nil {
		return "", nil, err
	}
	rows, err := s.dao.GetActiveMessageKeys(acc.ChatAddress)
	if err != nil {
		return "", nil, err
	}
	views := make([]MessageKeyView, 0, len(rows))
	for _, row := range rows {
		views = append(views, MessageKeyView{
			UserID:      row.UserID,
			ChatAddress: row.ChatAddress,
			DeviceID:    row.DeviceID,
			PubKey:      row.PubKey,
			Cert:        row.Cert,
			ChainPubKey: chainKey.PublicKeyHex(),
			KeyVersion:  row.KeyVersion,
		})
	}
	if requesterUserID != "" && requesterUserID != acc.UserID {
		s.audit(requesterUserID, "msgkey_lookup", "account-service", "", "", 0, "lookup message key")
	}
	return chainKey.PublicKeyHex(), views, nil
}

func normalizeMsgPubKey(pubKey string) (string, error) {
	k := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(pubKey), "0x"))
	raw, err := hex.DecodeString(k)
	if err != nil || len(raw) != 33 || (raw[0] != 0x02 && raw[0] != 0x03) {
		return "", ErrInvalidMsgPubKey
	}
	return k, nil
}

func normalizeDeviceID(deviceID string) (string, error) {
	d := strings.TrimSpace(deviceID)
	if d == "" {
		d = "default"
	}
	if len(d) > maxDeviceIDLen {
		return "", ErrInvalidDeviceID
	}
	return d, nil
}

// certPayload 是证书签名的规范化明文。客户端按同样规则拼接后验签。
func certPayload(address, userID, pubKey, deviceID string, keyVersion int32, notBefore, notAfter int64) string {
	return strings.Join([]string{
		MsgKeyCertDomain,
		address,
		userID,
		pubKey,
		deviceID,
		strconv.FormatInt(int64(keyVersion), 10),
		strconv.FormatInt(notBefore, 10),
		strconv.FormatInt(notAfter, 10),
	}, "\n")
}
