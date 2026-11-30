package worker

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/agent"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/repository"
	cryptoutil "github.com/kuayle/kuayle-backend/pkg/crypto"
	"github.com/stretchr/testify/require"
	"nhooyr.io/websocket"
)

func TestWorkerDockerLifecycle(t *testing.T) {
	if os.Getenv("KUAYLE_DOCKER_INTEGRATION") != "1" {
		t.Skip("requires Docker integration images and PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	db, err := repository.Open(os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	defer db.Close()
	user, ws, machineID := uuid.New(), uuid.New(), uuid.New()
	routing := strings.ReplaceAll(machineID.String(), "-", "")[:20]
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO users(id,email,name,password_hash) VALUES($1,$2,'worker test','hash')", user, user.String()+"@example.invalid")
	defer db.Exec("DELETE FROM users WHERE id=$1", user)
	exec("INSERT INTO workspaces(id,name,slug,owner_id) VALUES($1,'worker',$2,$3)", ws, ws.String(), user)
	defer db.Exec("DELETE FROM workspaces WHERE id=$1", ws)
	exec("INSERT INTO workspace_members(workspace_id,user_id,role) VALUES($1,$2,'owner') ON CONFLICT DO NOTHING", ws, user)
	exec("INSERT INTO dev_machine_workspace_policies(workspace_id,enabled,allow_sudo) VALUES($1,true,true) ON CONFLICT(workspace_id) DO UPDATE SET enabled=true,allow_sudo=true", ws)
	repo := repository.NewWorkerRepository(db)
	tokenBytes := make([]byte, 32)
	rand.Read(tokenBytes)
	token := base64.RawURLEncoding.EncodeToString(tokenBytes)
	hash := sha256.Sum256([]byte(token))
	target, err := repo.Create(ctx, routing, hash[:], user)
	require.NoError(t, err)
	defer func() {
		db.Exec("DELETE FROM dev_machines WHERE id=$1", machineID)
		db.Exec("DELETE FROM execution_target_workers WHERE target_id=$1", target)
		db.Exec("DELETE FROM execution_targets WHERE id=$1", target)
	}()
	image := os.Getenv("KUAYLE_TEST_HEADLESS_IMAGE")
	if image == "" {
		image = "kuayle/dev-machine-headless:0.1.0"
	}
	rt, err := machine.NewDockerRuntime(machine.DockerConfig{Worker: true, DiskQuotaMode: os.Getenv("KUAYLE_TEST_DISK_QUOTA_MODE"), HostDiskPath: "/var/lib/docker"})
	require.NoError(t, err)
	manager := machine.NewManager(nil, nil, agent.NewRegistry(agent.NewOpenCodeProvider(image)), nil, bytes.Repeat([]byte{1}, 32), nil, "test")
	manager.SetCapacity(machine.CapacityConfig{CPUOvercommit: 1})
	manager.SetImages(machine.MachineImages{Headless: image, Egress: "kuayle/dev-machine-egress:0.1.0"})
	ca, err := NewAuthority(bytes.Repeat([]byte{1}, 32))
	require.NoError(t, err)
	control := NewServer(repo, ca, manager, rt.WorkerPolicy())
	srv := httptest.NewUnstartedServer(control.Handler())
	srv.TLS = ca.TLSConfig()
	srv.StartTLS()
	defer srv.Close()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	require.NoError(t, err)
	marker := uuid.New()
	body, _ := json.Marshal(enrollment{csr, token, marker})
	post := func() *http.Response {
		res, err := srv.Client().Post(srv.URL+"/worker/v1/enroll", "application/json", bytes.NewReader(body))
		require.NoError(t, err)
		return res
	}
	resp := post()
	require.Equal(t, 200, resp.StatusCode)
	var cred credential
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&cred))
	resp.Body.Close()
	replay := post()
	replay.Body.Close()
	require.Equal(t, 403, replay.StatusCode)
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.Certificates = []tls.Certificate{{Certificate: [][]byte{cred.Certificate}, PrivateKey: key}}
	client := &http.Client{Transport: tr}
	unauthenticated, err := srv.Client().Post(srv.URL+"/worker/v1/renew", "application/json", nil)
	require.NoError(t, err)
	unauthenticated.Body.Close()
	require.Equal(t, http.StatusForbidden, unauthenticated.StatusCode)
	renew, err := client.Post(srv.URL+"/worker/v1/renew", "application/json", nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, renew.StatusCode)
	var renewed credential
	require.NoError(t, json.NewDecoder(renew.Body).Decode(&renewed))
	renew.Body.Close()
	cert, err := x509.ParseCertificate(renewed.Certificate)
	require.NoError(t, err)
	require.Equal(t, target.String(), cert.Subject.CommonName)
	require.True(t, key.PublicKey.Equal(cert.PublicKey))
	require.NotEqual(t, cred.Certificate, renewed.Certificate)
	lost := &partitionSpawn{WorkerRuntime: rt, executed: make(chan map[string]string, 1)}
	e := Executor{Runtime: lost, Key: key, Target: target, Marker: marker, Journal: Journal{t.TempDir()}, Health: func(ctx context.Context) (Health, error) { return Health{DockerReady: true}, nil }}
	connect := func() (*websocket.Conn, chan error) {
		t.Helper()
		conn, _, err := websocket.Dial(ctx, "wss"+strings.TrimPrefix(srv.URL, "https")+"/worker/v1/session", &websocket.DialOptions{HTTPClient: client, Subprotocols: []string{protocol}})
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() { done <- e.serve(ctx, conn) }()
		return conn, done
	}
	conn, done := connect()
	defer func() {
		cancel()
		conn.CloseNow()
		if done != nil {
			<-done
		}
	}()
	exec(`INSERT INTO dev_machines(id,workspace_id,created_by_user_id,routing_key,name,execution_target_id,status,desired_status,machine_size,cpu_millis,memory_mb,disk_gb,agent_terminal,sudo_enabled,pids_limit)
 VALUES($1,$2,$3,$4,'worker test',$5,'queued','running','small',4000,4096,20,true,true,1024)`, machineID, ws, user, routing, target)
	for _, sv := range []struct {
		name, image string
		port        int
	}{{"egress", "kuayle/dev-machine-egress:0.1.0", 3128}, {"terminal", image, 7681}} {
		exec(`INSERT INTO dev_machine_services(workspace_id,machine_id,service_type,service_key,container_name,image_ref,internal_host,internal_port) VALUES($1,$2,$3,$3,$4,$5,$6,$7)`, ws, machineID, sv.name, "kuayle-"+routing+"-"+sv.name, sv.image, routing+"-"+sv.name, sv.port)
	}
	cleanupMachine := &domain.DevMachine{ID: machineID, ExecutionTargetID: &target, RoutingKey: routing, WorkspaceID: ws}
	defer rt.Teardown(context.Background(), cleanupMachine, nil)
	runOp := func(action string, run *uuid.UUID) {
		t.Helper()
		id := uuid.New()
		// Model an earlier failed attempt that never handed Spawn to the worker.
		priorAttempts, maxAttempts := 0, 1
		if action == "spawn" {
			priorAttempts, maxAttempts = 1, 4
		}
		exec(`INSERT INTO dev_machine_operations(id,machine_id,workspace_id,action,generation,idempotency_key,agent_run_id,max_attempts,attempts) VALUES($1,$2,$3,$4,1,$5,$6,$7,$8)`, id, machineID, ws, action, id.String(), run, maxAttempts, priorAttempts)
		if action == "run_agent" {
			// Cut the link only after the start and first record are durable.
			require.Eventually(t, func() bool {
				var persisted bool
				return db.Get(&persisted, "SELECT EXISTS(SELECT 1 FROM dev_machine_log_chunks WHERE agent_run_id=$1 AND content LIKE '%before-worker-partition%')", run) == nil && persisted
			}, 30*time.Second, 50*time.Millisecond)
			conn.CloseNow()
			<-done
			done = nil
			exec("UPDATE dev_machine_operations SET lease_expires_at=clock_timestamp() WHERE id=$1", id)
			conn, done = connect()
		}
		if action == "spawn" {
			// The next attempt reached the worker but returned an ordinary error.
			// Once it is pending, the coordinator must have released its acceptance.
			require.Eventually(t, func() bool {
				var pending bool
				err := db.Get(&pending, `SELECT status='pending' AND attempts=2 AND NOT EXISTS (
					SELECT FROM worker_command_acceptances WHERE operation_id=$1) FROM dev_machine_operations WHERE id=$1`, id)
				return err == nil && pending
			}, 20*time.Second, 100*time.Millisecond)
			exec("UPDATE dev_machine_operations SET available_at=now() WHERE id=$1", id)
			var first map[string]string
			select {
			case first = <-lost.executed:
			case <-time.After(40 * time.Second):
				t.Fatal("spawn did not reach Docker")
			}
			conn.CloseNow()
			<-done
			done = nil
			// Production uses the two-minute lease. Advance its expiry after the
			// physical effect so this fixture can force the same recovery immediately.
			exec("UPDATE dev_machine_operations SET lease_expires_at=clock_timestamp() WHERE id=$1", id)
			conn, done = connect()
			require.Eventually(t, func() bool {
				var attempts int
				db.Get(&attempts, "SELECT attempts FROM dev_machine_operations WHERE id=$1", id)
				return attempts == priorAttempts+3
			}, 10*time.Second, 50*time.Millisecond)
			defer func() {
				var terminal string
				require.NoError(t, db.Get(&terminal, "SELECT container_id FROM dev_machine_services WHERE machine_id=$1 AND service_key='terminal'", machineID))
				require.Equal(t, first["terminal"], terminal)
			}()
		}
		var state string
		require.Eventually(t, func() bool {
			err := db.Get(&state, "SELECT status FROM dev_machine_operations WHERE id=$1", id)
			return err == nil && (state == "succeeded" || state == "failed" || state == "completed")
		}, 45*time.Second, 100*time.Millisecond, action)
		var reason string
		db.Get(&reason, "SELECT coalesce(error_message,'') FROM dev_machine_operations WHERE id=$1", id)
		require.NotEqual(t, "failed", state, "%s: %s", action, reason)
	}
	runOp("spawn", nil)
	exec("INSERT INTO dev_machine_agent_providers(machine_id,provider_id,display_name,image_ref) VALUES($1,'opencode','fixture',$2)", machineID, image)
	snapshot, err := cryptoutil.Encrypt(`{"version":1,"environment":{"WORKER_PROBE":"operation-private-value"},"redactions":{"WORKER_PROBE":"operation-private-value"}}`, bytes.Repeat([]byte{1}, 32))
	require.NoError(t, err)
	for _, mode := range []string{"machine", "container"} {
		id := uuid.New()
		exec(`INSERT INTO dev_machine_agent_runs(id,workspace_id,machine_id,requested_by_user_id,provider_id,mode,execution,prompt,command_argv,max_runtime_seconds,status,encrypted_output_secrets)
 VALUES($1,$2,$3,$4,'opencode','autonomous',$5,'fixture','["sh","-c","echo before-worker-partition; sleep 4; echo worker-runtime-ready $WORKER_PROBE"]',60,'queued',$6)`, id, ws, machineID, user, mode, snapshot)
		runOp("run_agent", &id)
		var chunks int
		require.NoError(t, db.Get(&chunks, "SELECT count(*) FROM dev_machine_log_chunks WHERE agent_run_id=$1 AND content LIKE '%worker-runtime-ready%'", id))
		require.Equal(t, 1, chunks, fmt.Sprintf("%s output after recovery", mode))
		require.NoError(t, db.Get(&chunks, "SELECT count(*) FROM dev_machine_log_chunks WHERE agent_run_id=$1 AND content LIKE '%before-worker-partition%'", id))
		require.Equal(t, 1, chunks, "the original record must survive replay exactly once")
		var exit int
		require.NoError(t, db.Get(&exit, "SELECT exit_code FROM dev_machine_agent_runs WHERE id=$1", id))
		require.Zero(t, exit, "partition interrupted the physical attempt")
		require.NoError(t, db.Get(&chunks, "SELECT count(*) FROM dev_machine_log_chunks WHERE agent_run_id=$1 AND content LIKE '%operation-private-value%'", id))
		require.Zero(t, chunks)
	}
	// Cancel a manual run through a second real, independently fenced lease.
	manual := uuid.New()
	exec(`INSERT INTO dev_machine_agent_runs(id,workspace_id,machine_id,requested_by_user_id,provider_id,mode,execution,prompt,command_argv,max_runtime_seconds,status,encrypted_output_secrets)
		VALUES($1,$2,$3,$4,'opencode','autonomous','container','fixture','["sh","-c","echo waiting-for-cancel; sleep 60"]',90,'queued',$5)`, manual, ws, machineID, user, snapshot)
	exec(`INSERT INTO dev_machine_operations(machine_id,workspace_id,action,generation,idempotency_key,agent_run_id)
		VALUES($1,$2,'run_agent',1,$3,$4)`, machineID, ws, manual.String(), manual)
	require.Eventually(t, func() bool {
		var running bool
		err := db.Get(&running, "SELECT EXISTS (SELECT FROM dev_machine_log_chunks WHERE agent_run_id=$1 AND content LIKE '%waiting-for-cancel%')", manual)
		return err == nil && running
	}, 30*time.Second, 100*time.Millisecond)
	runOp("cancel_agent", &manual)
	var cancelled bool
	require.NoError(t, db.Get(&cancelled, "SELECT status='cancelled' AND failure_rule='cancelled_by_person' FROM dev_machine_agent_runs WHERE id=$1", manual))
	require.True(t, cancelled)
	exec("UPDATE dev_machine_operations SET lease_expires_at=now() WHERE agent_run_id=$1 AND action='run_agent' AND status='leased'", manual)

	exec("UPDATE dev_machines SET desired_status='stopped' WHERE id=$1", machineID)
	runOp("stop", nil)
	exec("UPDATE dev_machines SET desired_status='destroyed' WHERE id=$1", machineID)
	runOp("teardown", nil)
	var status string
	require.NoError(t, db.Get(&status, "SELECT status FROM dev_machines WHERE id=$1", machineID))
	require.Equal(t, "destroyed", status)
}

// Return one ordinary error, then lose the first successful Docker response.
type partitionSpawn struct {
	machine.WorkerRuntime
	once      sync.Once
	failFirst sync.Once
	executed  chan map[string]string
}

func (p *partitionSpawn) Spawn(ctx context.Context, m *domain.DevMachine, services []domain.DevMachineService, secrets map[string]map[string]string) (string, string, map[string]string, error) {
	fail := false
	p.failFirst.Do(func() { fail = true })
	if fail {
		return "", "", nil, errors.New("temporary image pull failure")
	}
	net, volume, ids, err := p.WorkerRuntime.Spawn(ctx, m, services, secrets)
	if err == nil {
		p.once.Do(func() { p.executed <- ids; <-ctx.Done() })
	}
	return net, volume, ids, err
}
