package team

import (
	"slices"
	"strings"

	"hobstack/internal/prompt"
	"hobstack/internal/store"
)

// Ephemeral Codex runs need saved chat context instead of a CLI session id.
// Keep the latest 12 delivered chat messages, clipping each to 2000 characters.
func (t *Team) codexHistory(agentID int64) (string, error) {
	msgs, _, err := t.st.ListChat(agentID)
	if err != nil {
		return "", err
	}
	var lines []string
	for i := len(msgs) - 1; i >= 0 && len(lines) < 12; i-- {
		m := msgs[i]
		if m.Kind != store.KindMsg || !m.Delivered || m.TaskID != nil {
			continue
		}
		lines = append(lines, m.Author+": "+prompt.ClipText(m.Text, 2000))
	}
	if len(lines) == 0 {
		return "", nil
	}
	slices.Reverse(lines)
	return "Earlier chat (saved messages, oldest first):\n" + strings.Join(lines, "\n\n"), nil
}
