// Package service 实现中心化账号：手机号注册时由后台生成并托管链账号助记词。
//
// 注意：短信验证码校验由调用方（shardkey / 网关）完成；本服务只处理
// “验证码已验证”之后的账号创建/查询与密钥托管。
package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	dtalkauth "github.com/web3chat/txchat/dtalk/pkg/auth"
	"github.com/web3chat/txchat/dtalk/service/account/custody"
	"github.com/web3chat/txchat/dtalk/service/account/dao"
	"github.com/web3chat/txchat/dtalk/service/account/model"
	"github.com/web3chat/txchat/dtalk/service/account/wallet"
)

// AuthAppID 与 App 端 Socket.AuthMsg.appId 一致（"dtalk"）。
const AuthAppID = "dtalk"

var (
	ErrEmptyPhone      = errors.New("account: empty phone")
	ErrNotConfigured   = errors.New("account: missing required config")
	ErrAccountNotFound = errors.New("account: not found")
	ErrKeyRevoked      = errors.New("account: chain key revoked")
)

type Config struct {
	MySQLDSN     string
	PhonePepper  string // HMAC-SHA256 的手机号 pepper，必须由环境变量注入
	KEK          string // 32 字节 hex/base64；生产环境改用 KMS
	MnemonicBits int    // 默认 128（12 个单词）

	// 链写入（阶段 2）：都为空则关闭 outbox 写链
	ChainRPC   string
	ChainID    int64
	ParaTitle  string // e.g. user.p.szhtest.
	FunderKey  string // 64 位 hex，用于给新账号充值平行链手续费
	FundAmount int64  // 最小单位，默认 0.02 BTY（链上 MinBalanceTransfer 为 0.01 BTY）
}

type Service struct {
	dao          *dao.Dao
	envelope     *custody.Envelope
	pepper       []byte
	mnemonicBits int
	chainCfg     *chainWriterConfig
}

// New 使用本地 KEK 创建服务（开发/测试）。生产环境请用 NewWithProvider + KMS。
func New(cfg Config) (*Service, error) {
	provider, err := custody.NewLocalKEK(cfg.KEK)
	if err != nil {
		return nil, err
	}
	return NewWithProvider(cfg, provider)
}

// NewWithProvider 允许注入 KMS/HSM 的 KeyProvider。
func NewWithProvider(cfg Config, provider custody.KeyProvider) (*Service, error) {
	if cfg.MySQLDSN == "" || cfg.PhonePepper == "" {
		return nil, ErrNotConfigured
	}
	if cfg.MnemonicBits == 0 {
		cfg.MnemonicBits = 128
	}
	envelope, err := custody.NewEnvelope(provider)
	if err != nil {
		return nil, err
	}
	d, err := dao.Open(cfg.MySQLDSN)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	var chainCfg *chainWriterConfig
	if cfg.ChainRPC != "" || cfg.FunderKey != "" {
		if cfg.ChainRPC == "" || cfg.FunderKey == "" {
			_ = d.Close()
			return nil, errors.New("account: incomplete chain writer config")
		}
		funderKey, err := parseFunderKey(cfg.FunderKey)
		if err != nil {
			_ = d.Close()
			return nil, err
		}
		if cfg.ChainID == 0 {
			cfg.ChainID = 2999
		}
		if cfg.ParaTitle == "" {
			cfg.ParaTitle = "user.p.szhtest."
		}
		if cfg.FundAmount == 0 {
			cfg.FundAmount = 2000000
		}
		chainCfg = &chainWriterConfig{
			rpc:        cfg.ChainRPC,
			chainID:    cfg.ChainID,
			paraTitle:  cfg.ParaTitle,
			funderKey:  funderKey,
			fundAmount: cfg.FundAmount,
		}
	}
	return &Service{
		dao:          d,
		envelope:     envelope,
		pepper:       []byte(cfg.PhonePepper),
		mnemonicBits: cfg.MnemonicBits,
		chainCfg:     chainCfg,
	}, nil
}

func (s *Service) Close() error { return s.dao.Close() }

// PhoneHash 返回手机号的 HMAC-SHA256（hex），用于查询，不存明文。
func (s *Service) PhoneHash(phone string) string {
	mac := hmac.New(sha256.New, s.pepper)
	mac.Write([]byte(strings.TrimSpace(phone)))
	return hex.EncodeToString(mac.Sum(nil))
}

// RegisterOrGet 按手机号查找账号；不存在则生成并托管链账号助记词。
// 返回 isNew=true 表示本次创建。
func (s *Service) RegisterOrGet(phone, area string) (acc *model.UserAccount, isNew bool, err error) {
	phone = strings.TrimSpace(phone)
	if phone == "" {
		return nil, false, ErrEmptyPhone
	}
	hash := s.PhoneHash(phone)
	existing, err := s.dao.GetAccountByPhoneHash(hash)
	if err != nil {
		return nil, false, fmt.Errorf("query account: %w", err)
	}
	if existing != nil {
		return existing, false, nil
	}

	for range 3 {
		userID, err := newUserID()
		if err != nil {
			return nil, false, err
		}
		mnemonic, err := wallet.GenerateMnemonic(s.mnemonicBits)
		if err != nil {
			return nil, false, fmt.Errorf("generate mnemonic: %w", err)
		}
		key, err := wallet.DeriveBTYKey(mnemonic)
		if err != nil {
			return nil, false, fmt.Errorf("derive key: %w", err)
		}
		sealed, err := s.envelope.EncryptMnemonic(userID, 1, mnemonic)
		if err != nil {
			return nil, false, fmt.Errorf("encrypt mnemonic: %w", err)
		}
		phoneCipher, err := s.envelope.EncryptPhone(userID, phone)
		if err != nil {
			return nil, false, fmt.Errorf("encrypt phone: %w", err)
		}

		now := time.Now()
		acc = &model.UserAccount{
			UserID:      userID,
			ChatAddress: key.Address,
			PhoneHash:   hash,
			PhoneCipher: phoneCipher,
			Area:        area,
			Status:      model.AccountStatusNormal,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		chainKey := &model.UserChainKey{
			UserID:         userID,
			ChatAddress:    key.Address,
			MnemonicCipher: sealed.CipherB64,
			DEKWrapped:     sealed.DEKWrappedB64,
			KeyVersion:     1,
			DerivationPath: wallet.DerivationPath,
			Status:         model.ChainKeyStatusActive,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		if err := s.dao.CreateAccountWithChainKey(acc, chainKey); err != nil {
			if isDuplicate(err) {
				// 并发注册：如果手机号已被另一请求写入，直接返回已有账号。
				if got, qerr := s.dao.GetAccountByPhoneHash(hash); qerr == nil && got != nil {
					return got, false, nil
				}
				continue // user_id 冲突，重试
			}
			return nil, false, fmt.Errorf("create account: %w", err)
		}
		s.audit(userID, "create", "account-service", "", "", 0, "register phone account")
		// 新账号首次写链前由链写入服务充值一点平行链 BTY 作为手续费（outbox 顺序保证先充值）
		_ = s.enqueueOutbox("account", userID, "fund",
			map[string]string{"address": acc.ChatAddress}, "fund:"+userID)
		return acc, true, nil
	}
	return nil, false, errors.New("account: user id collision, please retry")
}

// GetAccountByPhone 按手机号取账号（用于登录）。
func (s *Service) GetAccountByPhone(phone string) (*model.UserAccount, error) {
	acc, err := s.dao.GetAccountByPhoneHash(s.PhoneHash(phone))
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

// GetAccountByChatAddress 按链地址取账号（App 用链地址作为账号 ID）。
// 已注销账号视作不存在，避免旧 token 在有效期内继续访问已注销账号。
func (s *Service) GetAccountByChatAddress(addr string) (*model.UserAccount, error) {
	acc, err := s.dao.GetAccountByChatAddress(addr)
	if err != nil {
		return nil, err
	}
	if acc == nil || acc.Status != model.AccountStatusNormal {
		return nil, ErrAccountNotFound
	}
	return acc, nil
}

// SignAuthToken 用托管密钥生成服务端认可的 FZM-SIGNATURE（AppId=dtalk）。
// 供 App 在无本地私钥时用于 HTTP / IM 长连接认证；有效期 120 秒，需定时刷新。
func (s *Service) SignAuthToken(userID string) (string, error) {
	key, err := s.DeriveKey(userID)
	if err != nil {
		return "", err
	}
	token := dtalkauth.NewDefaultApiAuthenticator().Request(AuthAppID, key.PublicKey, key.PrivateKey)
	s.audit(userID, "sign", "account-service", "", "", 0, "sign auth token")
	return token, nil
}

// SignAuthTokenByAddress 按链地址签发认证 token（用于 token 刷新接口）。
func (s *Service) SignAuthTokenByAddress(addr string) (string, error) {
	acc, err := s.GetAccountByChatAddress(addr)
	if err != nil {
		return "", err
	}
	return s.SignAuthToken(acc.UserID)
}

// GetMnemonic 解密助记词，仅供内网签名服务使用。
func (s *Service) GetMnemonic(userID string) (string, error) {
	chainKey, err := s.dao.GetChainKey(userID)
	if err != nil {
		return "", err
	}
	if chainKey == nil {
		return "", ErrAccountNotFound
	}
	if chainKey.Status != model.ChainKeyStatusActive {
		return "", ErrKeyRevoked
	}
	mnemonic, err := s.envelope.DecryptMnemonic(userID, chainKey.KeyVersion, chainKey.MnemonicCipher, chainKey.DEKWrapped)
	if err != nil {
		s.audit(userID, "unwrap", "account-service", "", "", 1, "decrypt mnemonic failed")
		return "", err
	}
	s.audit(userID, "unwrap", "account-service", "", "", 0, "decrypt mnemonic")
	return mnemonic, nil
}

// DeriveKey 解密并派生链账号密钥（供签名服务使用，调用方必须做权限校验）。
func (s *Service) DeriveKey(userID string) (*wallet.Key, error) {
	mnemonic, err := s.GetMnemonic(userID)
	if err != nil {
		return nil, err
	}
	return wallet.DeriveBTYKey(mnemonic)
}

// DecryptPhone 解密手机号（展示/找回），调用方需做权限与审计。
func (s *Service) DecryptPhone(acc *model.UserAccount) (string, error) {
	if acc == nil {
		return "", ErrAccountNotFound
	}
	return s.envelope.DecryptPhone(acc.UserID, acc.PhoneCipher)
}

func (s *Service) audit(userID, action, actor, requestID, ip string, result int8, detail string) {
	_ = s.dao.AddAudit(&model.CustodyAudit{
		UserID:    userID,
		Action:    action,
		Actor:     actor,
		RequestID: requestID,
		IP:        ip,
		Result:    result,
		Detail:    detail,
		CreatedAt: time.Now(),
	})
}

func newUserID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "u_" + hex.EncodeToString(buf), nil
}

func isDuplicate(err error) bool {
	var mysqlErr *mysqlDriver.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == 1062
	}
	return strings.Contains(strings.ToLower(err.Error()), "duplicate")
}
