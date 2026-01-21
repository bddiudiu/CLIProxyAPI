package auth

import (
	"strings"

	log "github.com/sirupsen/logrus"

	"github.com/router-for-me/CLIProxyAPI/v6/internal/config"
)

// CalculateRemainingPercent calculates the remaining quota percentage for an account.
// It returns a value between 0 and 100 representing the percentage of quota remaining.
//
// Boundary conditions:
//   - If Total is 0 or unset, returns 100.0 (assumes unlimited quota)
//   - If Remaining is negative, returns 0.0 (quota exhausted)
//   - If quota information is unavailable, returns 100.0 (fail-open: assume available)
//
// Formula: (Remaining / Total) * 100
func CalculateRemainingPercent(account *Auth) float64 {
	if account == nil {
		return 100.0
	}

	quota := account.Quota

	// If Total is 0 or unset, assume unlimited quota
	if quota.Total == 0 {
		return 100.0
	}

	// If Remaining is negative, quota is exhausted
	remaining := float64(quota.Remaining)
	if remaining < 0 {
		remaining = 0.0
	}

	// Calculate percentage: (remaining / total) * 100
	total := float64(quota.Total)
	percent := (remaining / total) * 100.0

	// Clamp to valid range [0, 100]
	if percent < 0 {
		return 0.0
	}
	if percent > 100 {
		return 100.0
	}

	return percent
}

// FilterAvailableAccounts filters accounts based on remaining quota percentage.
// It returns accounts with sufficient quota according to the configured threshold.
//
// Behavior:
//   - If quota checking is disabled (Enabled=false) or threshold is 0, returns all accounts unchanged
//   - For each account, calculates remaining quota percentage using CalculateRemainingPercent
//   - Accounts below the threshold are excluded and a debug log entry is created
//   - Preserves the original order of accounts in the returned slice
//
// Boundary conditions:
//   - If filtered result is empty, returns empty slice (caller handles fallback strategy)
//   - If an account's provider is not in IncludeProviders list, it is kept without quota checking
//   - If quota information is unavailable for an account, it is kept (fail-open behavior)
func FilterAvailableAccounts(accounts []*Auth, cfg config.QuotaCheck) []*Auth {
	// Early return if quota checking is disabled or threshold is zero
	if !cfg.Enabled || cfg.MinRemainingPercent == 0 {
		return accounts
	}

	// Build provider inclusion map for O(1) lookup
	includeAll := len(cfg.IncludeProviders) == 0
	providerMap := make(map[string]struct{}, len(cfg.IncludeProviders))
	for _, provider := range cfg.IncludeProviders {
		p := strings.ToLower(strings.TrimSpace(provider))
		if p != "" {
			providerMap[p] = struct{}{}
		}
	}

	available := make([]*Auth, 0, len(accounts))
	for _, account := range accounts {
		if account == nil {
			continue
		}

		// Check if quota checking applies to this provider
		accountProvider := strings.ToLower(strings.TrimSpace(account.Provider))
		if !includeAll {
			if _, ok := providerMap[accountProvider]; !ok {
				// Provider not in include list, skip quota check
				available = append(available, account)
				continue
			}
		}

		// Calculate remaining quota percentage
		percent := CalculateRemainingPercent(account)

		// Filter based on threshold
		if percent >= cfg.MinRemainingPercent {
			available = append(available, account)
		} else {
			// Log debug message for filtered accounts
			accountInfo := account.ID
			if account.Label != "" {
				accountInfo = account.Label
			}
			log.Debugf("Quota filter: account %s (provider=%s) quota %.2f%% below threshold %.2f%%, excluding",
				accountInfo, accountProvider, percent, cfg.MinRemainingPercent)
		}
	}

	return available
}
