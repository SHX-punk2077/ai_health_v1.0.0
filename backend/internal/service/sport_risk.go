package service

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
)

// SportRiskLevel 运动风险分级。
//
// unknown 表示当前数据或规则不足以给出分级，绝不等于 low（未发现风险）。
// medium / high 的判定规则必须在专业资料核对后再启用；本批只建立框架，
// 不写入任何医学数值阈值。
type SportRiskLevel string

const (
	SportRiskUnknown SportRiskLevel = "unknown"
	SportRiskLow     SportRiskLevel = "low"
	SportRiskMedium  SportRiskLevel = "medium"
	SportRiskHigh    SportRiskLevel = "high"
)

// 数据质量状态。
const (
	SportQualityOK           = "ok"
	SportQualityPartial      = "partial"
	SportQualityInsufficient = "insufficient"
)

// SportRiskRuleVersion 规则版本。规则调整时必须同步升级，建议历史会保存该版本。
const SportRiskRuleVersion = "sport-risk-v1"

// 数据质量与提醒的稳定编码，便于前端展示和后续统计，不依赖中文文案。
const (
	sportIssueConfigMissing      = "config_missing"
	sportIssueProfileMissing     = "profile_missing"
	sportIssueRecordMissing      = "record_missing"
	sportIssueMetricExpired      = "metric_expired"
	sportIssueMetricOutOfRange   = "metric_out_of_range"
	sportIssueNoUsableMetric     = "no_usable_metric"
	sportIssueBodyIncomplete     = "body_metric_incomplete"
	sportIssueRecentMetricMiss   = "recent_metric_missing"
	sportIssueSymptomUnknown     = "symptom_unknown"
	sportWarningSymptomHigh      = "symptom_high_risk"
	sportWarningLimitation       = "limitation_recorded"
	sportWarningDataInsufficient = "data_insufficient"
	sportWarningNotMedical       = "not_medical_advice"
)

// 分析窗口与新鲜度。健康记录按 measured_at 存储，趋势默认窗口也是 90 天，
// 这里沿用同一时间尺度：超过 90 天未测量的指标不再作为“当前值”参与分析。
const (
	sportAnalysisWindow    = 90 * 24 * time.Hour
	sportRecentRecordLimit = 500
)

// analysisMetricNames 是运动分析实际使用的指标集合，与健康汇总保持同一口径。
var analysisMetricNames = summaryMetricNames

// analysisMetricRanges 复用健康模块的工程数据范围，避免两套校验漂移。
var analysisMetricRanges = summaryMetricRanges

// sportHighRiskSymptoms 是用户明确报告时需要立即停止运动并寻求医疗帮助的症状。
// 这里只做安全提示，不做任何疾病判断。
var sportHighRiskSymptoms = map[string]string{
	"chest_pain":       "胸痛",
	"chest_tightness":  "胸闷",
	"dyspnea":          "呼吸困难",
	"syncope":          "晕厥",
	"severe_dizziness": "严重头晕",
	"palpitation":      "心悸",
}

// sportSymptomAliases 允许调用方直接传中文症状名。
var sportSymptomAliases = map[string]string{
	"胸痛":   "chest_pain",
	"胸闷":   "chest_tightness",
	"呼吸困难": "dyspnea",
	"晕厥":   "syncope",
	"严重头晕": "severe_dizziness",
	"心悸":   "palpitation",
}

// SportRiskInput 是调用方传入的分析上下文。
// SymptomFlags 必须来自用户明确报告，不能由模型或系统推断。
type SportRiskInput struct {
	SymptomFlags []string
}

// SportSnapshotMetric 是本次分析实际使用的一个指标。
// Value 使用字符串保存 DECIMAL，避免 float 精度问题。
type SportSnapshotMetric struct {
	Metric     string    `json:"metric"`
	Name       string    `json:"name"`
	Value      string    `json:"value"`
	Unit       string    `json:"unit"`
	MeasuredAt time.Time `json:"measuredAt"`
	Source     string    `json:"source"`
}

// SportHealthSnapshot 只保存本次分析使用的指标，不保存完整档案、完整记录或病史。
type SportHealthSnapshot struct {
	Metrics   map[string]SportSnapshotMetric `json:"metrics"`
	BMI       *string                        `json:"bmi"`
	BMISource string                         `json:"bmiSource,omitempty"`
}

// SportDataQualityIssue 描述一个数据完整性问题。
type SportDataQualityIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SportDataQuality 是数据质量结论。
type SportDataQuality struct {
	Status string                  `json:"status"`
	Issues []SportDataQualityIssue `json:"issues"`
}

// SportRiskWarning 是面向用户的安全提示，不包含诊断结论。
type SportRiskWarning struct {
	Code    string `json:"code"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// SportAnalysis 是运动风险分析的内部结果，本批不写入 sport_recommendation。
type SportAnalysis struct {
	RiskLevel            SportRiskLevel      `json:"riskLevel"`
	SeekMedicalAttention bool                `json:"seekMedicalAttention"`
	Warnings             []SportRiskWarning  `json:"warnings"`
	DataQuality          SportDataQuality    `json:"dataQuality"`
	HealthSnapshot       SportHealthSnapshot `json:"healthSnapshot"`
	RuleVersion          string              `json:"ruleVersion"`
	ConfigPresent        bool                `json:"configPresent"`
	ProfilePresent       bool                `json:"profilePresent"`
	RecentRecordCount    int                 `json:"recentRecordCount"`

	// Config 是本次分析读取到的配置快照，仅供同一进程内的建议生成复用，
	// 不出现在 JSON、不写日志，避免重复查询并保证快照一致。
	Config *entity.SportUserConfig `json:"-"`
}

// SportRiskService 负责读取当前用户的健康数据并生成风险分级框架结果。
// 所有查询都带 user_id，且 user_id 只能来自调用方传入的 JWT 用户。
type SportRiskService struct {
	sportRepo  *repository.SportRepo
	healthRepo *repository.HealthRepo
}

func NewSportRiskService(sportRepo *repository.SportRepo, healthRepo *repository.HealthRepo) *SportRiskService {
	return &SportRiskService{sportRepo: sportRepo, healthRepo: healthRepo}
}

// Analyze 读取运动配置、健康档案和近期健康记录，返回内存中的结构化分析结果。
//
// 数据使用原则：
//   - 只有 measured_at 落在分析窗口内、且处于工程数据范围内的指标才作为当前值；
//   - 档案身高/体重只在记录缺失对应指标时补缺，并标记来源为 profile；
//   - 不查询其他用户数据，不接受请求体 user_id。
func (s *SportRiskService) Analyze(ctx context.Context, uid uint64, in SportRiskInput) (*SportAnalysis, error) {
	if uid == 0 {
		return nil, errcode.ErrUnauthorized
	}
	now := time.Now().UTC()
	windowStart := now.Add(-sportAnalysisWindow)
	windowEnd := now.Add(time.Minute)

	cfg, err := s.sportRepo.GetUserConfig(ctx, uid)
	if err != nil {
		return nil, internalError(err)
	}
	profile, err := s.healthRepo.GetSportRiskProfile(ctx, uid)
	if err != nil {
		return nil, internalError(err)
	}
	lastMeasuredAt, err := s.healthRepo.LatestMeasuredAt(ctx, uid)
	if err != nil {
		return nil, internalError(err)
	}
	records, err := s.healthRepo.ListSportRiskRecords(ctx, uid, windowStart, windowEnd, sportRecentRecordLimit)
	if err != nil {
		return nil, internalError(err)
	}

	out := &SportAnalysis{
		RiskLevel:         SportRiskUnknown,
		Warnings:          make([]SportRiskWarning, 0, 4),
		DataQuality:       SportDataQuality{Status: SportQualityOK, Issues: make([]SportDataQualityIssue, 0, 6)},
		HealthSnapshot:    SportHealthSnapshot{Metrics: make(map[string]SportSnapshotMetric)},
		RuleVersion:       SportRiskRuleVersion,
		Config:            cfg,
		ConfigPresent:     cfg != nil,
		ProfilePresent:    profile != nil,
		RecentRecordCount: len(records),
	}

	outOfRange := make(map[string]bool)
	recordMetricUsed := false
	for i := range records {
		rec := &records[i]
		for _, metric := range analysisMetricNames {
			if _, ok := out.HealthSnapshot.Metrics[metric]; ok {
				continue
			}
			valueText, ok, invalid := recordMetricValue(rec, metric)
			if invalid {
				outOfRange[metric] = true
				continue
			}
			if !ok {
				continue
			}
			meta := healthMetricMeta[metric]
			out.HealthSnapshot.Metrics[metric] = SportSnapshotMetric{
				Metric:     metric,
				Name:       meta.Name,
				Value:      valueText,
				Unit:       meta.Unit,
				MeasuredAt: rec.MeasuredAt,
				Source:     "record",
			}
			recordMetricUsed = true
		}
	}

	// 档案只补缺身高/体重，且必须处于工程有效范围；补缺值标记来源和时间。
	addProfileMetric(out, profile, "heightCm", profileHeight(profile))
	addProfileMetric(out, profile, "weightKg", profileWeight(profile))
	applyBMI(out)

	addIssue := func(code, message string) {
		out.DataQuality.Issues = append(out.DataQuality.Issues, SportDataQualityIssue{Code: code, Message: message})
	}

	if cfg == nil {
		addIssue(sportIssueConfigMissing, "尚未设置运动配置")
	}
	if profile == nil {
		addIssue(sportIssueProfileMissing, "尚未建立健康档案")
	}
	if lastMeasuredAt == nil {
		addIssue(sportIssueRecordMissing, "尚无健康记录")
	} else if lastMeasuredAt.Before(windowStart) {
		addIssue(sportIssueMetricExpired, "最近一次健康测量已超过 90 天，当前值不可用")
	}
	for _, metric := range analysisMetricNames {
		if outOfRange[metric] {
			addIssue(sportIssueMetricOutOfRange, healthMetricMeta[metric].Name+"存在超出工程数据范围的记录，已忽略该值")
		}
	}
	if len(out.HealthSnapshot.Metrics) == 0 {
		addIssue(sportIssueNoUsableMetric, "近期没有可用于分析的指标")
	} else if !hasBodyMetric(out.HealthSnapshot) {
		addIssue(sportIssueBodyIncomplete, "身高或体重数据不完整，无法建立基础身体数据")
	}
	if !recordMetricUsed && out.RecentRecordCount > 0 {
		addIssue(sportIssueRecentMetricMiss, "近期记录中没有分析所需的指标")
	}

	highSymptoms, unknownSymptoms := normalizeSymptomFlags(in.SymptomFlags)
	for _, flag := range unknownSymptoms {
		addIssue(sportIssueSymptomUnknown, "存在未识别的症状标记："+flag)
	}

	out.RiskLevel = decideSportRisk(cfg, out.HealthSnapshot, highSymptoms, unknownSymptoms, recordMetricUsed)

	switch {
	case len(highSymptoms) > 0:
		out.SeekMedicalAttention = true
		out.Warnings = append(out.Warnings, SportRiskWarning{
			Code:    sportWarningSymptomHigh,
			Level:   "critical",
			Message: "你报告了需要立即关注的身体症状，请停止运动并及时寻求医疗帮助；本系统不提供诊断。",
		})
	case out.RiskLevel == SportRiskUnknown:
		out.Warnings = append(out.Warnings, SportRiskWarning{
			Code:    sportWarningDataInsufficient,
			Level:   "attention",
			Message: "当前健康数据或配置不足，无法给出运动风险分级，请补充数据后再评估。",
		})
	}
	if cfg != nil && cfg.Limitations != nil && strings.TrimSpace(*cfg.Limitations) != "" {
		out.Warnings = append(out.Warnings, SportRiskWarning{
			Code:    sportWarningLimitation,
			Level:   "attention",
			Message: "已记录你填写的运动限制，请在专业人员指导下选择运动方式，本结果未做医学评估。",
		})
	}
	out.Warnings = append(out.Warnings, SportRiskWarning{
		Code:    sportWarningNotMedical,
		Level:   "info",
		Message: "运动风险分级仅基于工程规则和数据完整性，不构成医学诊断。",
	})

	out.DataQuality.Status = qualityStatus(out.RiskLevel, out.DataQuality.Issues)
	return out, nil
}

// recordMetricValue 从一条健康记录中取出指定指标。
// ok=false 表示该记录没有该指标；invalid=true 表示值存在但超出工程有效范围。
func recordMetricValue(rec *entity.HealthRecord, metric string) (value string, ok bool, invalid bool) {
	if rec == nil {
		return "", false, false
	}
	rg, hasRange := analysisMetricRanges[metric]

	var d *decimal.Decimal
	var u *uint16
	switch metric {
	case "heightCm":
		d = rec.HeightCm
	case "weightKg":
		d = rec.WeightKg
	case "bloodSugarMmol":
		d = rec.BloodSugarMmol
	case "systolicPressure":
		u = rec.SystolicPressure
	case "diastolicPressure":
		u = rec.DiastolicPressure
	case "heartRate":
		u = rec.HeartRate
	case "sleepDurationHours":
		d = rec.SleepDurationHours
	default:
		return "", false, false
	}

	if d == nil && u == nil {
		return "", false, false
	}
	if !hasRange {
		return "", false, false
	}
	if d != nil {
		if d.LessThan(rg.Min) || d.GreaterThan(rg.Max) {
			return "", false, true
		}
		return d.StringFixed(2), true, false
	}
	value = strconv.FormatUint(uint64(*u), 10)
	ud := decimal.NewFromInt(int64(*u))
	if ud.LessThan(rg.Min) || ud.GreaterThan(rg.Max) {
		return "", false, true
	}
	return value, true, false
}

func addProfileMetric(out *SportAnalysis, profile *entity.HealthProfile, metric string, value *decimal.Decimal) {
	if out == nil || profile == nil || value == nil {
		return
	}
	if _, ok := out.HealthSnapshot.Metrics[metric]; ok {
		return
	}
	rg, ok := analysisMetricRanges[metric]
	if !ok || !metricWithinRange(value, rg) {
		return
	}
	meta := healthMetricMeta[metric]
	out.HealthSnapshot.Metrics[metric] = SportSnapshotMetric{
		Metric:     metric,
		Name:       meta.Name,
		Value:      value.StringFixed(2),
		Unit:       meta.Unit,
		MeasuredAt: profile.UpdatedAt,
		Source:     "profile",
	}
}

// applyBMI 只在身高体重都有效时计算 BMI。BMI 只作为展示数据，
// 本批不参与风险分级，也不能据此判断用户是否适合运动。
func applyBMI(out *SportAnalysis) {
	if out == nil {
		return
	}
	heightMetric, okH := out.HealthSnapshot.Metrics["heightCm"]
	weightMetric, okW := out.HealthSnapshot.Metrics["weightKg"]
	if !okH || !okW {
		return
	}
	height, err := decimal.NewFromString(heightMetric.Value)
	if err != nil || !height.IsPositive() {
		return
	}
	weight, err := decimal.NewFromString(weightMetric.Value)
	if err != nil || !weight.IsPositive() {
		return
	}
	heightMeter := height.Div(decimal.NewFromInt(100))
	bmi := weight.Div(heightMeter.Pow(decimal.NewFromInt(2))).Round(2)
	text := bmi.StringFixed(2)
	source := heightMetric.Source
	if heightMetric.Source != weightMetric.Source {
		source = heightMetric.Source + "+" + weightMetric.Source
	}
	out.HealthSnapshot.BMI = &text
	out.HealthSnapshot.BMISource = source
}

func hasBodyMetric(s SportHealthSnapshot) bool {
	_, okH := s.Metrics["heightCm"]
	_, okW := s.Metrics["weightKg"]
	return okH && okW
}

// normalizeSymptomFlags 归一化症状标记，返回已识别的高风险症状和未识别标记。
func normalizeSymptomFlags(raw []string) (highRisk []string, unknown []string) {
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		flag := strings.ToLower(strings.TrimSpace(item))
		if flag == "" {
			continue
		}
		if alias, ok := sportSymptomAliases[flag]; ok {
			flag = alias
		}
		if _, ok := seen[flag]; ok {
			continue
		}
		seen[flag] = struct{}{}
		if _, ok := sportHighRiskSymptoms[flag]; ok {
			highRisk = append(highRisk, flag)
		} else {
			unknown = append(unknown, flag)
		}
	}
	return highRisk, unknown
}

// decideSportRisk 只实现数据完整性规则，不实现医学数值阈值。
//
// 优先级：高风险症状 > 有未识别症状 > 缺少配置/身体基础数据/近期指标 > low。
// low 的含义是“未命中任何已配置的风险规则”，不代表健康正常，也不代表适合运动。
func decideSportRisk(cfg *entity.SportUserConfig, snapshot SportHealthSnapshot, highSymptoms, unknownSymptoms []string, recordMetricUsed bool) SportRiskLevel {
	switch {
	case len(highSymptoms) > 0:
		return SportRiskHigh
	case len(unknownSymptoms) > 0:
		return SportRiskUnknown
	case cfg == nil:
		return SportRiskUnknown
	case len(snapshot.Metrics) == 0:
		return SportRiskUnknown
	case !hasBodyMetric(snapshot):
		return SportRiskUnknown
	case !recordMetricUsed:
		return SportRiskUnknown
	default:
		return SportRiskLow
	}
}

func qualityStatus(level SportRiskLevel, issues []SportDataQualityIssue) string {
	if level == SportRiskUnknown {
		return SportQualityInsufficient
	}
	if len(issues) > 0 {
		return SportQualityPartial
	}
	return SportQualityOK
}
