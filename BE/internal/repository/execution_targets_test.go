package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/stretchr/testify/require"
)

func TestLocalManagerAndPlacementIgnoreOtherTarget(t *testing.T) {
	f := newMachineShareFixture(t)
	remote := uuid.New()
	f.exec(t, "INSERT INTO execution_targets(id,kind,name) VALUES($1,'remote','other')", remote)
	machine := uuid.New()
	f.exec(t, `INSERT INTO dev_machines(id,workspace_id,created_by_user_id,routing_key,name,execution_target_id,
 status,desired_status,machine_size,cpu_millis,memory_mb,disk_gb,agent_terminal)
 VALUES($1,$2,$3,'remotetestmachine','other host',$4,'running','running','small',1000,2048,20,true)`, machine, f.workspaceID, f.userID, remote)
	task := f.preparingTask(t)
	placed, err := f.repo.ReserveMachine(f.ctx, task, uuid.New())
	require.NoError(t, err)
	require.Equal(t, task.ReservedMachineID, placed.MachineID)
	// An assigned task keeps its machine identity while its target cannot execute here.
	f.exec(t, "UPDATE agent_tasks SET machine_id=$2 WHERE id=$1", task.ID, machine)
	_, err = f.repo.ReserveMachine(f.ctx, task, uuid.New())
	require.ErrorIs(t, err, ErrAgentTaskConflict)
	var affinity uuid.UUID
	require.NoError(t, f.db.Get(&affinity, "SELECT machine_id FROM agent_tasks WHERE id=$1", task.ID))
	require.Equal(t, machine, affinity)
	local := f.runningMachine(t, "1 hour")
	got, err := f.repository.GetMachineInternal(f.ctx, machine)
	require.NoError(t, err)
	require.Nil(t, got, "Docker observations cannot adopt a foreign machine")
	host := HostCapacity{CPUMillis: 1000, MemoryMB: 2048, CPUOvercommit: 1}
	foreign := &domain.DevMachine{ID: machine, Status: "running", Generation: 1, CPUMillis: 1000, MemoryMB: 2048}
	require.ErrorIs(t, f.repository.ReserveMachineCapacity(f.ctx, foreign, host), ErrStaleAdmission)
	got, err = f.repository.GetMachineInternal(f.ctx, local)
	require.NoError(t, err)
	require.Equal(t, domain.LocalExecutionTargetID, got.ExecutionTargetID.String())
	got.CPUMillis, host.CPUMillis = 1500, 1500
	require.NoError(t, f.repository.ReserveMachineCapacity(f.ctx, got, host), "remote allocations do not consume local capacity")
	checkList := func(machines []domain.DevMachine, err error) {
		t.Helper()
		require.NoError(t, err)
		require.Len(t, machines, 1)
		require.Equal(t, local, machines[0].ID)
	}
	checkList(f.repository.ListRuntimeMachines(f.ctx, 1, 0))
	checkList(f.repository.ListSamplingMachines(f.ctx, 10, 0))
	checkList(f.repository.ListPortScanMachines(f.ctx, 10))
	for _, id := range []uuid.UUID{machine, local} {
		f.exec(t, `INSERT INTO dev_machine_agent_runs(workspace_id,machine_id,provider_id,mode,prompt,command_argv,max_runtime_seconds,status,started_at)
            VALUES($1,$2,'codex','autonomous','fixture','[]',60,'running',now()-interval '5 minutes')`, f.workspaceID, id)
		f.exec(t, `UPDATE dev_machines SET temporary_conversation_id=$2,temporary_expires_at=now()-interval '1 hour' WHERE id=$1`, id, f.chat)
	}
	timedOut, err := f.repository.ListTimedOutAgentRuns(f.ctx, 10)
	require.NoError(t, err)
	require.Len(t, timedOut, 1)
	require.Equal(t, local, timedOut[0].MachineID)
	checkList(f.repository.ListExpiredTemporaryMachines(f.ctx, time.Now(), 10))

	unassigned := uuid.New()
	f.exec(t, `INSERT INTO dev_machines(id,workspace_id,routing_key,name,execution_target_id,status,machine_size,cpu_millis,memory_mb,disk_gb)
        VALUES($1,$2,'unassignedmachine','awaiting placement',NULL,'queued','small',1000,2048,20)`, unassigned, f.workspaceID)
	for _, id := range []uuid.UUID{machine, unassigned, local} {
		f.exec(t, "INSERT INTO dev_machine_operations(machine_id,workspace_id,action,generation,idempotency_key) VALUES($1,$2,'teardown',1,'delete')", id, f.workspaceID)
	}
	ops, err := f.repository.LeaseOperations(f.ctx, "local-manager", 1, time.Minute)
	require.NoError(t, err)
	require.Len(t, ops, 1)
	require.Equal(t, local, ops[0].MachineID)
	ops, err = f.repository.LeaseOperations(f.ctx, "local-manager", 1, time.Minute)
	require.NoError(t, err)
	require.Empty(t, ops)
	f.exec(t, "UPDATE dev_machines SET delete_requested_at=now() WHERE id=$1", machine)
	deletes, err := f.repository.ListPermanentDeleteRequests(f.ctx, 10)
	require.NoError(t, err)
	require.Empty(t, deletes)
}

// Two independent callers try to spend the last slot while both machines
// are still queued. A new repository after handover sees the winner's claim.
func TestTargetAdmissionSurvivesConcurrentManagersAndRestart(t *testing.T) {
	f := newMachineShareFixture(t)
	a := f.insertMachine(t, "queued", "running")
	b := f.insertMachine(t, "queued", "running")
	host := HostCapacity{CPUMillis: 1000, MemoryMB: 2048, CPUOvercommit: 1}
	reserve := func(id uuid.UUID) error {
		machine, err := f.repository.GetMachineInternal(f.ctx, id)
		if err != nil {
			return err
		}
		return NewDevMachineRepository(f.db).ReserveMachineCapacity(f.ctx, machine, host)
	}
	// Hold the serialization row until both independent DB transactions have
	// reached it, rather than relying on goroutine scheduling for overlap.
	blocker, err := f.db.Beginx()
	require.NoError(t, err)
	defer blocker.Rollback()
	_, err = blocker.Exec("SELECT id FROM execution_targets WHERE kind='local' FOR NO KEY UPDATE")
	require.NoError(t, err)
	start := make(chan struct{})
	type result struct {
		id  uuid.UUID
		err error
	}
	results := make(chan result, 2)
	for _, id := range []uuid.UUID{a, b} {
		go func() { <-start; results <- result{id, reserve(id)} }()
	}
	close(start)
	require.Eventually(t, func() bool {
		var waiting int
		err := f.db.Get(&waiting, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()
            AND cardinality(pg_blocking_pids(pid))>0`)
		return err == nil && waiting == 2
	}, 10*time.Second, 10*time.Millisecond, "both admissions must be in flight")
	require.NoError(t, blocker.Commit())
	first, second := <-results, <-results
	if first.err != nil {
		first, second = second, first
	}
	require.NoError(t, first.err)
	var wait *CapacityWaitError
	require.ErrorAs(t, second.err, &wait)
	require.NoError(t, reserve(first.id), "retry counts the same machine once")
	require.ErrorAs(t, reserve(second.id), &wait)
	for _, status := range []domain.DevMachineStatus{"running", "paused", "stopping", "failed"} {
		_, err := f.repository.SetMachineStateForOperation(f.ctx, first.id, 1, false, status, nil, nil, nil, nil)
		require.NoError(t, err)
		require.ErrorAs(t, reserve(second.id), &wait, "must retain capacity through %s", status)
	}
	_, err = f.repository.SetMachineStateForOperation(f.ctx, first.id, 1, false, "stopped", nil, nil, nil, nil)
	require.NoError(t, err)
	require.NoError(t, reserve(second.id))
}

func TestTargetAdmissionDetectsSupersededMachine(t *testing.T) {
	f := newMachineShareFixture(t)
	host := HostCapacity{CPUMillis: 1000, MemoryMB: 2048, CPUOvercommit: 1}
	for _, change := range []string{"generation=generation+1", "status='stopping'"} {
		id := f.insertMachine(t, "queued", "running")
		machine, err := f.repository.GetMachineInternal(f.ctx, id)
		require.NoError(t, err)
		f.exec(t, "UPDATE dev_machines SET "+change+" WHERE id=$1", id)
		err = f.repository.ReserveMachineCapacity(f.ctx, machine, host)
		require.ErrorIs(t, err, ErrStaleAdmission)
		current, err := f.repository.GetMachineInternal(f.ctx, id)
		require.NoError(t, err)
		require.False(t, current.HasCapacityReservation())
	}
}

func TestExpiredMachineWithStrandedCapacityIsReconciled(t *testing.T) {
	f := newMachineShareFixture(t)
	id := f.insertMachine(t, "expired", "running")
	f.exec(t, "UPDATE dev_machines SET reserved_memory_mb=memory_mb WHERE id=$1", id)
	machines, err := f.repository.ListRuntimeMachines(f.ctx, 10, 0)
	require.NoError(t, err)
	require.Len(t, machines, 1)
	require.Equal(t, id, machines[0].ID)
}

func TestFailedMachineRecoveryOwnsItsReservationAcrossManagerHandover(t *testing.T) {
	f := newMachineShareFixture(t)
	id := f.insertMachine(t, "failed", "running")
	f.exec(t, "UPDATE dev_machines SET reserved_memory_mb=memory_mb WHERE id=$1", id)
	failed, err := f.repository.GetMachineInternal(f.ctx, id)
	require.NoError(t, err)
	require.NoError(t, f.repository.QueueFailedMachineRecovery(f.ctx, failed))
	other := NewDevMachineRepository(f.db)
	require.NoError(t, other.QueueFailedMachineRecovery(f.ctx, failed))
	ops, err := other.LeaseOperations(f.ctx, "recovery", 2, time.Minute)
	require.NoError(t, err)
	require.Len(t, ops, 1)
	require.Equal(t, domain.DevMachineOpStart, ops[0].Action)
	require.Equal(t, failed.Generation, ops[0].Generation)
	// An idle-Docker observation made before the lease cannot release its claim.
	require.NoError(t, f.repository.ReleaseMachineReservation(f.ctx, failed))
	current, err := f.repository.GetMachineInternal(f.ctx, id)
	require.NoError(t, err)
	require.True(t, current.HasCapacityReservation())
	_, err = other.FailOperation(f.ctx, ops[0].ID, "recovery", "start_failed", "image unavailable", false)
	require.NoError(t, err)
	require.NoError(t, f.repository.ReleaseMachineReservation(f.ctx, current))
	// A new failure can be retried, but an observed stop supersedes the retry.
	current, err = other.GetMachineInternal(f.ctx, id)
	require.NoError(t, err)
	require.NoError(t, other.QueueFailedMachineRecovery(f.ctx, current))
	ops, err = other.LeaseOperations(f.ctx, "recovery", 1, time.Minute)
	require.NoError(t, err)
	require.Len(t, ops, 1)
	require.NoError(t, other.CompleteOperation(f.ctx, ops[0].ID, "recovery"))
	f.exec(t, "UPDATE dev_machines SET generation=generation+1,desired_status='stopped' WHERE id=$1", id)
	require.NoError(t, other.QueueFailedMachineRecovery(f.ctx, current))
	ops, err = other.LeaseOperations(f.ctx, "recovery", 1, time.Minute)
	require.NoError(t, err)
	require.Empty(t, ops)
}

func TestReleaseMachineReservationPreservesLifecycleAndAdmitsWaitingMachine(t *testing.T) {
	for _, status := range []domain.DevMachineStatus{"failed", "expired", "stopped"} {
		t.Run(string(status), func(t *testing.T) {
			f := newMachineShareFixture(t)
			id := f.insertMachine(t, status, status)
			f.exec(t, `UPDATE dev_machines SET reserved_cpu_millis=cpu_millis,reserved_memory_mb=memory_mb,
				stopped_at=now()-interval '2 days',last_error_message='original reason' WHERE id=$1`, id)
			waiting, err := f.repository.GetMachineInternal(f.ctx, f.insertMachine(t, "queued", "running"))
			require.NoError(t, err)
			host := HostCapacity{CPUMillis: 1000, MemoryMB: 2048, CPUOvercommit: 1}
			var wait *CapacityWaitError
			require.ErrorAs(t, f.repository.ReserveMachineCapacity(f.ctx, waiting, host), &wait)
			before, err := f.repository.GetMachineInternal(f.ctx, id)
			require.NoError(t, err)
			stale := *before
			stale.Generation--
			require.NoError(t, f.repository.ReleaseMachineReservation(f.ctx, &stale))
			require.ErrorAs(t, f.repository.ReserveMachineCapacity(f.ctx, waiting, host), &wait)
			if status == domain.DevMachineStatusFailed {
				volume := "discovered-workspace"
				before.WorkspaceVolumeName = &volume
			}
			require.NoError(t, f.repository.ReleaseMachineReservation(f.ctx, before))
			after, err := f.repository.GetMachineInternal(f.ctx, id)
			require.NoError(t, err)
			require.False(t, after.HasCapacityReservation())
			require.Equal(t, before.StoppedAt, after.StoppedAt)
			require.Equal(t, before.LastErrorMessage, after.LastErrorMessage)
			require.Equal(t, before.WorkspaceVolumeName, after.WorkspaceVolumeName)
			require.Equal(t, before.Status, after.Status)
			require.NoError(t, f.repository.ReserveMachineCapacity(f.ctx, waiting, host))
		})
	}
}

func TestTargetCapacityDuringLiveResize(t *testing.T) {
	f := newMachineShareFixture(t)
	paused := f.insertMachine(t, "paused", "paused")
	queued := f.insertMachine(t, "queued", "running")
	host := HostCapacity{CPUMillis: 8000, MemoryMB: 8192, CPUOvercommit: 2}
	f.exec(t, `UPDATE execution_targets SET reserved_memory_mb=4096, max_cpu_millis=4000 WHERE kind='local'`)
	load := func(id uuid.UUID) *domain.DevMachine {
		t.Helper()
		machine, err := f.repository.GetMachineInternal(f.ctx, id)
		require.NoError(t, err)
		require.NotNil(t, machine)
		return machine
	}
	resize := func(cpu, memory int) error {
		t.Helper()
		f.exec(t, "UPDATE dev_machines SET pending_cpu_millis=$2,pending_memory_mb=$3,pending_disk_gb=20 WHERE id=$1", paused, cpu, memory)
		machine := load(paused)
		machine.CPUMillis, machine.MemoryMB = cpu, memory
		return f.repository.ReserveMachineCapacity(f.ctx, machine, host)
	}
	var wait *CapacityWaitError
	require.ErrorAs(t, resize(4001, 2048), &wait)
	require.Contains(t, wait.Message, "CPU")
	require.ErrorAs(t, resize(2000, 4097), &wait)
	require.Contains(t, wait.Message, "memory")
	require.NoError(t, resize(4000, 4096), "only the increase is reserved on a live machine")
	require.ErrorAs(t, f.repository.ReserveMachineCapacity(f.ctx, load(queued), host), &wait)
	require.NoError(t, f.repository.FinishResize(f.ctx, paused, false, nil))
	require.ErrorAs(t, f.repository.ReserveMachineCapacity(f.ctx, load(queued), host), &wait, "ambiguous Docker outcome retains the high-water mark")
	require.NoError(t, resize(4000, 4096), "retry reuses reservation")
	require.NoError(t, f.repository.RestoreResizeCapacity(f.ctx, load(paused)))
	require.NoError(t, f.repository.FinishResize(f.ctx, paused, false, nil))
	require.NoError(t, f.repository.ReserveMachineCapacity(f.ctx, load(queued), host), "confirmed restoration releases only the increase")
	f.exec(t, `UPDATE execution_targets SET max_memory_mb=2500 WHERE kind='local'`)
	require.NoError(t, resize(500, 400), "a shrink fits even when the target is above its new ceiling")
	require.NoError(t, f.repository.FinishResize(f.ctx, paused, true, nil))
	got := load(paused)
	require.Equal(t, 500, got.ReservedCPUMillis)
	require.Equal(t, 400, got.ReservedMemoryMB)
}
