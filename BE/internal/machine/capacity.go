package machine

import (
	"context"
	"time"

	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/moby/moby/client"
)

// HostResources is the Docker host's capacity. Zero means unknown.
type HostResources struct {
	CPUMillis int
	MemoryMB  int
}

// CapacityConfig reserves host resources for the operating system and the
// Kuayle control plane, and bounds CPU overcommit. Machine memory is never
// overcommitted because exceeding it risks the host's OOM killer.
type CapacityConfig struct {
	ReservedCPUMillis int
	ReservedMemoryMB  int
	CPUOvercommit     float64
}

const capacityRetryDelay = 30 * time.Second

func (r *DockerRuntime) HostResources(ctx context.Context) (HostResources, error) {
	info, err := r.client.Info(ctx, client.InfoOptions{})
	if err != nil {
		return HostResources{}, err
	}
	return HostResources{CPUMillis: info.Info.NCPU * 1000, MemoryMB: int(info.Info.MemTotal / (1 << 20))}, nil
}

// SetCapacity enables host CPU/memory admission for spawning and starting.
func (m *Manager) SetCapacity(config CapacityConfig) {
	if config.CPUOvercommit < 1 {
		config.CPUOvercommit = 1
	}
	m.capacity = &config
}

// admit records a durable claim on this daemon before starting Docker work.
func (m *Manager) admit(ctx context.Context, machine *domain.DevMachine) error {
	if m.capacity == nil {
		return nil
	}
	host, err := m.runtime.HostResources(ctx)
	if err != nil {
		return err
	}
	if host.CPUMillis <= 0 || host.MemoryMB <= 0 {
		if machine.ExecutionTargetID != nil && machine.ExecutionTargetID.String() != domain.LocalExecutionTargetID {
			return &repository.CapacityWaitError{Message: "Worker host capacity is unavailable"}
		}
		return nil
	}
	return m.store.ReserveMachineCapacity(ctx, machine, repository.HostCapacity{
		CPUMillis: host.CPUMillis, MemoryMB: host.MemoryMB,
		ReservedCPUMillis: m.capacity.ReservedCPUMillis, ReservedMemoryMB: m.capacity.ReservedMemoryMB, CPUOvercommit: m.capacity.CPUOvercommit,
	})
}

// Return idle when reconciliation should leave this failed/expired runtime
// alone for this pass. A pause of missing containers must not create a live
// allocation, even after a previous pass released the reservation.
func (m *Manager) reconcileTerminalReservation(ctx context.Context, machine *domain.DevMachine, services []domain.DevMachineService) (idle bool, err error) {
	if !machine.HasCapacityReservation() && machine.DesiredStatus != domain.DevMachineStatusPaused {
		return false, nil
	}
	live, err := m.runtime.HasLiveMachineContainers(ctx, machine.ID)
	if err != nil || live {
		return false, err
	}
	if !machine.HasCapacityReservation() {
		return true, nil
	}
	// A failed provision may have created storage before recording its name.
	// Keep surviving runtime names so a later delete still goes through teardown.
	observed := *machine
	if machine.WorkspaceVolumeName == nil && machine.DockerNetworkName == nil {
		inspection, err := m.runtime.Inspect(ctx, machine, services)
		if err != nil {
			return true, err
		}
		if inspection.NetworkExists {
			observed.DockerNetworkName = &inspection.NetworkName
		}
		if inspection.VolumeExists {
			observed.WorkspaceVolumeName = &inspection.VolumeName
		}
	}
	return true, m.store.ReleaseMachineReservation(ctx, &observed)
}
