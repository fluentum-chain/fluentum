package config_test

import (
	"strings"
	"testing"

	"github.com/cometbft/cometbft/config"
)

func TestP2PConfigPQIdentityModeRequiresHybridHandshake(t *testing.T) {
	cases := []struct {
		handshake string
		pq        string
		wantErr   bool
	}{
		{"", "", false},
		{"classical", "classical", false},
		{"hybrid-required", "", false},
		{"hybrid-required", "classical", false},
		{"hybrid-preferred", "pq-identity-preferred", false},
		{"hybrid-required", "pq-identity-preferred", false},
		{"hybrid-preferred", "pq-identity-required", false},
		{"hybrid-required", "pq-identity-required", false},
		{"", "pq-identity-preferred", true},
		{"classical", "pq-identity-preferred", true},
		{"", "pq-identity-required", true},
		{"classical", "pq-identity-required", true},
		{"hybrid-required", "pq-identity-bogus", true},
	}
	for _, tc := range cases {
		cfg := config.TestP2PConfig()
		cfg.Handshake = tc.handshake
		cfg.PQIdentityMode = tc.pq
		err := cfg.ValidateBasic()
		if tc.wantErr && err == nil {
			t.Errorf("handshake=%q pq_identity_mode=%q: expected error, got nil", tc.handshake, tc.pq)
		}
		if !tc.wantErr && err != nil {
			t.Errorf("handshake=%q pq_identity_mode=%q: unexpected error %v", tc.handshake, tc.pq, err)
		}
		if tc.wantErr && err != nil && strings.HasPrefix(tc.pq, "pq-identity-") && tc.pq != "pq-identity-bogus" {
			if !strings.Contains(err.Error(), "hybrid-preferred") || !strings.Contains(err.Error(), "hybrid-required") {
				t.Errorf("error should tell operators to set a hybrid handshake, got %v", err)
			}
		}
	}
}
