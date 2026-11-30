CREATE TABLE execution_targets (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind text NOT NULL CHECK (kind IN ('local', 'remote')),
    name text NOT NULL UNIQUE CHECK (btrim(name) <> ''),
    administrative_state text NOT NULL DEFAULT 'active'
        CHECK (administrative_state IN ('active', 'draining', 'disabled', 'retired')),
    labels jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(labels) = 'object'),
    required_capabilities text[] NOT NULL DEFAULT '{}',
    -- NULL inherits the manager's host configuration. Ceilings bound the
    -- final allocation after host reserves and CPU overcommit.
    reserved_cpu_millis integer CHECK (reserved_cpu_millis >= 0),
    reserved_memory_mb integer CHECK (reserved_memory_mb >= 0),
    max_cpu_millis integer CHECK (max_cpu_millis > 0),
    max_memory_mb integer CHECK (max_memory_mb > 0),
    CHECK ((kind = 'local') = (id = '00000000-0000-4000-8000-000000000001'))
);
INSERT INTO execution_targets(id, kind, name) VALUES ('00000000-0000-4000-8000-000000000001', 'local', 'local');

CREATE FUNCTION protect_local_execution_target() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'the local execution target is permanent';
END;
$$;
CREATE TRIGGER keep_local_execution_target BEFORE DELETE OR UPDATE OF kind, id ON execution_targets
    FOR EACH ROW WHEN (OLD.kind = 'local') EXECUTE FUNCTION protect_local_execution_target();
CREATE TRIGGER keep_execution_targets BEFORE TRUNCATE ON execution_targets
    FOR EACH STATEMENT EXECUTE FUNCTION protect_local_execution_target();

-- The constant default also backfills historical rows without rewriting
-- machines or firing the updated_at trigger.
ALTER TABLE dev_machines
    ADD COLUMN execution_target_id uuid DEFAULT '00000000-0000-4000-8000-000000000001'
        REFERENCES execution_targets(id) ON DELETE RESTRICT,
    ADD CHECK (execution_target_id IS NOT NULL OR status = 'queued'),
    ADD COLUMN reserved_cpu_millis integer NOT NULL DEFAULT 0 CHECK (reserved_cpu_millis >= 0),
    ADD COLUMN reserved_memory_mb integer NOT NULL DEFAULT 0 CHECK (reserved_memory_mb >= 0);
CREATE INDEX dev_machines_execution_target_status ON dev_machines(execution_target_id, status);

CREATE FUNCTION keep_machine_execution_target() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'a placed machine cannot change execution target';
END;
$$;
CREATE TRIGGER immutable_machine_execution_target BEFORE UPDATE OF execution_target_id ON dev_machines
    FOR EACH ROW WHEN (OLD.execution_target_id IS NOT NULL AND OLD.execution_target_id IS DISTINCT FROM NEW.execution_target_id)
    EXECUTE FUNCTION keep_machine_execution_target();
