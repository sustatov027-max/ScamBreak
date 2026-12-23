package rules

import (
	"testing"
	"time"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

func TestTimeAnomalyRule_Code(t *testing.T) {
	rule := NewTimeAnomalyRule()
	if got := rule.Code(); got != "UNUSUAL_TIME" {
		t.Fatalf("ожидался код UNUSUAL_TIME, получено %q", got)
	}
}

func TestTimeAnomalyRule_Evaluate(t *testing.T) {
	utcTime := func(hour int) time.Time {
		return time.Date(2026, 12, 23, hour, 0, 0, 0, time.UTC)
	}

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
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(3)},
			},
			wantHit: false,
		},
		{
			name: "недостаточно платежей (< 3)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 2,
					UsualHourFrom: 9,
					UsualHourTo:   22,
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(3)},
			},
			wantHit: false,
		},
		{
			name: "привычный интервал не задан (0..0)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 0,
					UsualHourTo:   0,
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(3)},
			},
			wantHit: false,
		},
		{
			name: "операция внутри дневного интервала 09:00-22:00",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 9,
					UsualHourTo:   22,
					HomeTimezone:  "UTC",
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(14)},
			},
			wantHit: false,
		},
		{
			name: "операция вне дневного интервала 09:00-22:00",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 9,
					UsualHourTo:   22,
					HomeTimezone:  "UTC",
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(3)},
			},
			wantHit:   true,
			wantScore: 10,
		},
		{
			name: "учёт смещения часового пояса (+03:00)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 9,
					UsualHourTo:   22,
					HomeTimezone:  "+03:00",
				},
				// 06:00 UTC == 09:00 +03:00 (внутри интервала)
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(6)},
			},
			wantHit: false,
		},
		{
			name: "интервал через полночь 22:00-04:00: операция внутри (02:00)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 22,
					UsualHourTo:   4,
					HomeTimezone:  "UTC",
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(2)},
			},
			wantHit: false,
		},
		{
			name: "интервал через полночь 22:00-04:00: операция вне (12:00)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 22,
					UsualHourTo:   4,
					HomeTimezone:  "UTC",
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(12)},
			},
			wantHit:   true,
			wantScore: 10,
		},
		{
			name: "правило выключено в настройках БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 9,
					UsualHourTo:   22,
					HomeTimezone:  "UTC",
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(3)},
				Settings: map[string]domain.RiskRule{
					"UNUSUAL_TIME": {
						Code:      "UNUSUAL_TIME",
						IsEnabled: false,
					},
				},
			},
			wantHit: false,
		},
		{
			name: "кастомный вес из настроек БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					UsualHourFrom: 9,
					UsualHourTo:   22,
					HomeTimezone:  "UTC",
				},
				Payment: domain.PaymentCreatedEvent{OperationTime: utcTime(3)},
				Settings: map[string]domain.RiskRule{
					"UNUSUAL_TIME": {
						Code:      "UNUSUAL_TIME",
						IsEnabled: true,
						Weight:    18,
					},
				},
			},
			wantHit:   true,
			wantScore: 18,
		},
	}

	rule := NewTimeAnomalyRule()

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
			if res.RuleCode != "UNUSUAL_TIME" {
				t.Errorf("ожидался RuleCode=UNUSUAL_TIME, получено %q", res.RuleCode)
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
