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

func TestAgentExecutionMigration(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	admin, err := sql.Open("pgx", url)
	require.NoError(t, err)
	defer admin.Close()
	name := "agent_execution_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = admin.Exec("CREATE DATABASE " + name)
	require.NoError(t, err)
	defer admin.Exec("DROP DATABASE " + name + " WITH (FORCE)")
	url = databaseURLWithName(t, url, name)
	m, err := migrate.New("file://.", url)
	require.NoError(t, err)
	defer m.Close()
	require.NoError(t, m.Migrate(216))
	db, err := sql.Open("pgx", url)
	require.NoError(t, err)
	defer db.Close()
	f := insertBaseMigrationFixture(t, db)
	var machine, run uuid.UUID
	require.NoError(t, db.QueryRow("INSERT INTO dev_machines(workspace_id,created_by_user_id,routing_key,name,machine_size,cpu_millis,memory_mb,disk_gb) VALUES($1,$2,'agentexec00000001','test','small',1000,2048,20) RETURNING id", f.workspaceA, f.userA).Scan(&machine))
	require.NoError(t, db.QueryRow("INSERT INTO dev_machine_agent_runs(workspace_id,machine_id,requested_by_user_id,provider_id,mode,prompt,command_argv,max_runtime_seconds) VALUES($1,$2,$3,'codex','autonomous','test','[]',60) RETURNING id", f.workspaceA, machine, f.userA).Scan(&run))
	_, err = db.Exec("INSERT INTO dev_machine_agent_providers(machine_id,provider_id,display_name,image_ref) VALUES($1,'codex','Codex','fixture')", machine)
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO dev_machine_services(workspace_id,machine_id,service_type,service_key,container_name,image_ref,internal_host,internal_port) VALUES($1,$2,'terminal','terminal','terminal','old:dev','terminal',7681)", f.workspaceA, machine)
	require.NoError(t, err)
	require.NoError(t, m.Migrate(217))
	var capable bool
	var image string
	require.NoError(t, db.QueryRow("SELECT m.agent_terminal,s.image_ref FROM dev_machines m JOIN dev_machine_services s ON s.machine_id=m.id WHERE m.id=$1", machine).Scan(&capable, &image))
	require.True(t, capable)
	require.Empty(t, image)
	var execution string
	require.NoError(t, db.QueryRow("SELECT execution FROM dev_machine_agent_runs WHERE id=$1", run).Scan(&execution))
	require.Equal(t, "container", execution)
	_, err = db.Exec("UPDATE dev_machine_agent_runs SET execution='machine' WHERE id=$1", run)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE dev_machine_agent_runs SET execution='unknown' WHERE id=$1", run)
	require.Error(t, err)
	require.NoError(t, m.Steps(-1))
	requireMigrationVersion(t, m, 216)
	require.NoError(t, db.QueryRow("SELECT image_ref FROM dev_machine_services WHERE machine_id=$1", machine).Scan(&image))
	require.Equal(t, "old:dev", image)
	_, err = db.Exec("SELECT execution FROM dev_machine_agent_runs")
	require.ErrorContains(t, err, "does not exist")
}
