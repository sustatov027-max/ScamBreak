package rules

import (
	"testing"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

func TestDeviceRule_Code(t *testing.T) {
	rule := NewDeviceRule()
	if got := rule.Code(); got != "NEW_DEVICE" {
		t.Fatalf("ожидался код NEW_DEVICE, получено %q", got)
	}
}

func TestDeviceRule_Evaluate(t *testing.T) {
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
				Payment: domain.PaymentCreatedEvent{DeviceUID: "dev-new"},
			},
			wantHit: false,
		},
		{
			name: "известное устройство",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:       true,
					KnownDevices: []string{"dev-1", "dev-2"},
				},
				Payment: domain.PaymentCreatedEvent{DeviceUID: "dev-2"},
			},
			wantHit: false,
		},
		{
			name: "новое неизвестное устройство",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:       true,
					KnownDevices: []string{"dev-1"},
				},
				Payment: domain.PaymentCreatedEvent{DeviceUID: "dev-unknown"},
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "пустой список известных устройств",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:       true,
					KnownDevices: nil,
				},
				Payment: domain.PaymentCreatedEvent{DeviceUID: "dev-first"},
			},
			wantHit:   true,
			wantScore: 15,
		},
		{
			name: "правило выключено в настройках БД",
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:       true,
					KnownDevices: []string{"dev-1"},
				},
				Payment: domain.PaymentCreatedEvent{DeviceUID: "dev-unknown"},
				Settings: map[string]domain.RiskRule{
					"NEW_DEVICE": {
						Code:      "NEW_DEVICE",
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
					Exists:       true,
					KnownDevices: []string{"dev-1"},
				},
				Payment: domain.PaymentCreatedEvent{DeviceUID: "dev-unknown"},
				Settings: map[string]domain.RiskRule{
					"NEW_DEVICE": {
						Code:      "NEW_DEVICE",
						IsEnabled: true,
						Weight:    25,
					},
				},
			},
			wantHit:   true,
			wantScore: 25,
		},
	}

	rule := NewDeviceRule()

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
			if res.RuleCode != "NEW_DEVICE" {
				t.Errorf("ожидался RuleCode=NEW_DEVICE, получено %q", res.RuleCode)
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
