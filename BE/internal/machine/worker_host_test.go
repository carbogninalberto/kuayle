package machine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

func TestWorkerReceivesWorkloadPolicyAndUsesItsOwnDaemon(t *testing.T) {
	coordinator := &DockerRuntime{config: DockerConfig{Host: "unix:///coordinator.sock", HostDiskPath: "/coordinator", GatewayContainerName: "gateway", EgressAllowlist: "example.org", EgressDenylist: "internal.example.org", ComposeImages: []string{"registry.example.org/approved"}, SeccompProfile: "profile", AppArmorProfile: "kuayle", DockerRuntime: "sysbox-runc"}}
	worker := &DockerRuntime{config: DockerConfig{Worker: true, Host: "unix:///worker.sock", HostDiskPath: "/worker", DiskQuotaMode: "monitored"}}
	rt := worker.WithWorkerPolicy(coordinator.WorkerPolicy())
	require.Equal(t, coordinator.WorkerPolicy(), rt.WorkerPolicy())
	require.Equal(t, worker.config.Host, rt.config.Host)
	require.Equal(t, worker.config.HostDiskPath, rt.config.HostDiskPath)
	require.Equal(t, "monitored", rt.config.DiskQuotaMode)
	require.Empty(t, rt.config.GatewayContainerName)
	require.True(t, rt.config.Worker)
}

type workerLostVolume struct{ runtimeFake }

func (*workerLostVolume) Inspect(context.Context, *domain.DevMachine, []domain.DevMachineService) (RuntimeInspection, error) {
	return RuntimeInspection{NetworkExists: true}, nil
}

func TestWorkerReportsMissingProvisionedVolumeBeforeRecovery(t *testing.T) {
	target, volume := uuid.New(), "original-volume"
	m := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), ExecutionTargetID: &target, Status: domain.DevMachineStatusRunning, DesiredStatus: domain.DevMachineStatusRunning, WorkspaceVolumeName: &volume}
	store, rt := &managerStoreFake{machine: m}, &workerLostVolume{}
	manager := NewManager(store, rt, nil, nil, nil, nil, "test")
	manager.reconcileMachine(context.Background(), m, false, time.Now())
	require.Zero(t, rt.spawned)
	require.Equal(t, domain.DevMachineStatusFailed, m.Status)
	require.Equal(t, &volume, m.WorkspaceVolumeName)
}

type workerInventory struct {
	client.APIClient
	network client.NetworkInspectResult
}

func (i workerInventory) NetworkInspect(context.Context, string, client.NetworkInspectOptions) (client.NetworkInspectResult, error) {
	return i.network, nil
}
func (workerInventory) VolumeInspect(context.Context, string, client.VolumeInspectOptions) (client.VolumeInspectResult, error) {
	return client.VolumeInspectResult{}, errors.New("unexpected volume inspection")
}

func TestWorkerRejectsForeignNetworkBeforeAdoption(t *testing.T) {
	target := uuid.New()
	m := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), ExecutionTargetID: &target, RoutingKey: "worker"}
	var inv workerInventory
	inv.network.Network.Internal = true
	inv.network.Network.Labels = machineLabels(m)
	inv.network.Network.Labels["com.kuayle.target-id"] = uuid.NewString()
	rt := DockerRuntime{client: inv, config: DockerConfig{Worker: true}}
	_, err := rt.Inspect(context.Background(), m, nil)
	require.ErrorContains(t, err, "network ownership")
}

type publicationExecFailure struct {
	client.APIClient
	createErr, attachErr error
}

func (f publicationExecFailure) ExecCreate(context.Context, string, client.ExecCreateOptions) (client.ExecCreateResult, error) {
	return client.ExecCreateResult{ID: "publication"}, f.createErr
}
func (f publicationExecFailure) ExecAttach(context.Context, string, client.ExecAttachOptions) (client.ExecAttachResult, error) {
	return client.ExecAttachResult{}, f.attachErr
}

func TestWorkerPublicationFailureAtExecBoundary(t *testing.T) {
	failure := errors.New("Docker unavailable")
	services := []domain.DevMachineService{{ServiceType: "terminal", ContainerID: ptr("terminal")}}
	for _, failed := range []publicationExecFailure{{createErr: failure}, {attachErr: failure}} {
		rt := DockerRuntime{client: failed, config: DockerConfig{Worker: true}}
		_, err := rt.PublishCheckout(t.Context(), nil, services, &domain.DevMachineCheckout{RepositoryFullName: "acme/app"}, PublishRequest{Token: "fixture"})
		require.ErrorIs(t, err, failure)
		require.Equal(t, failed.attachErr != nil, errors.Is(err, ErrWorkerAmbiguous))
	}
}
