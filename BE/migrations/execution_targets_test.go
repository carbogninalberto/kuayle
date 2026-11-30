package migrations_test

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"github.com/golang-migrate/migrate/v4"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestExecutionTargetsMigration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	admin, err := sql.Open("pgx", url)
	require.NoError(t, err)
	defer admin.Close()
	name := "execution_targets_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE DATABASE " + name)
	require.NoError(t, err)
	defer admin.Exec("DROP DATABASE " + name + " WITH (FORCE)")
	url = databaseURLWithName(t, url, name)
	m, err := migrate.New("file://.", url)
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(217))
	db, err := sql.Open("pgx", url)
	require.NoError(t, err)
	defer db.Close()
	f := insertBaseMigrationFixture(t, db)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(query, args...)
		require.NoError(t, err)
	}
	scalar := func(query string, args ...any) string {
		t.Helper()
		var s string
		require.NoError(t, db.QueryRow(query, args...).Scan(&s))
		return s
	}
	exec(`INSERT INTO dev_machines(workspace_id,created_by_user_id,routing_key,name,status,desired_status,
   machine_size,cpu_millis,memory_mb,disk_gb,workspace_volume_name,repository_affinity_id,generation,delete_requested_at)
   SELECT $1,$2,substr(md5(s::text),1,20),s::text,s,'running','small',1000,2048,20,'vol-'||s,$3,9,
   CASE WHEN s='destroyed' THEN now() END FROM unnest(enum_range(NULL::dev_machine_status)) s`, f.workspaceA, f.userA, f.repositoryA)
	exec(`INSERT INTO dev_machine_volumes(machine_id,volume_type,runtime_name,mount_path,size_limit_bytes)
        SELECT id,'workspace',workspace_volume_name,'/workspace',20000000000 FROM dev_machines`)
	exec(`INSERT INTO dev_machine_services(workspace_id,machine_id,service_key,service_type,container_name,image_ref,internal_host,internal_port)
        SELECT workspace_id,id,'terminal','terminal',routing_key||'-terminal','installed',routing_key||'-terminal',7681 FROM dev_machines`)
	exec(`INSERT INTO dev_machine_operations(machine_id,workspace_id,action,generation,idempotency_key)
   SELECT id,workspace_id,'spawn',generation,'fixture' FROM dev_machines WHERE status='queued'`)
	exec(`INSERT INTO agent_tasks(workspace_id,creator_id,team_id,issue_id,request_id,prompt,provider,machine_id)
   SELECT workspace_id,$1,$2,$3,gen_random_uuid(),'Existing task','codex',id FROM dev_machines WHERE status='destroyed'`, f.userA, f.teamA, f.issueA)
	// Compare complete pre-upgrade rows, including the original timestamps and IDs.
	const snapshot = `SELECT jsonb_build_array(
   (SELECT jsonb_agg(to_jsonb(m) - ARRAY['execution_target_id','reserved_cpu_millis','reserved_memory_mb'] ORDER BY id) FROM dev_machines m),
   (SELECT jsonb_agg(to_jsonb(v) ORDER BY id) FROM dev_machine_volumes v),
   (SELECT jsonb_agg(to_jsonb(s) ORDER BY id) FROM dev_machine_services s),
   (SELECT jsonb_agg(to_jsonb(o) ORDER BY id) FROM dev_machine_operations o),
   (SELECT jsonb_agg(to_jsonb(t) ORDER BY id) FROM agent_tasks t))::text`
	before := scalar(snapshot)
	require.NoError(t, m.Migrate(218))
	local := scalar("SELECT id FROM execution_targets WHERE kind='local'")
	require.Equal(t, "0", scalar("SELECT count(*) FROM dev_machines WHERE execution_target_id IS DISTINCT FROM $1", local))
	require.Equal(t, before, scalar(snapshot))
	remote := uuid.New()
	exec("INSERT INTO execution_targets(id,kind,name) VALUES($1,'remote','synthetic')", remote)
	for _, stmt := range []string{
		"UPDATE dev_machines SET execution_target_id=NULL WHERE status='queued'",
		"UPDATE dev_machines SET execution_target_id='" + remote.String() + "'",
		"INSERT INTO execution_targets(kind,name) VALUES('local','second local')",
		"DELETE FROM execution_targets WHERE kind='local'",
		"UPDATE execution_targets SET id=gen_random_uuid(),kind='remote' WHERE kind='local'",
		"TRUNCATE execution_targets CASCADE",
	} {
		_, err = db.Exec(stmt)
		require.Error(t, err, stmt)
	}
	id := scalar(`INSERT INTO dev_machines(workspace_id,routing_key,name,status,machine_size,cpu_millis,memory_mb,disk_gb,execution_target_id)
 VALUES($1,'awaitingplacement','unassigned','queued','small',1000,2048,20,NULL) RETURNING id`, f.workspaceA)
	_, err = db.Exec("UPDATE dev_machines SET status='spawning' WHERE id=$1", id)
	require.Error(t, err)
	exec("UPDATE dev_machines SET execution_target_id=$2 WHERE id=$1", id, remote)
	_, err = db.Exec("DELETE FROM execution_targets WHERE id=$1", remote)
	require.Error(t, err)
	require.Error(t, m.Steps(-1), "downgrade must refuse remote assignments")
	require.NoError(t, m.Force(218))
	exec("DELETE FROM dev_machines WHERE id=$1", id)
	require.NoError(t, m.Steps(-1))
	require.Equal(t, before, scalar(snapshot))
	require.NoError(t, m.Steps(1))
	require.Equal(t, local, scalar("SELECT id FROM execution_targets WHERE kind='local'"))
}
