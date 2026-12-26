ALTER TABLE agent_automations ALTER COLUMN team_id DROP NOT NULL;
ALTER TABLE agent_automations ADD COLUMN IF NOT EXISTS status_category text NOT NULL DEFAULT ''
 CHECK (status_category IN ('', 'backlog', 'unstarted', 'started'));
ALTER TABLE agent_automations DROP CONSTRAINT IF EXISTS agent_automations_check;
ALTER TABLE agent_automations DROP CONSTRAINT IF EXISTS agent_automations_filter_check;
ALTER TABLE agent_automations DROP CONSTRAINT IF EXISTS agent_automations_scope_check;
ALTER TABLE agent_automations ADD CONSTRAINT agent_automations_filter_check
 CHECK (label_id IS NOT NULL OR status_id IS NOT NULL OR status_category <> ''),
 ADD CONSTRAINT agent_automations_scope_check
 CHECK ((team_id IS NOT NULL OR label_id IS NOT NULL)
 AND (status_id IS NULL OR (team_id IS NOT NULL AND status_category = '')));
