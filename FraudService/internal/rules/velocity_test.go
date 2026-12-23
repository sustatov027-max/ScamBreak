package rules

import (
	"testing"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

func TestVelocityRule_Code(t *testing.T) {
	rule := NewVelocityRule()
	if got := rule.Code(); got != "VELOCITY" {
		t.Fatalf("ожидался код VELOCITY, получено %q", got)
	}
}

func TestVelocityRule_Evaluate(t *testing.T) {
	customThreshold := 3.0

	tests := []struct {
		name      string
		ctx       *domain.AnalysisContext
		wantHit   bool
		wantScore int
	}{
		{
			name:    "nil контекст",
			ctx:     nil,
			wantHit: false,
		},
		{
			name: "частота в пределах нормы",
			ctx: &domain.AnalysisContext{
				Count1m: 4,
				Count1h: 14,
			},
			wantHit: false,
		},
		{
			name: "граница: ровно 5 операций за минуту",
			ctx: &domain.AnalysisContext{
				Count1m: 5,
				Count1h: 5,
			},
			wantHit:   true,
			wantScore: 20,
		},
		{
			name: "превышение часового порога (15)",
			ctx: &domain.AnalysisContext{
				Count1m: 1,
				Count1h: 15,
			},
			wantHit:   true,
			wantScore: 20,
		},
		{
			name: "правило выключено в настройках БД",
			ctx: &domain.AnalysisContext{
				Count1m: 10,
				Count1h: 30,
				Settings: map[string]domain.RiskRule{
					"VELOCITY": {
						Code:      "VELOCITY",
						IsEnabled: false,
					},
				},
			},
			wantHit: false,
		},
		{
			name: "кастомный вес и порог из настроек БД",
			ctx: &domain.AnalysisContext{
				Count1m: 3,
				Count1h: 3,
				Settings: map[string]domain.RiskRule{
					"VELOCITY": {
						Code:      "VELOCITY",
						IsEnabled: true,
						Weight:    35,
						Threshold: &customThreshold,
					},
				},
			},
			wantHit:   true,
			wantScore: 35,
		},
	}

	rule := NewVelocityRule()

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := rule.Evaluate(tc.ctx)

			if !tc.wantHit {
				if res != nil {
					t.Fatalf("ожидалось nil, но правило сработало: %+v", res)
				}
				return
			}

			if res == nil {
				t.Fatal("ожидалось срабатывание правила, получено nil")
			}
			if res.RuleCode != "VELOCITY" {
				t.Errorf("ожидался RuleCode=VELOCITY, получено %q", res.RuleCode)
			}
			if res.ScoreDelta != tc.wantScore {
				t.Errorf("ожидался ScoreDelta=%d, получено %d", tc.wantScore, res.ScoreDelta)
			}
			if res.Details == "" {
				t.Error("ожидалось непустое поле Details")
			}
		})
	}
}
