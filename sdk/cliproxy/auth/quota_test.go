package auth

import (
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v6/internal/config"
)

func TestCalculateRemainingPercent(t *testing.T) {
	tests := []struct {
		name     string
		account  *Auth
		expected float64
	}{
		{
			name:     "nil account returns 100",
			account:  nil,
			expected: 100.0,
		},
		{
			name: "zero total returns 100 (unlimited quota)",
			account: &Auth{
				Quota: QuotaState{
					Total:     0,
					Remaining: 5000,
				},
			},
			expected: 100.0,
		},
		{
			name: "negative remaining returns 0",
			account: &Auth{
				Quota: QuotaState{
					Total:     10000,
					Remaining: -100,
				},
			},
			expected: 0.0,
		},
		{
			name: "normal case 50% remaining",
			account: &Auth{
				Quota: QuotaState{
					Total:     10000,
					Remaining: 5000,
				},
			},
			expected: 50.0,
		},
		{
			name: "normal case 10% remaining",
			account: &Auth{
				Quota: QuotaState{
					Total:     10000,
					Remaining: 1000,
				},
			},
			expected: 10.0,
		},
		{
			name: "normal case 8.5% remaining",
			account: &Auth{
				Quota: QuotaState{
					Total:     10000,
					Remaining: 850,
				},
			},
			expected: 8.5,
		},
		{
			name: "100% remaining",
			account: &Auth{
				Quota: QuotaState{
					Total:     10000,
					Remaining: 10000,
				},
			},
			expected: 100.0,
		},
		{
			name: "0% remaining",
			account: &Auth{
				Quota: QuotaState{
					Total:     10000,
					Remaining: 0,
				},
			},
			expected: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CalculateRemainingPercent(tt.account)
			if result != tt.expected {
				t.Errorf("CalculateRemainingPercent() = %.2f, expected %.2f", result, tt.expected)
			}
		})
	}
}

func TestFilterAvailableAccounts(t *testing.T) {
	// Create test accounts with different quota levels
	createAccount := func(id, provider string, remainingPercent float64) *Auth {
		total := int64(10000)
		remaining := int64(float64(total) * remainingPercent / 100.0)
		return &Auth{
			ID:       id,
			Provider: provider,
			Label:    "Test " + id,
			Quota: QuotaState{
				Total:       total,
				Remaining:   remaining,
				LastUpdated: time.Now(),
			},
		}
	}

	tests := []struct {
		name              string
		accounts          []*Auth
		cfg               config.QuotaCheck
		expectedCount     int
		expectedIDs       []string
		expectAllFiltered bool
	}{
		{
			name: "disabled quota check returns all accounts",
			accounts: []*Auth{
				createAccount("acc1", "claude", 50),
				createAccount("acc2", "codex", 5),
			},
			cfg: config.QuotaCheck{
				Enabled:             false,
				MinRemainingPercent: 10,
			},
			expectedCount:     2,
			expectedIDs:       []string{"acc1", "acc2"},
			expectAllFiltered: false,
		},
		{
			name: "zero threshold returns all accounts",
			accounts: []*Auth{
				createAccount("acc1", "claude", 50),
				createAccount("acc2", "codex", 5),
			},
			cfg: config.QuotaCheck{
				Enabled:             true,
				MinRemainingPercent: 0,
			},
			expectedCount:     2,
			expectedIDs:       []string{"acc1", "acc2"},
			expectAllFiltered: false,
		},
		{
			name: "filter accounts below 10% threshold",
			accounts: []*Auth{
				createAccount("acc1", "claude", 50),
				createAccount("acc2", "codex", 8),
				createAccount("acc3", "gemini-cli", 15),
			},
			cfg: config.QuotaCheck{
				Enabled:             true,
				MinRemainingPercent: 10,
			},
			expectedCount:     2,
			expectedIDs:       []string{"acc1", "acc3"},
			expectAllFiltered: false,
		},
		{
			name: "all accounts filtered when below threshold",
			accounts: []*Auth{
				createAccount("acc1", "claude", 5),
				createAccount("acc2", "codex", 8),
				createAccount("acc3", "gemini-cli", 3),
			},
			cfg: config.QuotaCheck{
				Enabled:             true,
				MinRemainingPercent: 10,
			},
			expectedCount:     0,
			expectedIDs:       []string{},
			expectAllFiltered: true,
		},
		{
			name: "accounts with unlimited quota (total=0) always pass",
			accounts: []*Auth{
				createAccount("acc1", "claude", 5),
				{
					ID:       "acc2",
					Provider: "codex",
					Quota: QuotaState{
						Total:     0, // unlimited
						Remaining: 0,
					},
				},
			},
			cfg: config.QuotaCheck{
				Enabled:             true,
				MinRemainingPercent: 10,
			},
			expectedCount:     1,
			expectedIDs:       []string{"acc2"},
			expectAllFiltered: false,
		},
		{
			name: "filter only included providers",
			accounts: []*Auth{
				createAccount("acc1", "claude", 50),
				createAccount("acc2", "codex", 5),      // below threshold
				createAccount("acc3", "gemini-cli", 5), // below threshold but not in include list
			},
			cfg: config.QuotaCheck{
				Enabled:             true,
				MinRemainingPercent: 10,
				IncludeProviders:    []string{"claude", "codex"},
			},
			expectedCount:     2,
			expectedIDs:       []string{"acc1", "acc3"},
			expectAllFiltered: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := FilterAvailableAccounts(tt.accounts, tt.cfg)

			// Check count
			if len(result) != tt.expectedCount {
				t.Errorf("FilterAvailableAccounts() returned %d accounts, expected %d", len(result), tt.expectedCount)
			}

			// Check IDs if not expecting all filtered
			if !tt.expectAllFiltered && len(tt.expectedIDs) > 0 {
				resultIDs := make(map[string]bool)
				for _, acc := range result {
					resultIDs[acc.ID] = true
				}
				for _, expectedID := range tt.expectedIDs {
					if !resultIDs[expectedID] {
						t.Errorf("Expected account %s in result, but not found", expectedID)
					}
				}
			}
		})
	}
}

func BenchmarkFilterAvailableAccounts(b *testing.B) {
	// Create 10 test accounts
	accounts := make([]*Auth, 10)
	for i := 0; i < 10; i++ {
		total := int64(10000)
		remaining := int64(5000) // 50% remaining
		accounts[i] = &Auth{
			ID:       "account" + string(rune(i)),
			Provider: "claude",
			Quota: QuotaState{
				Total:     total,
				Remaining: remaining,
			},
		}
	}

	cfg := config.QuotaCheck{
		Enabled:             true,
		MinRemainingPercent: 10,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = FilterAvailableAccounts(accounts, cfg)
	}
}
