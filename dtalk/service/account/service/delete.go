package service

import (
	"github.com/web3chat/txchat/dtalk/service/account/model"
)

// DeleteAccount 注销账号（PIPL / 应用商店要求的账号注销）：
// - 清除昵称头像、手机号哈希/密文、托管助记词、消息身份公钥；
// - 删除好友关系与好友申请；
// - 清理 shardkey 的手机号/社交绑定，手机号可重新注册；
// - 保留 user_id/chat_address 与审计日志（安全与合规留存），不再包含个人敏感信息。
func (s *Service) DeleteAccount(userID string) error {
	acc, err := s.dao.GetAccountByUserID(userID)
	if err != nil {
		return err
	}
	if acc == nil || acc.Status == model.AccountStatusDeleted {
		return ErrAccountNotFound
	}
	phone, _ := s.DecryptPhone(acc)
	placeholder := s.PhoneHash("deleted:" + userID)
	if err := s.dao.DeleteAccountData(userID, acc.ChatAddress, phone, placeholder); err != nil {
		return err
	}
	s.audit(userID, "delete", "account-service", "", "", 0, "user deleted account")
	return nil
}
