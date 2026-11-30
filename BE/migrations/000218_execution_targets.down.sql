-- An older manager would execute every machine on the local daemon.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM dev_machines WHERE execution_target_id IS DISTINCT FROM '00000000-0000-4000-8000-000000000001') THEN
        RAISE EXCEPTION 'cannot downgrade with remote or unassigned machines';
    END IF;
END;
$$;
DROP TRIGGER immutable_machine_execution_target ON dev_machines;
DROP FUNCTION keep_machine_execution_target();
ALTER TABLE dev_machines DROP COLUMN reserved_memory_mb, DROP COLUMN reserved_cpu_millis, DROP COLUMN execution_target_id;
DROP TABLE execution_targets;
DROP FUNCTION protect_local_execution_target();
