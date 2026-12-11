package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/33cn/chain33/common"
	"github.com/33cn/chain33/common/address"
	"github.com/33cn/chain33/common/crypto"
	_ "github.com/33cn/chain33/system/crypto/secp256k1"
	cty "github.com/33cn/chain33/system/dapp/coins/types"
	"github.com/33cn/chain33/types"
	"github.com/web3chat/txchat/dtalk/service/account/model"
)

type chainWriterConfig struct {
	rpc        string
	chainID    int64
	paraTitle  string
	funderKey  []byte
	fundAmount int64
}

const chainWriterBatchSize = 20

// StartChainWriter 启动 outbox 消费循环（异步写链）。
func (s *Service) StartChainWriter(ctx context.Context) {
	if s.chainCfg == nil {
		logrus.Warn("chain writer not configured, outbox events will stay pending")
		return
	}
	s.resetSendingOutbox()
	go s.chainWriterLoop(ctx)
}

func (s *Service) resetSendingOutbox() {
	// 进程重启时，把上次停在 sending 的事件重新放回 pending
	if err := s.dao.ResetSendingOutbox(); err != nil {
		logrus.WithError(err).Warn("reset sending outbox failed")
	}
}

func (s *Service) chainWriterLoop(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			list, err := s.dao.PendingOutbox(chainWriterBatchSize)
			if err != nil {
				logrus.WithError(err).Error("load pending outbox failed")
				continue
			}
			for _, item := range list {
				s.processOutbox(&item)
			}
		}
	}
}

func (s *Service) processOutbox(o *model.ChainOutbox) {
	if s.chainCfg == nil {
		return
	}
	_ = s.dao.UpdateOutboxStatus(o.ID, model.OutboxStatusSending, "", o.RetryCount, nil)
	var (
		txHash string
		err    error
		// 链交易记录按 user_id 归档；好友事件的 aggregate_id 是 "user:friend" 组合键，
		// 超过 dtalk_chain_tx_log.user_id 的长度，必须取 payload 里的 user_id。
		logUserID = o.AggregateID
	)
	switch o.EventType {
	case "fund":
		var p struct {
			Address string `json:"address"`
		}
		if e := json.Unmarshal([]byte(o.Payload), &p); e != nil || p.Address == "" {
			err = errors.New("bad fund payload")
			break
		}
		txHash, err = s.sendFundTx(p.Address)
	case "UpdateFriend":
		var p struct {
			UserID        string `json:"user_id"`
			FriendAddress string `json:"friend_address"`
			Type          int    `json:"type"`
		}
		if e := json.Unmarshal([]byte(o.Payload), &p); e != nil {
			err = errors.New("bad friend payload")
			break
		}
		logUserID = p.UserID
		txHash, err = s.sendChatUpdateFriend(p.UserID, p.FriendAddress, p.Type)
	case "UpdateUser":
		var p struct {
			UserID string                   `json:"user_id"`
			Fields []map[string]interface{} `json:"fields"`
		}
		if e := json.Unmarshal([]byte(o.Payload), &p); e != nil {
			err = errors.New("bad user payload")
			break
		}
		logUserID = p.UserID
		txHash, err = s.sendChatUpdateUser(p.UserID, p.Fields)
	default:
		err = fmt.Errorf("unknown outbox event: %s", o.EventType)
	}

	if err == nil {
		_ = s.dao.UpdateOutboxStatus(o.ID, model.OutboxStatusConfirmed, "", o.RetryCount, nil)
		if txHash != "" {
			if logErr := s.dao.InsertChainTxLog(&model.ChainTxLog{
				UserID:    logUserID,
				Action:    o.EventType,
				TxHash:    txHash,
				Status:    model.ChainTxStatusSuccess,
				RequestID: o.RequestID,
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			}); logErr != nil {
				logrus.WithError(logErr).WithField("tx", txHash).Warn("insert chain tx log failed")
			} else {
				// 广播成功只代表进入 mempool，异步等回执回填高度/执行结果
				go s.confirmChainTx(txHash)
			}
		}
		logrus.WithFields(logrus.Fields{"event": o.EventType, "tx": txHash}).Info("outbox chain write success")
		return
	}

	retry := o.RetryCount + 1
	next := time.Now().Add(time.Duration(retry) * 5 * time.Second)
	status := model.OutboxStatusPending
	if retry >= 5 {
		status = model.OutboxStatusDead
		next = time.Time{}
	}
	_ = s.dao.UpdateOutboxStatus(o.ID, status, truncate(err.Error(), 1000), retry, &next)
	logrus.WithError(err).WithFields(logrus.Fields{"event": o.EventType, "retry": retry}).
		Error("outbox chain write failed")
}

// confirmChainTx 轮询交易回执，确认执行结果并回填高度（用于对账）。
func (s *Service) confirmChainTx(txHash string) {
	for i := 0; i < 10; i++ {
		time.Sleep(3 * time.Second)
		res, err := s.chainCall("Chain33.QueryTransaction", []interface{}{
			map[string]interface{}{"hash": txHash},
		})
		if err != nil {
			// 交易还没打包时节点返回 tx not exist，继续等
			if strings.Contains(err.Error(), "tx not exist") {
				continue
			}
			return
		}
		var detail struct {
			Height  int64 `json:"height"`
			Receipt struct {
				TyName string `json:"tyName"`
				Error  string `json:"error"`
			} `json:"receipt"`
		}
		if err := json.Unmarshal(res, &detail); err != nil {
			return
		}
		switch detail.Receipt.TyName {
		case "ExecOk":
			if err := s.dao.UpdateChainTxLog(txHash, model.ChainTxStatusSuccess, detail.Height, ""); err != nil {
				logrus.WithError(err).WithField("tx", txHash).Warn("update chain tx log failed")
			}
			return
		case "":
			// 回执尚未生成，继续轮询
			continue
		default:
			if err := s.dao.UpdateChainTxLog(txHash, model.ChainTxStatusFailed, detail.Height, detail.Receipt.Error); err != nil {
				logrus.WithError(err).WithField("tx", txHash).Warn("update chain tx log failed")
			}
			return
		}
	}
}

// sendChatUpdateFriend 本地构造 chat.UpdateFriend 交易后签名广播。
// 不信任链节点返回的原始交易（避免节点被攻陷/中间人时变成任意交易签名器）。
func (s *Service) sendChatUpdateFriend(userID, friendAddress string, typ int) (string, error) {
	payload, err := encodeUpdateFriendPayload(friendAddress, typ)
	if err != nil {
		return "", err
	}
	return s.signChatTxAndSend(userID, payload)
}

// sendChatUpdateUser 本地构造 chat.UpdateUser 交易后签名广播。
func (s *Service) sendChatUpdateUser(userID string, fields []map[string]interface{}) (string, error) {
	payload, err := encodeUpdateUserPayload(fields)
	if err != nil {
		return "", err
	}
	return s.signChatTxAndSend(userID, payload)
}

// signChatTxAndSend 用托管密钥签名本地构造的 chat 交易并广播。
func (s *Service) signChatTxAndSend(userID string, payload []byte) (string, error) {
	execer := s.chainCfg.paraTitle + "chat"
	tx := &types.Transaction{
		Execer:  []byte(execer),
		Payload: payload,
		Fee:     100000,
		Expire:  time.Now().Add(time.Hour).Unix(),
		Nonce:   time.Now().UnixNano(),
		ChainID: int32(s.chainCfg.chainID),
		To:      address.ExecAddress(execer),
	}
	key, err := s.DeriveKey(userID)
	if err != nil {
		return "", fmt.Errorf("derive user key: %w", err)
	}
	cr, err := crypto.New("secp256k1")
	if err != nil {
		return "", err
	}
	priv, err := cr.PrivKeyFromBytes(key.PrivateKey)
	if err != nil {
		return "", err
	}
	tx.Sign(types.SECP256K1, priv)
	signed := common.ToHex(types.Encode(tx))
	return s.sendSignedTx(signed)
}

// encodeUpdateFriendPayload 按 chat 合约的 protobuf 结构编码 UpdateFriend(ty=100)：
// Chat{update: Update{friends: [Friends{friendAddress, type}]}, ty:100}。
func encodeUpdateFriendPayload(friendAddress string, typ int) ([]byte, error) {
	if friendAddress == "" {
		return nil, errors.New("empty friend address")
	}
	if typ != 1 && typ != 2 {
		typ = 1
	}
	friends := append(pbString(1, friendAddress), pbUint(2, uint64(typ))...)
	update := pbBytes(1, friends)
	return append(pbBytes(1, update), pbUint(10, 100)...), nil
}

// encodeUpdateUserPayload 按 chat 合约的 protobuf 结构编码 UpdateUser(ty=102)：
// Chat{updateUser: UpdateUser{fields: [Field{name,value,type,level}]}, ty:102}。
func encodeUpdateUserPayload(fields []map[string]interface{}) ([]byte, error) {
	var entries []byte
	for _, f := range fields {
		name, _ := f["name"].(string)
		value, _ := f["value"].(string)
		if name == "" {
			continue
		}
		level, _ := f["level"].(string)
		if level == "" {
			level = "public"
		}
		typ := 1
		switch v := f["type"].(type) {
		case float64:
			typ = int(v)
		case int:
			typ = v
		case int64:
			typ = int(v)
		}
		if typ <= 0 {
			typ = 1
		}
		entry := pbString(1, name)
		entry = append(entry, pbString(2, value)...)
		entry = append(entry, pbUint(3, uint64(typ))...)
		entry = append(entry, pbString(4, level)...)
		entries = append(entries, pbBytes(1, entry)...)
	}
	if len(entries) == 0 {
		return nil, errors.New("empty user fields")
	}
	return append(pbBytes(3, entries), pbUint(10, 102)...), nil
}

// ---- 最小 protobuf 编码（仅用于 chat 合约固定结构） ----

func pbVarint(v uint64) []byte {
	var buf [10]byte
	n := binary.PutUvarint(buf[:], v)
	return buf[:n]
}

func pbTag(field, wire int) []byte {
	return pbVarint(uint64(field)<<3 | uint64(wire))
}

func pbUint(field int, v uint64) []byte {
	return append(pbTag(field, 0), pbVarint(v)...)
}

func pbBytes(field int, b []byte) []byte {
	out := pbTag(field, 2)
	out = append(out, pbVarint(uint64(len(b)))...)
	return append(out, b...)
}

func pbString(field int, s string) []byte {
	return pbBytes(field, []byte(s))
}

// sendFundTx 从 funder 地址转一点平行链 BTY 给新账号作为手续费。
func (s *Service) sendFundTx(to string) (string, error) {
	execer := s.chainCfg.paraTitle + "coins"
	transfer := &cty.CoinsAction{
		Value: &cty.CoinsAction_Transfer{
			Transfer: &types.AssetsTransfer{
				Amount: s.chainCfg.fundAmount,
				Note:   []byte("register fund"),
				To:     to,
			},
		},
		Ty: cty.CoinsActionTransfer,
	}
	tx := &types.Transaction{
		Execer:  []byte(execer),
		Payload: types.Encode(transfer),
		Fee:     100000,
		Expire:  time.Now().Add(time.Hour).Unix(),
		Nonce:   time.Now().UnixNano(),
		ChainID: int32(s.chainCfg.chainID),
		To:      address.ExecAddress(execer),
	}
	cr, err := crypto.New("secp256k1")
	if err != nil {
		return "", err
	}
	priv, err := cr.PrivKeyFromBytes(s.chainCfg.funderKey)
	if err != nil {
		return "", err
	}
	tx.Sign(types.SECP256K1, priv)
	return s.sendSignedTx(common.ToHex(types.Encode(tx)))
}

func (s *Service) sendSignedTx(signedHex string) (string, error) {
	res, err := s.chainCall("Chain33.SendTransaction", []interface{}{
		map[string]interface{}{"data": signedHex},
	})
	if err != nil {
		return "", err
	}
	var hash string
	if err := json.Unmarshal(res, &hash); err != nil {
		return "", fmt.Errorf("parse send result: %w", err)
	}
	return hash, nil
}

// chainCall 调用平行链节点的 JSON-RPC，返回 result 原始 JSON。
func (s *Service) chainCall(method string, params interface{}) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Post(s.chainCfg.rpc, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var r struct {
		Result json.RawMessage `json:"result"`
		Error  interface{}     `json:"error"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("decode rpc response: %w", err)
	}
	if r.Error != nil {
		return nil, fmt.Errorf("chain rpc %s: %v", method, r.Error)
	}
	return r.Result, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// parseFunderKey 解析 64 位 hex 私钥。
func parseFunderKey(key string) ([]byte, error) {
	k := strings.TrimPrefix(strings.TrimSpace(key), "0x")
	raw, err := hex.DecodeString(k)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("invalid funder key")
	}
	return raw, nil
}
