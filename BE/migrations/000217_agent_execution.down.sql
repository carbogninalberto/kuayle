-- The previous manager must recreate terminals that already adopted the new
-- sudo and resource settings, even if releases use the same image tag.
UPDATE dev_machine_services s SET image_ref=CASE WHEN s.image_ref=''
    THEN COALESCE(m.labels->>'previous_agent_terminal_image','') ELSE '' END
 FROM dev_machines m WHERE m.agent_terminal AND s.machine_id=m.id AND s.service_type='terminal';
UPDATE dev_machines SET labels=labels-'previous_agent_terminal_image' WHERE labels ? 'previous_agent_terminal_image';
ALTER TABLE dev_machine_agent_runs DROP COLUMN execution;
ALTER TABLE dev_machines DROP COLUMN agent_terminal;
