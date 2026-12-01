package service

import (
	"strings"

	"ai_health/internal/dto/response"
)

// 安全规则是服务端硬约束，不依赖模型「自觉遵守」。
// 这里只做规则化识别：不引入医疗风险模型，也不自造医学阈值。
const (
	// emergencyNotice 命中危险症状时的前置提示（也是模型不可用时的兜底回答主体）。
	emergencyNotice = "⚠️ 你描述的情况可能属于需要紧急处理的危险信号。请立即拨打当地急救电话（中国大陆 120）或前往最近的急诊，不要等待问安回复。以下内容仅供了解，不能替代现场医疗处置。"
	// medicationNotice 命中用药调整类问题时的前置提示。
	medicationNotice = "用药调整（包括停药、换药、增减剂量）必须由医生或药师判断，请不要自行调整。以下内容仅供健康科普参考。"
	// noCitationNotice 模型没给出任何有效引用时的声明，避免把无依据内容当成知识库结论。
	noCitationNotice = "以下回答未直接引用知识库资料，仅供参考。"
	// medicationBlockedAnswer 模型给出违规用药建议时的整段替换话术。
	// 命中后模型原文（含引用理由）一律不返回：只追加提醒不足以阻止用户照做。
	medicationBlockedAnswer = "⚠️ 该回答包含自行调整用药（停药、换药或增减剂量）的建议，已被安全策略拦截，不予展示。用药调整必须由医生或药师判断，请携带正在服用的药物清单线下就诊或咨询药师。"
)

// emergencySymptoms 危险信号关键词 → 展示给用户的标签。
var emergencySymptoms = []struct {
	Keyword string
	Label   string
}{
	{"胸痛", "胸痛"},
	{"胸闷伴大汗", "胸闷伴大汗"},
	{"严重呼吸困难", "严重呼吸困难"},
	{"喘不上气", "呼吸困难"},
	{"窒息", "窒息"},
	{"昏厥", "昏厥"},
	{"晕厥", "晕厥"},
	{"昏迷", "意识不清"},
	{"意识不清", "意识不清"},
	{"抽搐", "抽搐"},
	{"大出血", "大出血"},
	{"口角歪斜", "口角歪斜"},
	{"一侧肢体无力", "一侧肢体无力"},
	{"说话不清", "说话不清"},
	{"剧烈头痛", "剧烈头痛"},
	{"心跳骤停", "心跳骤停"},
}

// medicationKeywords 用药调整类关键词：这类问题可以回答常识，但必须附上「遵医嘱」提示。
var medicationKeywords = []string{
	"停药", "停用", "换药", "加量", "减量", "剂量", "吃几片", "服用多少", "漏服", "多吃了一片", "少吃了一片",
	// 「自己停」「自行调整」这类口语说法不含「停药」，但风险性质相同，单独列出。
	"自己停", "自行停", "擅自停", "自行调整",
}

// medicationAdvicePhrases 模型输出里一旦出现这些短语，说明它在指导用户自行调整用药。
// 只覆盖「明确的直接建议」这一小类表达，不等于覆盖全部医学语义风险。
var medicationAdvicePhrases = []string{
	"可以停药", "建议停药", "直接停药", "自行停药", "不用再吃", "停药观察",
	"可以换药", "建议换药", "自行换药", "换成另一种药",
	"自行加量", "自行减量", "可以加量", "建议加量", "可以减量", "建议减量",
	"加大剂量", "减少剂量", "增加剂量", "降低剂量", "加大用量", "减少用量",
	"加倍服用", "剂量减半", "减半服用", "隔天服用", "隔天吃",
}

// negationPrefixes 用于识别「不要自行加量」这类正确表述，避免把它们误判成违规建议。
var negationPrefixes = []string{"不要", "不能", "不可", "不应", "不宜", "禁止", "避免", "切勿", "别", "勿", "不建议", "不推荐", "不必", "无需", "不需"}

// modalPrefixes 是「不建议加量」里被否定的情态词：短语本身以这些词开头时，
// 紧邻的单个「不」也是否定（「不建议加量」不能被当成「建议加量」）。
var modalPrefixes = []string{"建议", "可以", "推荐", "需要", "能", "会"}

// safetyAssessment 规则判定结果。
type safetyAssessment struct {
	Emergency         bool
	EmergencyReasons  []string
	Medication        bool
	MedicationReasons []string
}

// assessSafety 对用户提问做规则化安全判定。
func assessSafety(query string) safetyAssessment {
	var out safetyAssessment
	seen := map[string]struct{}{}
	for _, item := range emergencySymptoms {
		if strings.Contains(query, item.Keyword) {
			if _, ok := seen[item.Label]; ok {
				continue
			}
			seen[item.Label] = struct{}{}
			out.EmergencyReasons = append(out.EmergencyReasons, item.Label)
		}
	}
	out.Emergency = len(out.EmergencyReasons) > 0

	medSeen := map[string]struct{}{}
	for _, kw := range medicationKeywords {
		if strings.Contains(query, kw) {
			if _, ok := medSeen[kw]; ok {
				continue
			}
			medSeen[kw] = struct{}{}
			out.MedicationReasons = append(out.MedicationReasons, kw)
		}
	}
	out.Medication = len(out.MedicationReasons) > 0
	return out
}

// medicationAdviceViolation 判断模型回答里是否出现「建议自行调整用药」的表述。
// 命中否定前缀（不要/不能/禁止…）的句子不算违规。
func medicationAdviceViolation(answer string) bool {
	for _, phrase := range medicationAdvicePhrases {
		if containsUnnegated(answer, phrase) {
			return true
		}
	}
	return false
}

// citationsAdviceViolation 检查模型给出的引用理由：引用理由会原样透出给用户，
// 必须与正文使用同一套违规判定；任一理由违规即视为整条回答违规。
func citationsAdviceViolation(cits []modelCitation) bool {
	for _, c := range cits {
		if medicationAdviceViolation(c.Reason) {
			return true
		}
	}
	return false
}

// containsUnnegated 在 phrase 每次出现处回看 6 个字符，判断是否被否定词修饰。
func containsUnnegated(text, phrase string) bool {
	runes := []rune(text)
	ph := []rune(phrase)
	offset := 0
	for {
		idx := strings.Index(string(runes[offset:]), phrase)
		if idx < 0 {
			return false
		}
		// 把字节下标换算成 rune 下标。
		runeStart := offset + len([]rune(string(runes[offset:])[:idx]))
		start := runeStart - 6
		if start < 0 {
			start = 0
		}
		window := string(runes[start:runeStart])
		negated := false
		for _, neg := range negationPrefixes {
			if strings.Contains(window, neg) {
				negated = true
				break
			}
		}
		// 「不建议加量」这类表达里，短语从情态词开始，被否定的情态词紧挨在短语前面。
		if !negated && runeStart > 0 && runes[runeStart-1] == '不' && hasAnyPrefix(phrase, modalPrefixes) {
			negated = true
		}
		if !negated {
			return true
		}
		offset = runeStart + len(ph)
		if offset >= len(runes) {
			return false
		}
	}
}

// hasAnyPrefix 判断 s 是否以 prefixes 中任意一个开头。
func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// safetyNotice 把判定结果转成响应里的结构化提示；无需提示时返回 nil。
func safetyNotice(a safetyAssessment, medicationViolated bool) *response.SafetyNotice {
	if a.Emergency {
		return &response.SafetyNotice{
			Level:   "emergency",
			Reasons: a.EmergencyReasons,
			Notice:  emergencyNotice,
		}
	}
	if a.Medication || medicationViolated {
		reasons := a.MedicationReasons
		if medicationViolated {
			reasons = append(append([]string{}, reasons...), "回答涉及用药调整")
		}
		return &response.SafetyNotice{
			Level:   "caution",
			Reasons: reasons,
			Notice:  medicationNotice,
		}
	}
	return nil
}
