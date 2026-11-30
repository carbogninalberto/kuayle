DO $$ BEGIN
    IF EXISTS (SELECT FROM dev_machines m JOIN execution_targets t ON t.id=m.execution_target_id WHERE t.kind='remote') THEN
        RAISE EXCEPTION 'cannot remove worker fencing with assigned remote machines';
    END IF;
END $$;
ALTER TABLE dev_machine_operations DROP COLUMN lease_version, DROP COLUMN session_epoch;
DROP TABLE execution_target_workers, execution_target_enrollments;
