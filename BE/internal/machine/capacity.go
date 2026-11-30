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
	return m.store.ReserveMachineCapacity(ctx, machine, repository.HostCapacity{
		CPUMillis: host.CPUMillis, MemoryMB: host.MemoryMB,
		ReservedCPUMillis: m.capacity.ReservedCPUMillis, ReservedMemoryMB: m.capacity.ReservedMemoryMB, CPUOvercommit: m.capacity.CPUOvercommit,
	})
}
