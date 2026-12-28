package models

import "testing"

func TestValidForProvider(t *testing.T) {
	for _, tc := range []struct {
		provider, model, effort string
		valid                   bool
	}{
		{"", "sonnet", "max", true}, {"claude", "haiku", "", true},
		{"", "gpt-test", "", false}, {"codex", "gpt-test", "high", true},
		{"codex", "", "", true}, {"codex", "gpt-test", "max", false},
		{"unknown", "sonnet", "", false},
	} {
		if got := ValidForProvider(tc.provider, tc.model) && ValidEffortForProvider(tc.provider, tc.effort); got != tc.valid {
			t.Errorf("%+v: got %v", tc, got)
		}
	}
}
