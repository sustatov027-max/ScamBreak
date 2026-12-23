package rules

import (
	"testing"
	"time"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

func TestActivityChangeRule_Code(t *testing.T) {
	rule := NewActivityChangeRule()
	if got := rule.Code(); got != "ACTIVITY_CHANGE" {
		t.Fatalf("ожидался код ACTIVITY_CHANGE, получено %q", got)
	}
}

func TestActivityChangeRule_Evaluate(t *testing.T) {
	customThreshold := 2.0
	now := time.Now()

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
				Count1h: 20,
			},
			wantHit: false,
		},
		{
			name: "недостаточно платежей (< 10)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 9,
				},
				Count1h: 20,
			},
			wantHit: false,
		},
		{
			name: "нормальная интенсивность (окно по умолчанию 30 дней)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 720, // avgHourly = 1.0, порог = 5.0
				},
				Count1h: 5,
			},
			wantHit: false,
		},
		{
			name: "резкий всплеск активности (окно по умолчанию 30 дней)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 720, // avgHourly = 1.0, порог = 5.0
				},
				Count1h: 6,
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "резкий всплеск с учётом CreatedAt (10 дней)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 240, // avgHourly ~ 1.0 за 10 дней, порог = 5.0
					CreatedAt:     now.Add(-10 * 24 * time.Hour),
				},
				Count1h: 6,
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "аккаунт создан менее суток назад (минимум 1 день)",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 24, // avgHourly = 1.0 за 1 день, порог = 5.0
					CreatedAt:     now.Add(-2 * time.Hour),
				},
				Count1h: 6,
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "правило выключено в настройках БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 100,
				},
				Count1h: 50,
				Settings: map[string]domain.RiskRule{
					"ACTIVITY_CHANGE": {
						Code:      "ACTIVITY_CHANGE",
						IsEnabled: false,
					},
				},
			},
			wantHit: false,
		},
		{
			name: "кастомный вес и множитель из настроек БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 720, // avgHourly = 1.0, кастомный порог = 2.0
				},
				Count1h: 3,
				Settings: map[string]domain.RiskRule{
					"ACTIVITY_CHANGE": {
						Code:      "ACTIVITY_CHANGE",
						IsEnabled: true,
						Weight:    30,
						Threshold: &customThreshold,
					},
				},
			},
			wantHit:   true,
			wantScore: 30,
		},
	}

	rule := NewActivityChangeRule()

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
			if res.RuleCode != "ACTIVITY_CHANGE" {
				t.Errorf("ожидался RuleCode=ACTIVITY_CHANGE, получено %q", res.RuleCode)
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
