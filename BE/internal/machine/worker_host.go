package machine

import (
	"context"
	"errors"
	"os"

	"github.com/containerd/errdefs"
	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/moby/moby/client"
	"golang.org/x/sys/unix"
)

// WorkerMarker resides in Docker's own volume metadata. Repointing the
// socket at a new data root cannot reuse an enrolled executor's identity.
func (r *DockerRuntime) WorkerMarker(ctx context.Context, bootstrap bool, fingerprint string) (uuid.UUID, error) {
	const name = "kuayle-worker-identity-v1"
	info, err := r.client.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if errdefs.IsNotFound(err) && bootstrap {
		_, err = r.client.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Driver: "local", Labels: map[string]string{"com.kuayle.worker-marker": uuid.NewString(), "com.kuayle.worker-key": fingerprint}})
		if err != nil {
			return uuid.Nil, err
		}
		info, err = r.client.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	}
	if err != nil {
		return uuid.Nil, err
	}
	if info.Volume.Driver != "local" || info.Volume.Labels["com.kuayle.worker-key"] != fingerprint {
		return uuid.Nil, errors.New("Docker root is enrolled with another worker key")
	}
	return uuid.Parse(info.Volume.Labels["com.kuayle.worker-marker"])
}

func (r *DockerRuntime) verifyWorkerStart(ctx context.Context, m *domain.DevMachine, svcs []domain.DevMachineService) error {
	if err := r.Ping(ctx); err != nil {
		return err
	}
	if m.ExecutionTargetID == nil || m.ExecutionTargetID.String() == domain.LocalExecutionTargetID {
		return errors.New("remote machine assignment required")
	}
	if m.WorkspaceVolumeName != nil || m.StartedAt != nil {
		inspect, err := r.Inspect(ctx, m, svcs)
		if err != nil {
			return err
		}
		if !inspect.VolumeExists {
			return ErrWorkerVolumeMissing
		}
	}
	if monitoredDiskQuotaMode(r.config.DiskQuotaMode) {
		usage, err := r.HostDiskUsage(ctx)
		if err != nil {
			return err
		}
		if usage.TotalBytes <= 0 || usage.FreeBytes < int64(r.config.HostDiskMinFreeGB)<<30 || float64(usage.FreeBytes)*100/float64(usage.TotalBytes) < float64(r.config.HostDiskMinFreePercent) {
			return errors.New("worker data filesystem below disk floor")
		}
	}
	return nil
}

// LockWorkerRoot serializes executors even when they use different identity
// directories. The lock lives on the marker volume inode and releases on exit.
func (r *DockerRuntime) LockWorkerRoot(ctx context.Context) (func(), error) {
	info, err := r.client.VolumeInspect(ctx, "kuayle-worker-identity-v1", client.VolumeInspectOptions{})
	if err != nil {
		return nil, err
	}
	dir, err := os.Open(info.Volume.Mountpoint)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		dir.Close()
		return nil, errors.New("another executor owns this Docker root")
	}
	return func() { dir.Close() }, nil
}

// WorkerPolicy contains workload restrictions that must follow an operation to
// its daemon. Connection settings, identity, storage paths and disk policy are
// host-local and never part of the control message.
type WorkerPolicy struct {
	EgressAllowlist, EgressDenylist                            string
	ComposeImages                                              []string
	SeccompProfile, AppArmorProfile                            string
	DockerRuntime, DockerSeccompProfile, DockerAppArmorProfile string
	PullImages                                                 bool
}

func (r *DockerRuntime) WorkerPolicy() WorkerPolicy {
	c := r.config
	return WorkerPolicy{EgressAllowlist: c.EgressAllowlist, EgressDenylist: c.EgressDenylist,
		ComposeImages: c.ComposeImages, SeccompProfile: c.SeccompProfile, AppArmorProfile: c.AppArmorProfile,
		DockerRuntime: c.DockerRuntime, DockerSeccompProfile: c.DockerSeccompProfile, DockerAppArmorProfile: c.DockerAppArmorProfile, PullImages: c.PullImages}
}

func (r *DockerRuntime) WithWorkerPolicy(p WorkerPolicy) *DockerRuntime {
	c := r.config
	c.EgressAllowlist, c.EgressDenylist = p.EgressAllowlist, p.EgressDenylist
	c.ComposeImages, c.PullImages = p.ComposeImages, p.PullImages
	c.SeccompProfile, c.AppArmorProfile = p.SeccompProfile, p.AppArmorProfile
	c.DockerRuntime, c.DockerSeccompProfile, c.DockerAppArmorProfile = p.DockerRuntime, p.DockerSeccompProfile, p.DockerAppArmorProfile
	return &DockerRuntime{client: r.client, config: c, statfs: r.statfs}
}

// Existing local volumes can predate target labels. Worker inventory must
// match the complete machine identity before adoption or destructive cleanup.
func (r *DockerRuntime) resourceOwned(labels map[string]string, m *domain.DevMachine) bool {
	if !r.config.Worker {
		return ownedByMachine(labels, m.ID)
	}
	if m.ExecutionTargetID == nil || m.ExecutionTargetID.String() == domain.LocalExecutionTargetID {
		return false
	}
	for key, value := range machineLabels(m) {
		if labels[key] != value {
			return false
		}
	}
	return true
}

func (r *DockerRuntime) verifyWorkerServices(ctx context.Context, m *domain.DevMachine, services []domain.DevMachineService) error {
	for _, s := range services {
		if s.ContainerID == nil || *s.ContainerID == "" {
			continue
		}
		c, err := r.client.ContainerInspect(ctx, *s.ContainerID, client.ContainerInspectOptions{})
		if errdefs.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		if c.Container.Config == nil || !r.resourceOwned(c.Container.Config.Labels, m) || c.Container.Config.Labels["com.kuayle.service"] != s.ServiceType {
			return errors.New("worker service ownership mismatch")
		}
	}
	return nil
}
