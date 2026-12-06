-- Refuse to discard workspace rules or silently broaden category filters.
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM agent_automations WHERE team_id IS NULL OR status_category <> '') THEN
  RAISE EXCEPTION 'Remove workspace-wide and status-category automations before downgrading';
 END IF;
END $$;
ALTER TABLE agent_automations DROP CONSTRAINT agent_automations_scope_check;
ALTER TABLE agent_automations DROP CONSTRAINT agent_automations_filter_check;
ALTER TABLE agent_automations DROP COLUMN status_category;
ALTER TABLE agent_automations ALTER COLUMN team_id SET NOT NULL;
ALTER TABLE agent_automations ADD CHECK (label_id IS NOT NULL OR status_id IS NOT NULL);
