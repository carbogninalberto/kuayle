ALTER TABLE dev_machine_agent_runs ADD COLUMN execution text NOT NULL DEFAULT 'container'
    CHECK (execution IN ('container','machine'));

ALTER TABLE dev_machines ADD COLUMN agent_terminal boolean NOT NULL DEFAULT false;
UPDATE dev_machines m SET agent_terminal=true
 WHERE m.temporary_expires_at IS NULL AND m.created_by_user_id IS NOT NULL
   AND (EXISTS (SELECT 1 FROM dev_machine_agent_providers p WHERE p.machine_id=m.id AND p.enabled AND NOT p.is_custom)
        OR EXISTS (SELECT 1 FROM agent_tasks t WHERE t.machine_id=m.id AND t.creator_id=m.created_by_user_id))
   AND NOT EXISTS (SELECT 1 FROM agent_tasks t WHERE t.machine_id=m.id AND t.creator_id IS DISTINCT FROM m.created_by_user_id)
   AND NOT EXISTS (SELECT 1 FROM dev_machine_agent_runs r WHERE r.machine_id=m.id
                   AND r.requested_by_user_id IS DISTINCT FROM m.created_by_user_id);

-- Rebuild pre-upgrade terminals through the idle image updater, including
-- installations which deploy successive images under the same tag. Keep the
-- old image in the machine labels so a rollback can restore pending replacements.
UPDATE dev_machines m SET labels=m.labels || jsonb_build_object('previous_agent_terminal_image',s.image_ref)
 FROM dev_machine_services s WHERE m.agent_terminal AND s.machine_id=m.id AND s.service_type='terminal';
UPDATE dev_machine_services s SET image_ref='' FROM dev_machines m
 WHERE m.agent_terminal AND s.machine_id=m.id AND s.service_type='terminal';
