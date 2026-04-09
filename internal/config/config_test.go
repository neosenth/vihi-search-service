package config

import "testing"

func TestValidateRequiresRateLimitPrefixWhenEnabled(t *testing.T) {
	cfg := &Config{}
	cfg.Service.RateLimitEnabled = true
	cfg.Service.RateLimitKeyPrefix = ""
	cfg.Service.SearchRateLimitRPM = 60
	cfg.Service.SearchRateLimitBurst = 20
	cfg.Service.AutocompleteRateLimitRPM = 120
	cfg.Service.AutocompleteRateLimitBurst = 30

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for missing rate-limit key prefix")
	}
}

func TestValidateRejectsInvalidRateLimitBudgets(t *testing.T) {
	cfg := &Config{}
	cfg.Service.RateLimitEnabled = true
	cfg.Service.RateLimitKeyPrefix = "search-service:rate-limit"
	cfg.Service.SearchRateLimitRPM = 0
	cfg.Service.SearchRateLimitBurst = 20
	cfg.Service.AutocompleteRateLimitRPM = 120
	cfg.Service.AutocompleteRateLimitBurst = 30

	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error for invalid search rate-limit budget")
	}
}
