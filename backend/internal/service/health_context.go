package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"ai_health/internal/repository"
)

const agentHealthWindow = 90 * 24 * time.Hour

type healthContextMetric struct {
	Metric     string
	Name       string
	Value      string
	Unit       string
	MeasuredAt time.Time
	RecordID   uint64
}

type healthContext struct {
	Categories []string
	Metrics    []healthContextMetric
	Text       string
}

type healthContextBuilder struct {
	health *HealthService
}

func newHealthContextBuilder(health *HealthService) *healthContextBuilder {
	return &healthContextBuilder{health: health}
}

func requestedHealthMetrics(question string) []string {
	q := strings.ToLower(question)
	selected := map[string]bool{}
	checks := []struct {
		metric string
		words  []string
	}{
		{"heightCm", []string{"身高", "height"}},
		{"weightKg", []string{"体重", "weight", "体重指数", "bmi"}},
		{"bloodSugarMmol", []string{"血糖", "blood sugar", "glucose"}},
		{"systolicPressure", []string{"血压", "收缩压", "systolic", "blood pressure"}},
		{"diastolicPressure", []string{"血压", "舒张压", "diastolic", "blood pressure"}},
		{"heartRate", []string{"心率", "脉搏", "heart rate"}},
		{"sleepDurationHours", []string{"睡眠", "睡眠时长", "sleep"}},
	}
	for _, check := range checks {
		for _, word := range check.words {
			if strings.Contains(q, word) {
				selected[check.metric] = true
				break
			}
		}
	}
	order := []string{"heightCm", "weightKg", "bloodSugarMmol", "systolicPressure", "diastolicPressure", "heartRate", "sleepDurationHours"}
	out := make([]string, 0, len(selected))
	for _, metric := range order {
		if selected[metric] {
			out = append(out, metric)
		}
	}
	return out
}

func (b *healthContextBuilder) categories(question string) []string {
	labels := map[string]string{
		"heightCm": "身高", "weightKg": "体重", "bloodSugarMmol": "血糖",
		"systolicPressure": "血压（收缩压）", "diastolicPressure": "血压（舒张压）",
		"heartRate": "心率", "sleepDurationHours": "睡眠时长",
	}
	metrics := requestedHealthMetrics(question)
	out := make([]string, 0, len(metrics))
	for _, metric := range metrics {
		out = append(out, labels[metric])
	}
	return out
}

func (b *healthContextBuilder) Categories(question string) []string {
	return b.categories(question)
}

func (b *healthContextBuilder) Build(ctx context.Context, uid uint64, question string) (*healthContext, error) {
	if b == nil || b.health == nil || uid == 0 {
		return nil, fmt.Errorf("个人健康上下文服务不可用")
	}
	metrics := requestedHealthMetrics(question)
	rows, err := b.health.LatestAgentMetrics(ctx, uid, metrics)
	if err != nil {
		return nil, err
	}
	labels := map[string][2]string{
		"heightCm": {"身高", "cm"}, "weightKg": {"体重", "kg"},
		"bloodSugarMmol": {"血糖", "mmol/L"}, "systolicPressure": {"收缩压", "mmHg"},
		"diastolicPressure": {"舒张压", "mmHg"}, "heartRate": {"心率", "bpm"},
		"sleepDurationHours": {"睡眠时长", "h"},
	}
	out := &healthContext{Categories: b.categories(question), Metrics: make([]healthContextMetric, 0, len(rows))}
	byMetric := make(map[string]repository.LatestMetricRow, len(rows))
	for _, row := range rows {
		byMetric[row.Metric] = row
	}
	if systolic, ok := byMetric["systolicPressure"]; ok {
		if diastolic, paired := byMetric["diastolicPressure"]; paired && systolic.RecordID != diastolic.RecordID {
			delete(byMetric, "systolicPressure")
			delete(byMetric, "diastolicPressure")
		}
	}
	metricNames := make([]string, 0, len(byMetric))
	for metric := range byMetric {
		metricNames = append(metricNames, metric)
	}
	sort.Strings(metricNames)
	for _, metric := range metricNames {
		row := byMetric[metric]
		meta := labels[metric]
		out.Metrics = append(out.Metrics, healthContextMetric{
			Metric: metric, Name: meta[0], Unit: meta[1], Value: row.Value,
			MeasuredAt: row.MeasuredAt, RecordID: row.RecordID,
		})
	}
	out.Text = formatHealthContext(out.Metrics)
	return out, nil
}

func formatHealthContext(metrics []healthContextMetric) string {
	if len(metrics) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("本次经用户授权的个人测量数据（只作当前问题参考）：\n")
	for _, metric := range metrics {
		fmt.Fprintf(&b, "- %s：%s %s，测量时间 %s", metric.Name, metric.Value, metric.Unit, metric.MeasuredAt.Format(time.RFC3339))
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}
