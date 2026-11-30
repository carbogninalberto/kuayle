package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/kuayle/kuayle-backend/internal/domain"
)

// HostCapacity combines the daemon measurement with the manager's defaults.
// A target can override the host reserve and cap the final allocatable limit.
type HostCapacity struct {
	CPUMillis, MemoryMB                 int
	ReservedCPUMillis, ReservedMemoryMB int
	CPUOvercommit                       float64
	MaxCPUMillis, MaxMemoryMB           *int
}

var ErrStaleAdmission = errors.New("machine changed before host admission")

type CapacityWaitError struct{ Message string }

func (e *CapacityWaitError) Error() string { return "host_capacity_wait: " + e.Message }

// CapacityUsage counts each machine once at its larger live or reserved size.
// Own is kept separate so a retry or a live resize needs only its increase.
type CapacityUsage struct {
	OtherCPU, OtherMemory int
	OwnCPU, OwnMemory     int
}

func (h HostCapacity) Check(machine *domain.DevMachine, u CapacityUsage) error {
	if h.CPUMillis <= 0 || h.MemoryMB <= 0 {
		return nil
	}
	memory := max(0, h.MemoryMB-h.ReservedMemoryMB)
	cpu := max(0, int(float64(h.CPUMillis-h.ReservedCPUMillis)*h.CPUOvercommit))
	if h.MaxCPUMillis != nil {
		cpu = min(cpu, *h.MaxCPUMillis)
	}
	if h.MaxMemoryMB != nil {
		memory = min(memory, *h.MaxMemoryMB)
	}
	if machine.MemoryMB > u.OwnMemory && machine.MemoryMB+u.OtherMemory > memory {
		return &CapacityWaitError{fmt.Sprintf("waiting for host memory: this machine needs %d MB and running machines already use %d MB of the %d MB available to machines", machine.MemoryMB, u.OtherMemory, memory)}
	}
	if machine.CPUMillis > u.OwnCPU && machine.CPUMillis+u.OtherCPU > cpu {
		return &CapacityWaitError{fmt.Sprintf("waiting for host CPU: this machine needs %d millicores and running machines already use %d of the %d available to machines", machine.CPUMillis, u.OtherCPU, cpu)}
	}
	return nil
}

const liveAllocationStatus = `status IN ('configuring','spawning','running','paused','stopping')`

// ReserveMachineCapacity commits before Docker is called. Lock the target in
// a separate statement: at READ COMMITTED the subsequent sum then includes
// the previous lock holder's committed reservation. FOR NO KEY UPDATE allows
// concurrent machine creation to take the foreign key's KEY SHARE lock.
func (r *DevMachineRepository) ReserveMachineCapacity(ctx context.Context, machine *domain.DevMachine, host HostCapacity) error {
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(reserved_cpu_millis,$1), COALESCE(reserved_memory_mb,$2),
        max_cpu_millis,max_memory_mb FROM execution_targets WHERE id=$3 FOR NO KEY UPDATE`,
		host.ReservedCPUMillis, host.ReservedMemoryMB, r.managerTargetID).Scan(&host.ReservedCPUMillis, &host.ReservedMemoryMB, &host.MaxCPUMillis, &host.MaxMemoryMB)
	if err != nil {
		return err
	}
	var usage CapacityUsage
	const allocation = `GREATEST(reserved_cpu_millis, CASE WHEN ` + liveAllocationStatus + ` THEN cpu_millis ELSE 0 END),
        GREATEST(reserved_memory_mb, CASE WHEN ` + liveAllocationStatus + ` THEN memory_mb ELSE 0 END)`
	err = tx.QueryRowContext(ctx, `SELECT `+allocation+` FROM dev_machines
        WHERE id=$1 AND execution_target_id=$4 AND generation=$2 AND status=$3 FOR NO KEY UPDATE`,
		machine.ID, machine.Generation, machine.Status, r.managerTargetID).Scan(&usage.OwnCPU, &usage.OwnMemory)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrStaleAdmission
	}
	if err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(sum(cpu),0),COALESCE(sum(memory),0)
        FROM (SELECT `+allocation+` FROM dev_machines WHERE execution_target_id=$2
          AND id<>$1 AND (`+liveAllocationStatus+` OR reserved_cpu_millis>0 OR reserved_memory_mb>0)) AS allocations(cpu,memory)`,
		machine.ID, r.managerTargetID).Scan(&usage.OtherCPU, &usage.OtherMemory)
	if err != nil {
		return err
	}
	if err := host.Check(machine, usage); err != nil {
		return err
	}
	// Keep the larger amount until a shrink has actually reached Docker.
	_, err = tx.ExecContext(ctx, `UPDATE dev_machines SET reserved_cpu_millis=$2,reserved_memory_mb=$3 WHERE id=$1`,
		machine.ID, max(usage.OwnCPU, machine.CPUMillis), max(usage.OwnMemory, machine.MemoryMB))
	if err != nil {
		return err
	}
	return tx.Commit()
}

// ReleaseMachineReservation clears an idle claim observed by reconciliation.
// A new lifecycle request or an active operation owns any subsequent claim.
func (r *DevMachineRepository) ReleaseMachineReservation(ctx context.Context, machine *domain.DevMachine) error {
	set := "reserved_cpu_millis=0,reserved_memory_mb=0"
	args := []any{machine.ID, r.managerTargetID, machine.Generation, machine.Status, machine.DesiredStatus, machine.UpdatedAt}
	if machine.Status != domain.DevMachineStatusStopped && (machine.DockerNetworkName != nil || machine.WorkspaceVolumeName != nil) {
		set += ",docker_network_name=COALESCE(docker_network_name,$7),workspace_volume_name=COALESCE(workspace_volume_name,$8)"
		args = append(args, machine.DockerNetworkName, machine.WorkspaceVolumeName)
	}
	_, err := r.db.ExecContext(ctx, `UPDATE dev_machines SET `+set+`
		WHERE id=$1 AND execution_target_id=$2 AND generation=$3 AND status=$4 AND desired_status=$5 AND updated_at=$6
		AND (status IN ('failed','expired') OR (status='stopped' AND desired_status='stopped'))
		AND (reserved_cpu_millis>0 OR reserved_memory_mb>0)
		AND NOT EXISTS (SELECT 1 FROM dev_machine_operations WHERE machine_id=$1 AND status IN ('pending','leased'))`, args...)
	return err
}

// Retry an already desired start under a lease. Keep the user's generation
// and create at most one recovery operation for this failed state.
func (r *DevMachineRepository) QueueFailedMachineRecovery(ctx context.Context, machine *domain.DevMachine) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO dev_machine_operations
		(machine_id,workspace_id,action,generation,idempotency_key,max_attempts)
		SELECT id,workspace_id,'start',generation,$4,1 FROM dev_machines
		WHERE id=$1 AND execution_target_id=$2 AND generation=$3 AND updated_at=$5 AND status='failed' AND desired_status='running'
		AND delete_requested_at IS NULL AND NOT EXISTS (
			SELECT 1 FROM dev_machine_operations WHERE machine_id=$1 AND status IN ('pending','leased'))
		ON CONFLICT (machine_id,idempotency_key) DO NOTHING`, machine.ID, r.managerTargetID, machine.Generation,
		fmt.Sprintf("runtime-recovery:%d:%d", machine.Generation, machine.UpdatedAt.UnixMicro()), machine.UpdatedAt)
	return err
}

// RestoreResizeCapacity follows confirmed restoration of the old Docker limits.
// A failed or interrupted restoration leaves the larger reservation in place.
func (r *DevMachineRepository) RestoreResizeCapacity(ctx context.Context, machine *domain.DevMachine) error {
	_, err := r.db.ExecContext(ctx, `UPDATE dev_machines SET reserved_cpu_millis=cpu_millis,reserved_memory_mb=memory_mb
        WHERE id=$1 AND execution_target_id=$4 AND status IN ('running','paused')
        AND pending_cpu_millis=$2 AND pending_memory_mb=$3`, machine.ID, machine.PendingCPUMillis, machine.PendingMemoryMB, r.managerTargetID)
	return err
}
