package rules

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sustatov027-max/ScamBreak/FraudService/internal/domain"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestNetworkRule_Code(t *testing.T) {
	rule := NewNetworkRule()
	if got := rule.Code(); got != "NETWORK_ANOMALY" {
		t.Fatalf("ожидался код NETWORK_ANOMALY, получено %q", got)
	}
}

func TestNetworkRule_Evaluate(t *testing.T) {
	newMockRule := func(fn roundTripFunc) *NetworkRule {
		r := NewNetworkRule()
		r.httpClient = &http.Client{Transport: fn}
		return r
	}

	tests := []struct {
		name      string
		setup     func() *NetworkRule
		ctx       *domain.AnalysisContext
		wantHit   bool
		wantScore int
	}{
		{
			name:  "nil контекст",
			setup: NewNetworkRule,
			ctx:   nil,
		},
		{
			name:  "профиль не существует",
			setup: NewNetworkRule,
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{Exists: false},
				Payment: domain.PaymentCreatedEvent{IPAddress: "1.2.3.4"},
			},
			wantHit: false,
		},
		{
			name:  "недостаточно платежей (< 3)",
			setup: NewNetworkRule,
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 2,
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "1.2.3.4"},
			},
			wantHit: false,
		},
		{
			name:  "известный IP из списка KnownNetworks",
			setup: NewNetworkRule,
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "185.15.20.10"},
			},
			wantHit: false,
		},
		{
			name: "новый IP, но страна совпадает (мягкое срабатывание — половина веса)",
			setup: func() *NetworkRule {
				return newMockRule(func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(`{"countryCode":"RU"}`)),
						Header:     make(http.Header),
					}, nil
				})
			},
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					CountryCode:   "RU",
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "95.10.10.10"},
			},
			wantHit:   true,
			wantScore: 10,
		},
		{
			name: "новый IP из другой страны (полный вес)",
			setup: func() *NetworkRule {
				return newMockRule(func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(`{"countryCode":"DE"}`)),
						Header:     make(http.Header),
					}, nil
				})
			},
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					CountryCode:   "RU",
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "8.8.8.8"},
			},
			wantHit:   true,
			wantScore: 20,
		},
		{
			name: "ошибка geo-API трактуется как UNKNOWN (полный вес)",
			setup: func() *NetworkRule {
				return newMockRule(func(req *http.Request) (*http.Response, error) {
					return nil, errors.New("network error")
				})
			},
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					CountryCode:   "RU",
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "8.8.4.4"},
			},
			wantHit:   true,
			wantScore: 20,
		},
		{
			name: "использование кэша без вызова HTTP",
			setup: func() *NetworkRule {
				r := newMockRule(func(req *http.Request) (*http.Response, error) {
					t.Fatal("HTTP-клиент не должен вызываться при попадании в кэш")
					return nil, nil
				})
				r.cache.Add("77.88.55.66", "RU")
				return r
			},
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					CountryCode:   "RU",
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "77.88.55.66"},
			},
			wantHit:   true,
			wantScore: 10,
		},
		{
			name:  "правило выключено в настройках БД",
			setup: NewNetworkRule,
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					CountryCode:   "RU",
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "8.8.8.8"},
				Settings: map[string]domain.RiskRule{
					"NETWORK_ANOMALY": {
						Code:      "NETWORK_ANOMALY",
						IsEnabled: false,
					},
				},
			},
			wantHit: false,
		},
		{
			name: "кастомный вес из настроек БД",
			setup: func() *NetworkRule {
				r := newMockRule(func(req *http.Request) (*http.Response, error) {
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       io.NopCloser(strings.NewReader(`{"countryCode":"US"}`)),
						Header:     make(http.Header),
					}, nil
				})
				return r
			},
			ctx: &domain.AnalysisContext{
				Profile: &domain.RiskProfile{
					Exists:        true,
					PaymentsCount: 5,
					CountryCode:   "RU",
					KnownNetworks: []string{"185.15.20.10"},
				},
				Payment: domain.PaymentCreatedEvent{IPAddress: "1.1.1.1"},
				Settings: map[string]domain.RiskRule{
					"NETWORK_ANOMALY": {
						Code:      "NETWORK_ANOMALY",
						IsEnabled: true,
						Weight:    30,
					},
				},
			},
			wantHit:   true,
			wantScore: 30,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := tc.setup()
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
			if res.RuleCode != "NETWORK_ANOMALY" {
				t.Errorf("ожидался RuleCode=NETWORK_ANOMALY, получено %q", res.RuleCode)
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
