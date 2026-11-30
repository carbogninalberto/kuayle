CREATE TABLE execution_target_enrollments (
    target_id uuid PRIMARY KEY REFERENCES execution_targets(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_by uuid REFERENCES users(id) ON DELETE SET NULL
);
CREATE TABLE execution_target_workers (
    target_id uuid PRIMARY KEY REFERENCES execution_targets(id) ON DELETE RESTRICT,
    key_hash bytea UNIQUE NOT NULL CHECK(octet_length(key_hash)=32),
    data_root_marker uuid UNIQUE NOT NULL,
    credential_expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    revoked_by uuid REFERENCES users(id) ON DELETE SET NULL,
    session_epoch bigint NOT NULL DEFAULT 0,
    last_heartbeat timestamptz,
    protocol integer,
    health jsonb
);
ALTER TABLE dev_machine_operations
    ADD COLUMN lease_version bigint NOT NULL DEFAULT 0,
    ADD COLUMN session_epoch bigint NOT NULL DEFAULT 0;
