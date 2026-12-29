-- NULL belongs exclusively to the operator's account-level provider.
ALTER TABLE sso_login_states ALTER COLUMN workspace_id DROP NOT NULL;
ALTER TABLE user_identities ALTER COLUMN workspace_id DROP NOT NULL;
CREATE UNIQUE INDEX user_identities_instance_subject
    ON user_identities (issuer, subject) WHERE workspace_id IS NULL;
