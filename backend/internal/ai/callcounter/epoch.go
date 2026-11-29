package callcounter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// ProductionEpochPath 是生产环境 epoch 文件的固定绝对路径。
// 该路径不得由环境变量或配置文件覆盖（S-1 / F001-2-C）。
const ProductionEpochPath = "/app/budget/epoch.json"

// 生产冻结额度（L2 / L3 / L4）。数值已由用户批准，不得由环境变量覆盖。
const (
	DefaultUserDailyLimit   = 10
	DefaultSystemDailyLimit = 200
	DefaultLifetimeLimit    = 200
)

// Epoch schema 与状态。
const (
	EpochSchemaVersion = 1

	EpochStateUninitialized    = "UNINITIALIZED"
	EpochStateInitAuthorized   = "INIT_AUTHORIZED"
	EpochStateInitializing     = "INITIALIZING"
	EpochStateLocalCommitted   = "LOCAL_COMMITTED"
	EpochStateExportPending    = "EXPORT_PENDING"
	EpochStateExportVerified   = "EXPORT_VERIFIED"
	EpochStateActive           = "ACTIVE"
	EpochStateRecoveryRequired = "RECOVERY_REQUIRED"
)

const epochFileMaxBytes = 64 << 10

var (
	// ErrEpochMissing 表示严格模式要求 epoch 存在但文件缺失。
	ErrEpochMissing = errors.New("callcounter: epoch 文件缺失")
	// ErrEpochInvalid 表示 epoch 内容不可信（格式/字段/checksum/时间）。
	ErrEpochInvalid = errors.New("callcounter: epoch 不可信")
	// ErrEpochState 表示 epoch 状态不允许提供 AI 服务（非 ACTIVE）。
	ErrEpochState = errors.New("callcounter: epoch 状态不允许提供 AI 服务")
	// ErrEpochEnvOverride 表示环境中出现试图覆盖 epoch 内容的变量。
	ErrEpochEnvOverride = errors.New("callcounter: 检测到 epoch 环境变量覆盖")
	// ErrAnchorMissing 表示严格模式要求 anchor 存在但文件缺失。
	ErrAnchorMissing = errors.New("callcounter: anchor 文件缺失")
	// ErrAnchorInvalid 表示 anchor 内容不可信或与账本/epoch 不一致。
	ErrAnchorInvalid = errors.New("callcounter: anchor 不可信")
)

var epochStates = map[string]bool{
	EpochStateUninitialized:    true,
	EpochStateInitAuthorized:   true,
	EpochStateInitializing:     true,
	EpochStateLocalCommitted:   true,
	EpochStateExportPending:    true,
	EpochStateExportVerified:   true,
	EpochStateActive:           true,
	EpochStateRecoveryRequired: true,
}

var initStates = map[string]bool{
	EpochStateInitAuthorized: true,
	EpochStateInitializing:   true,
	EpochStateLocalCommitted: true,
	EpochStateExportPending:  true,
	EpochStateExportVerified: true,
}

var exportStates = map[string]bool{
	EpochStateExportPending:    true,
	EpochStateExportVerified:   true,
	EpochStateActive:           true,
	EpochStateRecoveryRequired: true,
}

var uuidV4Pattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// EpochInit 是初始化元数据；ACTIVE 后保留作审计，operationId 不得复用。
type EpochInit struct {
	OperationID  string  `json:"operationId"`
	AuthorizedAt string  `json:"authorizedAt"`
	ConsumedAt   *string `json:"consumedAt"`
	Operator     string  `json:"operator"`
	InitialFloor uint64  `json:"initialFloor"`
}

// EpochExport 是离机导出状态；G-OPS 暂缓，但字段结构已冻结。
type EpochExport struct {
	LastExportedAt      string  `json:"lastExportedAt"`
	LastVerifiedAt      *string `json:"lastVerifiedAt"`
	LastPackageID       string  `json:"lastPackageId"`
	LastManifestSHA256  string  `json:"lastManifestSha256"`
	ConsecutiveFailures uint    `json:"consecutiveFailures"`
}

// Epoch 是 /app/budget/epoch.json 的结构（R8 21.2，S-1..S-7 冻结）。
type Epoch struct {
	SchemaVersion int    `json:"schemaVersion"`
	EpochID       string `json:"epochId"`
	WriterVersion int    `json:"writerVersion"`
	// V2EffectiveAt 仅在 writerVersion==2 时存在，RFC3339 UTC 整秒。
	V2EffectiveAt string       `json:"v2EffectiveAt,omitempty"`
	Revision      uint64       `json:"revision"`
	Floor         uint64       `json:"floor"`
	State         string       `json:"state"`
	Init          *EpochInit   `json:"init,omitempty"`
	Export        *EpochExport `json:"export,omitempty"`
	CreatedAt     string       `json:"createdAt"`
	Reason        string       `json:"reason,omitempty"`
	Checksum      string       `json:"checksum"`
}

// ChecksumOf 复算 epoch 的 checksum（覆盖除 checksum 外全部字段的规范 JSON）。
func (e *Epoch) ChecksumOf() (string, error) {
	cp := *e
	cp.Checksum = ""
	return checksumOf(cp)
}

// CheckEpochEnvOverride 检查环境中是否存在试图覆盖 epoch 内容的变量（E-06）。
// 路径同样不允许通过环境变量指定，因此 AIH_AI_EPOCH_* 一律拒绝。
func CheckEpochEnvOverride() error {
	for _, kv := range os.Environ() {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if strings.HasPrefix(strings.ToUpper(name), "AIH_AI_EPOCH_") {
			return fmt.Errorf("%w: 生产环境禁止使用 %s 覆盖 epoch", ErrEpochEnvOverride, name)
		}
	}
	return nil
}

// LoadEpoch 只读加载并严格校验 epoch 文件。
// 本函数不会创建、修改、修复或删除任何文件；任何异常均 fail-closed。
func LoadEpoch(path string, now time.Time) (*Epoch, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("%w: epoch 路径为空", ErrEpochInvalid)
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrEpochMissing, path)
		}
		return nil, fmt.Errorf("%w: 读取 %s 失败: %v", ErrEpochInvalid, path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: %s 是目录", ErrEpochInvalid, path)
	}
	if info.Size() <= 0 {
		return nil, fmt.Errorf("%w: %s 为空文件", ErrEpochInvalid, path)
	}
	if info.Size() > epochFileMaxBytes {
		return nil, fmt.Errorf("%w: %s 超过 %d 字节", ErrEpochInvalid, path, epochFileMaxBytes)
	}
	if err := checkEpochPerm(info); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%w: 读取 %s 失败: %v", ErrEpochInvalid, path, err)
	}
	var e Epoch
	if err := decodeStrictJSON(data, &e); err != nil {
		return nil, fmt.Errorf("%w: JSON 解析失败: %v", ErrEpochInvalid, err)
	}
	if err := e.Validate(now); err != nil {
		return nil, err
	}
	return &e, nil
}

// Validate 校验 epoch 的全部冻结字段与 checksum（R8 21.2）。
func (e *Epoch) Validate(now time.Time) error {
	if e.SchemaVersion != EpochSchemaVersion {
		return fmt.Errorf("%w: schemaVersion=%d，未知版本一律拒绝", ErrEpochInvalid, e.SchemaVersion)
	}
	if !uuidV4Pattern.MatchString(e.EpochID) {
		return fmt.Errorf("%w: epochId 不是 UUID v4", ErrEpochInvalid)
	}
	if e.WriterVersion != 1 && e.WriterVersion != 2 {
		return fmt.Errorf("%w: writerVersion=%d，只能为 1 或 2", ErrEpochInvalid, e.WriterVersion)
	}
	switch e.WriterVersion {
	case 1:
		if e.V2EffectiveAt != "" {
			return fmt.Errorf("%w: writerVersion=1 时必须缺省 v2EffectiveAt", ErrEpochInvalid)
		}
	case 2:
		t, err := parseEpochTime(e.V2EffectiveAt)
		if err != nil {
			return fmt.Errorf("%w: v2EffectiveAt 非法: %v", ErrEpochInvalid, err)
		}
		if t.After(now) {
			return fmt.Errorf("%w: v2EffectiveAt 不能晚于当前时间", ErrEpochInvalid)
		}
	}
	if e.Revision < 1 {
		return fmt.Errorf("%w: revision 必须 ≥ 1", ErrEpochInvalid)
	}
	if !epochStates[e.State] {
		return fmt.Errorf("%w: state=%q 不是冻结的八态之一", ErrEpochInvalid, e.State)
	}
	if initStates[e.State] && e.Init == nil {
		return fmt.Errorf("%w: state=%s 时 init 必填", ErrEpochInvalid, e.State)
	}
	// ACTIVE 的 init 是核心摘要（operationId）与审计的必需组成；
	// 这里只收紧校验，不放宽任何既有规则（H2，P2-10-H1-R1 §5.3）。
	if e.State == EpochStateActive && e.Init == nil {
		return fmt.Errorf("%w: ACTIVE 必须包含 init（operationId 参与核心摘要）", ErrEpochInvalid)
	}
	if e.Init != nil {
		if err := validateEpochInit(e.Init, now); err != nil {
			return err
		}
	}
	if exportStates[e.State] && e.Export == nil {
		return fmt.Errorf("%w: state=%s 时 export 必填", ErrEpochInvalid, e.State)
	}
	if e.Export != nil {
		if err := validateEpochExport(e.Export); err != nil {
			return err
		}
	}
	created, err := parseEpochTime(e.CreatedAt)
	if err != nil {
		return fmt.Errorf("%w: createdAt 非法: %v", ErrEpochInvalid, err)
	}
	if created.After(now) {
		return fmt.Errorf("%w: createdAt 不能晚于当前时间", ErrEpochInvalid)
	}
	if !isUpperHex64(e.Checksum) {
		return fmt.Errorf("%w: checksum 不是 64 位大写十六进制", ErrEpochInvalid)
	}
	want, err := e.ChecksumOf()
	if err != nil {
		return fmt.Errorf("%w: checksum 复算失败: %v", ErrEpochInvalid, err)
	}
	if want != e.Checksum {
		return fmt.Errorf("%w: checksum 不匹配", ErrEpochInvalid)
	}
	return nil
}

// epochCore 是 CoreDigest 的投影：只包含创建后不应再变化的身份字段。
// 不包含 state/revision/floor/export/reason/checksum，因为它们会随导出或恢复合法变化。
type epochCore struct {
	SchemaVersion int    `json:"schemaVersion"`
	EpochID       string `json:"epochId"`
	WriterVersion int    `json:"writerVersion"`
	V2EffectiveAt string `json:"v2EffectiveAt"`
	CreatedAt     string `json:"createdAt"`
	OperationID   string `json:"operationId"`
}

// CoreDigest 返回 Epoch 不可变核心字段的规范 JSON SHA-256（64 位大写十六进制）。
// 只校验核心字段自身的合法性：不替代 Validate，也不参与 OpenBudget 的启动授权。
func (e *Epoch) CoreDigest() (string, error) {
	if e == nil {
		return "", fmt.Errorf("%w: epoch 为空，无法计算核心摘要", ErrEpochInvalid)
	}
	if e.SchemaVersion != EpochSchemaVersion {
		return "", fmt.Errorf("%w: schemaVersion=%d，无法计算核心摘要", ErrEpochInvalid, e.SchemaVersion)
	}
	if !uuidV4Pattern.MatchString(e.EpochID) {
		return "", fmt.Errorf("%w: epochId 不是 UUID v4，无法计算核心摘要", ErrEpochInvalid)
	}
	switch e.WriterVersion {
	case 1:
		if e.V2EffectiveAt != "" {
			return "", fmt.Errorf("%w: writerVersion=1 时必须缺省 v2EffectiveAt", ErrEpochInvalid)
		}
	case 2:
		if _, err := parseEpochTime(e.V2EffectiveAt); err != nil {
			return "", fmt.Errorf("%w: v2EffectiveAt 非法: %v", ErrEpochInvalid, err)
		}
	default:
		return "", fmt.Errorf("%w: writerVersion=%d，无法计算核心摘要", ErrEpochInvalid, e.WriterVersion)
	}
	if _, err := parseEpochTime(e.CreatedAt); err != nil {
		return "", fmt.Errorf("%w: createdAt 非法: %v", ErrEpochInvalid, err)
	}
	if e.Init == nil {
		return "", fmt.Errorf("%w: ACTIVE 核心摘要要求 init 存在", ErrEpochInvalid)
	}
	if !uuidV4Pattern.MatchString(e.Init.OperationID) {
		return "", fmt.Errorf("%w: init.operationId 不是 UUID v4", ErrEpochInvalid)
	}
	return checksumOf(epochCore{
		SchemaVersion: e.SchemaVersion,
		EpochID:       e.EpochID,
		WriterVersion: e.WriterVersion,
		V2EffectiveAt: e.V2EffectiveAt,
		CreatedAt:     e.CreatedAt,
		OperationID:   e.Init.OperationID,
	})
}

// RequireServiceable 要求 epoch 处于 ACTIVE，否则拒绝提供 AI 服务。
func (e *Epoch) RequireServiceable() error {
	if e.State != EpochStateActive {
		return fmt.Errorf("%w: 当前 %s（仅 ACTIVE 允许提供 AI 服务，状态推进只能由宿主机脚本完成）", ErrEpochState, e.State)
	}
	return nil
}

func validateEpochInit(in *EpochInit, now time.Time) error {
	if !uuidV4Pattern.MatchString(in.OperationID) {
		return fmt.Errorf("%w: init.operationId 不是 UUID v4", ErrEpochInvalid)
	}
	authorized, err := parseEpochTime(in.AuthorizedAt)
	if err != nil {
		return fmt.Errorf("%w: init.authorizedAt 非法: %v", ErrEpochInvalid, err)
	}
	if authorized.After(now) {
		return fmt.Errorf("%w: init.authorizedAt 不能晚于当前时间", ErrEpochInvalid)
	}
	if in.ConsumedAt != nil {
		consumed, err := parseEpochTime(*in.ConsumedAt)
		if err != nil {
			return fmt.Errorf("%w: init.consumedAt 非法: %v", ErrEpochInvalid, err)
		}
		if consumed.Before(authorized) {
			return fmt.Errorf("%w: init.consumedAt 早于 authorizedAt", ErrEpochInvalid)
		}
	}
	if strings.TrimSpace(in.Operator) == "" || len(in.Operator) > 64 {
		return fmt.Errorf("%w: init.operator 必须非空且不超过 64 字符", ErrEpochInvalid)
	}
	if in.InitialFloor != 0 {
		return fmt.Errorf("%w: init.initialFloor 必须为 0", ErrEpochInvalid)
	}
	return nil
}

func validateEpochExport(ex *EpochExport) error {
	if _, err := parseEpochTime(ex.LastExportedAt); err != nil {
		return fmt.Errorf("%w: export.lastExportedAt 非法: %v", ErrEpochInvalid, err)
	}
	if ex.LastVerifiedAt != nil {
		if _, err := parseEpochTime(*ex.LastVerifiedAt); err != nil {
			return fmt.Errorf("%w: export.lastVerifiedAt 非法: %v", ErrEpochInvalid, err)
		}
	}
	if strings.TrimSpace(ex.LastPackageID) == "" {
		return fmt.Errorf("%w: export.lastPackageId 不能为空", ErrEpochInvalid)
	}
	if !isUpperHex64(ex.LastManifestSHA256) {
		return fmt.Errorf("%w: export.lastManifestSha256 必须是 64 位大写十六进制", ErrEpochInvalid)
	}
	return nil
}

// parseEpochTime 解析 epoch 中的时间：必须是 RFC3339 UTC（Z）且为整秒。
func parseEpochTime(s string) (time.Time, error) {
	if strings.TrimSpace(s) == "" {
		return time.Time{}, fmt.Errorf("时间不能为空")
	}
	if !strings.HasSuffix(s, "Z") {
		return time.Time{}, fmt.Errorf("必须是 UTC（以 Z 结尾）")
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, err
	}
	if t.Nanosecond() != 0 {
		return time.Time{}, fmt.Errorf("必须是整秒")
	}
	return t.UTC(), nil
}

// checkEpochPerm 校验 epoch 只读权限（E-07）。
// Windows 无 POSIX 权限位，跳过并标记为未验证（报告记录）。
func checkEpochPerm(info fs.FileInfo) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if perm := info.Mode().Perm(); perm != 0o555 {
		return fmt.Errorf("%w: epoch 权限必须是 0555，实际 %04o", ErrEpochInvalid, perm)
	}
	return nil
}

// BudgetLocation 返回冻结的 +08:00 时区（Asia/Shanghai，无 DST）。
func BudgetLocation() *time.Location { return budgetZone }
