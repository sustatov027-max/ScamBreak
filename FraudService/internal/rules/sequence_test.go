package rules

import (
	"testing"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

func TestSequenceRule_Code(t *testing.T) {
	rule := NewSequenceRule()
	if got := rule.Code(); got != "PAYMENT_SEQUENCE" {
		t.Fatalf("ожидался код PAYMENT_SEQUENCE, получено %q", got)
	}
}

func TestSequenceRule_Evaluate(t *testing.T) {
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
			name: "недостаточно предыдущих платежей (< 2)",
			ctx: &domain.AnalysisContext{
				RecentAmounts: []float64{1000},
				Payment:       domain.PaymentCreatedEvent{Amount: 5000},
			},
			wantHit: false,
		},
		{
			name: "суммы не возрастают",
			ctx: &domain.AnalysisContext{
				RecentAmounts: []float64{500, 1000}, // prev1=500, prev2=1000
				Payment:       domain.PaymentCreatedEvent{Amount: 2500},
			},
			wantHit: false,
		},
		{
			name: "возрастают, но current < 2 * prev2",
			ctx: &domain.AnalysisContext{
				RecentAmounts: []float64{1500, 1000}, // prev2=1000, prev1=1500
				Payment:       domain.PaymentCreatedEvent{Amount: 1999},
			},
			wantHit: false,
		},
		{
			name: "паттерн нарастающих платежей (граница current == 2 * prev2)",
			ctx: &domain.AnalysisContext{
				RecentAmounts: []float64{1500, 1000}, // prev2=1000 -> prev1=1500 -> current=2000
				Payment:       domain.PaymentCreatedEvent{Amount: 2000},
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "правило выключено в настройках БД",
			ctx: &domain.AnalysisContext{
				RecentAmounts: []float64{2000, 1000},
				Payment:       domain.PaymentCreatedEvent{Amount: 5000},
				Settings: map[string]domain.RiskRule{
					"PAYMENT_SEQUENCE": {
						Code:      "PAYMENT_SEQUENCE",
						IsEnabled: false,
					},
				},
			},
			wantHit: false,
		},
		{
			name: "кастомный вес из настроек БД",
			ctx: &domain.AnalysisContext{
				RecentAmounts: []float64{2000, 1000},
				Payment:       domain.PaymentCreatedEvent{Amount: 5000},
				Settings: map[string]domain.RiskRule{
					"PAYMENT_SEQUENCE": {
						Code:      "PAYMENT_SEQUENCE",
						IsEnabled: true,
						Weight:    28,
					},
				},
			},
			wantHit:   true,
			wantScore: 28,
		},
	}

	rule := NewSequenceRule()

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
			if res.RuleCode != "PAYMENT_SEQUENCE" {
				t.Errorf("ожидался RuleCode=PAYMENT_SEQUENCE, получено %q", res.RuleCode)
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
