package rules

import (
	"testing"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

func TestBehaviorRule_Code(t *testing.T) {
	rule := NewBehaviorRule()
	if got := rule.Code(); got != "BEHAVIOR_DEVIATION" {
		t.Fatalf("ожидался код BEHAVIOR_DEVIATION, получено %q", got)
	}
}

func TestBehaviorRule_Evaluate(t *testing.T) {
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
			name: "профиль не существует",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{Exists: false},
				Payment: domain.PaymentCreatedEvent{Amount: 50000},
			},
			wantHit: false,
		},
		{
			name: "недостаточная история (< 5 платежей)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 4,
					AvgAmount:     1000,
				},
				Payment: domain.PaymentCreatedEvent{Amount: 10000},
			},
			wantHit: false,
		},
		{
			name: "граница: ровно 5x среднего",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					AvgAmount:     1000,
				},
				Payment: domain.PaymentCreatedEvent{Amount: 5000},
			},
			wantHit: false,
		},
		{
			name: "превышение среднего более чем в 5 раз",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					AvgAmount:     1000,
				},
				Payment: domain.PaymentCreatedEvent{Amount: 5100},
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "правило выключено в настройках БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 10,
					AvgAmount:     1000,
				},
				Payment: domain.PaymentCreatedEvent{Amount: 10000},
				Settings: map[string]domain.RiskRule{
					"BEHAVIOR_DEVIATION": {
						Code:      "BEHAVIOR_DEVIATION",
						IsEnabled: false,
					},
				},
			},
			wantHit: false,
		},
		{
			name: "кастомный вес и порог из настроек БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 6,
					AvgAmount:     1000,
				},
				Payment: domain.PaymentCreatedEvent{Amount: 3100},
				Settings: map[string]domain.RiskRule{
					"BEHAVIOR_DEVIATION": {
						Code:      "BEHAVIOR_DEVIATION",
						IsEnabled: true,
						Weight:    22,
						Threshold: &customThreshold,
					},
				},
			},
			wantHit:   true,
			wantScore: 22,
		},
	}

	rule := NewBehaviorRule()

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
			if res.RuleCode != "BEHAVIOR_DEVIATION" {
				t.Errorf("ожидался RuleCode=BEHAVIOR_DEVIATION, получено %q", res.RuleCode)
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
