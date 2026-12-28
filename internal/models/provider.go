package models

import (
	"strings"
	"unicode"
)

// ValidProvider keeps older agents (empty provider) strictly on Claude.
func ValidProvider(provider string) bool {
	return provider == "" || provider == "claude" || provider == "codex"
}

// ValidForProvider leaves the Claude catalog unchanged. Codex model IDs are supplied
// by the user, or left empty to use the model configured in their Codex CLI.
func ValidForProvider(provider, model string) bool {
	switch provider {
	case "", "claude":
		return Valid(model)
	case "codex":
		return len(model) <= 128 && strings.IndexFunc(model, func(r rune) bool {
			return unicode.IsSpace(r) || unicode.IsControl(r)
		}) < 0
	default:
		return false
	}
}

func ValidEffortForProvider(provider, effort string) bool {
	switch provider {
	case "", "claude":
		return ValidEffort(effort)
	case "codex":
		return effort == "" || effort == "low" || effort == "medium" || effort == "high" || effort == "xhigh"
	default:
		return false
	}
}
