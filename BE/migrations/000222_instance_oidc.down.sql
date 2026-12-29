DELETE FROM sso_login_states WHERE workspace_id IS NULL;
DELETE FROM user_identities WHERE workspace_id IS NULL;
DROP INDEX user_identities_instance_subject;
ALTER TABLE user_identities ALTER COLUMN workspace_id SET NOT NULL;
ALTER TABLE sso_login_states ALTER COLUMN workspace_id SET NOT NULL;
