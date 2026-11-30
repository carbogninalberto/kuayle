package machine

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
)

// WorkerRuntime is the entire executor authority. Only the coordinator invokes
// these methods. The reverse channel handles only per-command observer events.
//
//go:generate go run ./workergen
type WorkerRuntime interface {
	Runtime
	agentFileRuntime
	machineJournalRuntime
	notebookOutboxRuntime
	pinRuntime
	runTmpRuntime
	liveInboxRuntime
	outboxRuntime
	outboxAckRuntime
	worktreeRuntime
	closingRuntime
	attachmentStager
	agentImageIdentity
}

var _ WorkerRuntime = (*DockerRuntime)(nil)
var _ WorkerRuntime = (*RemoteRuntime)(nil)

type RemoteRuntime struct {
	Call func(context.Context, string, []any, []any, *AgentObserver) error
}

// Internal-only run inputs are explicitly selected. In particular the
// encrypted snapshot and manager-only output redaction set never travel.
type workerRun struct {
	*domain.DevMachineAgentRun
	Profile       json.RawMessage
	NativeSession *string
	ReadOnly      bool
	Suffix        string
}
type workerCommand struct {
	*domain.CommandRun
	Timeout int
}

func WorkerArguments(args []any) ([]byte, error) {
	wire := make([]any, len(args))
	for i, arg := range args {
		wire[i] = arg
		switch v := arg.(type) {
		case *domain.DevMachineAgentRun:
			if v != nil {
				wire[i] = workerRun{v, v.ProfileFiles, v.NativeSessionID, v.WorktreeReadOnly, v.ContainerSuffix}
			}
		case *domain.CommandRun:
			if v != nil {
				wire[i] = workerCommand{v, v.TimeoutSeconds}
			}
		case *domain.AssistantToolRunExecution:
			if v != nil {
				copy := *v
				copy.EncryptedOutputSecrets = nil
				wire[i] = copy
			}
		}
	}
	return json.Marshal(wire)
}
func decodeWorkerArgs(raw []json.RawMessage, dest ...any) error {
	if len(raw) != len(dest) {
		return errors.New("incorrect runtime argument count")
	}
	for i, d := range dest {
		switch p := d.(type) {
		case **domain.DevMachineAgentRun:
			var v workerRun
			if err := json.Unmarshal(raw[i], &v); err != nil {
				return err
			}
			*p = v.DevMachineAgentRun
			if *p != nil {
				(*p).ProfileFiles = v.Profile
				(*p).NativeSessionID = v.NativeSession
				(*p).WorktreeReadOnly = v.ReadOnly
				(*p).ContainerSuffix = v.Suffix
			}
		case **domain.CommandRun:
			var v workerCommand
			if err := json.Unmarshal(raw[i], &v); err != nil {
				return err
			}
			*p = v.CommandRun
			if *p != nil {
				(*p).TimeoutSeconds = v.Timeout
			}
		default:
			if err := json.Unmarshal(raw[i], d); err != nil {
				return err
			}
		}
	}
	return nil
}

var ErrWorkerDisconnected = errors.New("worker disconnected during execution")
var ErrWorkerAmbiguous = errors.New("worker command outcome requires operator resolution")

func lostWorkerGrant(err error) bool {
	return errors.Is(err, ErrWorkerDisconnected) || errors.Is(err, repository.ErrWorkerFence)
}

// ExecuteRemoteLease uses the same operation state machine as local execution.
// The caller supplies an operation-bound store and an authenticated Runtime.
// Host-wide reconciliation and retention stay on the local manager's loop.
func (m *Manager) ExecuteRemoteLease(ctx context.Context, op domain.DevMachineOperation, store ManagerStore, rt Runtime, quota DiskQuotaConfig) {
	remote := NewManager(store, rt, m.agents, m.github, m.encryptionKey, m.githubKey, *op.LeaseOwner, quota)
	remote.activeRuns = m.activeRuns
	remote.capacity = m.capacity
	remote.images = m.images
	remote.attachmentFiles = m.attachmentFiles
	remote.agentGitIdentity = m.agentGitIdentity
	remote.frontendURL = m.frontendURL
	remote.machineDomain = m.machineDomain
	remote.operationSlots <- struct{}{}
	remote.operations.Add(1)
	if quota.monitored() && (op.Action == domain.DevMachineOpStart || op.Action == domain.DevMachineOpSpawn) {
		remote.reconcileHostDiskFloor(ctx)
	}
	remote.processLeasedOperation(ctx, op)
}

var ErrWorkerVolumeMissing = errors.New("previously provisioned worker volume missing")
