package repository

import (
	"context"
	"crypto/sha256"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWorkerIdentityAndOperationFence(t *testing.T) {
	f := newMachineShareFixture(t)
	ctx := f.ctx
	workers := NewWorkerRepository(f.db)
	token := sha256.Sum256([]byte("single use"))
	target, err := workers.Create(ctx, "worker", token[:], f.userID)
	require.NoError(t, err)
	expired := sha256.Sum256([]byte("expired"))
	expiredID, err := workers.Create(ctx, "expired", expired[:], f.userID)
	require.NoError(t, err)
	f.exec(t, "UPDATE execution_target_enrollments SET expires_at=now() WHERE target_id=$1", expiredID)
	key := sha256.Sum256([]byte("public key"))
	marker := uuid.New()
	until := time.Now().Add(time.Hour)
	_, err = workers.Enroll(ctx, expired[:], key[:], marker, until)
	require.Error(t, err)
	unenrolled, err := workers.List(ctx)
	require.NoError(t, err)
	require.Len(t, unenrolled, 2)
	id, err := workers.Enroll(ctx, token[:], key[:], marker, until)
	require.NoError(t, err)
	require.Equal(t, target, id)
	_, err = workers.Enroll(ctx, token[:], key[:], marker, until)
	require.Error(t, err)
	_, err = workers.Connect(ctx, target, key[:], uuid.New(), 1)
	require.Error(t, err)
	epoch, err := workers.Connect(ctx, target, key[:], marker, 1)
	require.NoError(t, err)
	local := f.runningMachine(t, "1 hour")
	remote := uuid.New()
	f.exec(t, `INSERT INTO dev_machines(id,workspace_id,routing_key,name,execution_target_id,status,machine_size,cpu_millis,memory_mb,disk_gb)
 VALUES($1,$2,'remoteworker','worker machine',$3,'queued','small',1000,2048,20)`, remote, f.workspaceID, target)
	for _, m := range []uuid.UUID{local, remote} {
		f.exec(t, "INSERT INTO dev_machine_operations(machine_id,workspace_id,action,generation,idempotency_key) VALUES($1,$2,'spawn',1,'start')", m, f.workspaceID)
	}
	ops, err := workers.Lease(ctx, target, epoch, 1)
	require.NoError(t, err)
	require.Len(t, ops, 1)
	op := ops[0]
	require.Equal(t, remote, op.MachineID)
	grant := WorkerGrant{Target: target, Epoch: epoch, Operation: op.ID, Machine: remote, Version: op.LeaseVersion}
	check := func(g WorkerGrant) error { return workers.WithGrant(ctx, g, func(time.Time) error { return nil }) }
	require.NoError(t, check(grant))
	f.exec(t, "UPDATE dev_machines SET created_by_user_id=$1,sudo_enabled=true WHERE id=$2", f.userID, remote)
	f.exec(t, "INSERT INTO dev_machine_workspace_policies(workspace_id,enabled,allow_sudo) VALUES($1,true,false) ON CONFLICT(workspace_id) DO UPDATE SET enabled=true,allow_sudo=false", f.workspaceID)
	delivered := false
	send := func(time.Time) error { delivered = true; return nil }
	require.ErrorIs(t, workers.WithHandoff(ctx, grant, "Spawn", send), ErrWorkerFence)
	require.False(t, delivered)
	f.exec(t, "UPDATE dev_machine_workspace_policies SET allow_sudo=true WHERE workspace_id=$1", f.workspaceID)
	require.NoError(t, workers.WithHandoff(ctx, grant, "Spawn", send))
	require.True(t, delivered)
	f.exec(t, "UPDATE dev_machine_operations SET lease_expires_at=now() WHERE id=$1", op.ID)
	require.Error(t, check(grant))
	f.exec(t, "UPDATE dev_machine_operations SET lease_expires_at=now()+interval '2 minutes' WHERE id=$1", op.ID)
	wrongTarget := grant
	wrongTarget.Target = expiredID
	require.Error(t, check(wrongTarget))
	foreign := grant
	foreign.Machine = local
	require.Error(t, check(foreign))
	stale := grant
	stale.Version--
	require.Error(t, check(stale))
	delivered = false
	require.ErrorIs(t, workers.WithHandoff(ctx, stale, "Spawn", send), ErrWorkerFence)
	require.False(t, delivered)
	command := uuid.New()
	recovery, err := workers.AcceptCommand(ctx, grant, "Spawn", command)
	require.NoError(t, err)
	require.False(t, recovery)
	recovery, err = workers.AcceptCommand(ctx, grant, "Spawn", uuid.New())
	require.NoError(t, err)
	require.True(t, recovery)
	require.ErrorIs(t, workers.ReleaseCommand(ctx, stale, "Spawn", command), ErrWorkerFence)
	require.ErrorIs(t, workers.ReleaseCommand(ctx, grant, "Spawn", uuid.New()), ErrWorkerFence)
	require.NoError(t, workers.ReleaseCommand(ctx, grant, "Spawn", command))
	recovery, err = workers.AcceptCommand(ctx, grant, "Spawn", uuid.New())
	require.NoError(t, err)
	require.False(t, recovery)
	scoped, closeStore, err := workers.OperationStore(ctx, grant)
	require.NoError(t, err)
	defer closeStore()
	got, err := scoped.GetMachineInternal(ctx, local)
	require.NoError(t, err)
	require.Nil(t, got)
	require.Error(t, scoped.SetMachineState(ctx, local, "destroyed", nil, nil, nil, nil))
	epoch2, err := workers.Connect(ctx, target, key[:], marker, 1)
	require.NoError(t, err)
	require.Greater(t, epoch2, epoch)
	require.Error(t, check(grant))
	require.Error(t, scoped.SetMachineState(context.Background(), remote, "running", nil, nil, nil, nil))
	var state string
	require.NoError(t, f.db.Get(&state, "SELECT status FROM dev_machines WHERE id=$1", remote))
	require.Equal(t, "queued", state)
	require.Error(t, workers.Heartbeat(ctx, target, epoch, []byte(`{}`)))
	f.exec(t, "UPDATE execution_target_workers SET last_heartbeat=now()-interval '46 seconds' WHERE target_id=$1", target)
	require.Error(t, workers.Heartbeat(ctx, target, epoch2, []byte(`{}`)))
	health, err := workers.List(ctx)
	require.NoError(t, err)
	for _, row := range health {
		require.False(t, row.Online)
	}
	f.exec(t, "UPDATE execution_target_workers SET credential_expires_at=now() WHERE target_id=$1", target)
	_, err = workers.Connect(ctx, target, key[:], marker, 1)
	require.Error(t, err)
	require.Error(t, workers.Renew(ctx, target, key[:], until))
	f.exec(t, "UPDATE execution_target_workers SET credential_expires_at=now()+interval '1 hour' WHERE target_id=$1", target)
	require.NoError(t, workers.Revoke(ctx, target, f.userID))
	_, err = workers.Connect(ctx, target, key[:], marker, 1)
	require.Error(t, err)
	require.Error(t, workers.Renew(ctx, target, key[:], until))
}
