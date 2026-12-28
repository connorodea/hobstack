-- Older agents continue to use Claude. Codex is an explicit per-agent choice.
ALTER TABLE agents ADD COLUMN provider TEXT NOT NULL DEFAULT '' CHECK (provider IN ('', 'claude', 'codex'));
