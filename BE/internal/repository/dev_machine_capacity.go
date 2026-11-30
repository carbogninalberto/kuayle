package repository

import (
	"context"
	"database/sql"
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

// RestoreResizeCapacity follows confirmed restoration of the old Docker limits.
// A failed or interrupted restoration leaves the larger reservation in place.
func (r *DevMachineRepository) RestoreResizeCapacity(ctx context.Context, machine *domain.DevMachine) error {
	_, err := r.db.ExecContext(ctx, `UPDATE dev_machines SET reserved_cpu_millis=cpu_millis,reserved_memory_mb=memory_mb
        WHERE id=$1 AND execution_target_id=$4 AND status IN ('running','paused')
        AND pending_cpu_millis=$2 AND pending_memory_mb=$3`, machine.ID, machine.PendingCPUMillis, machine.PendingMemoryMB, r.managerTargetID)
	return err
}
