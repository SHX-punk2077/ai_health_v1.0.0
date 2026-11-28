package callcounter

import (
	"fmt"
	"strings"
	"time"
)

// VerifyResult 是离线验证器的结构化结果。整个验证过程只读：
// 不创建目录、不写水位、不写 anchor、不修改 epoch 或账本。
type VerifyResult struct {
	EpochState     string
	WriterVersion  int
	V2EffectiveAt  string
	EpochID        string
	Revision       uint64
	Floor          uint64
	Records        int
	Used           int
	MaxSeq         uint64
	AnchorVerified bool
	Initialized    bool
}

// withReadOnlySnapshot 仅用于离线验证器。
func withReadOnlySnapshot() Option {
	return func(c *Counter) { c.readOnly = true }
}

// VerifyBudget 在不写任何文件的前提下校验 epoch、账本、水位与 anchor。
// 与 OpenBudget 的区别：不要求 state==ACTIVE（由调用方分级），也不修复水位。
func VerifyBudget(cfg BudgetConfig) (*VerifyResult, error) {
	if err := CheckEpochEnvOverride(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.EpochPath) == "" {
		return nil, fmt.Errorf("%w: 必须提供 epoch 路径", ErrInvalid)
	}
	e, err := LoadEpoch(cfg.EpochPath, time.Now())
	if err != nil {
		return nil, err
	}
	if cfg.WriterVersion != e.WriterVersion {
		return nil, fmt.Errorf("%w: config writerVersion=%d 与 epoch.writerVersion=%d 不一致（S-4）",
			ErrInvalid, cfg.WriterVersion, e.WriterVersion)
	}
	c, err := openBudgetLedger(cfg, withReadOnlySnapshot())
	if err != nil {
		return nil, err
	}
	c.epoch = e
	c.anchorPath = AnchorPath(c.path)
	s, err := c.snapshot()
	if err != nil {
		return nil, err
	}
	if err := validateV2EffectiveAt(e, s); err != nil {
		return nil, err
	}
	a, err := LoadAnchor(c.anchorPath)
	if err != nil {
		return nil, err
	}
	if err := a.VerifyAgainst(e, s); err != nil {
		return nil, err
	}
	return &VerifyResult{
		EpochState:     e.State,
		WriterVersion:  e.WriterVersion,
		V2EffectiveAt:  e.V2EffectiveAt,
		EpochID:        e.EpochID,
		Revision:       e.Revision,
		Floor:          e.Floor,
		Records:        len(s.records),
		Used:           s.used,
		MaxSeq:         s.maxSeq,
		AnchorVerified: true,
		Initialized:    e.Init != nil && e.Init.ConsumedAt != nil,
	}, nil
}
