package machine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/agent"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
	cryptoutil "github.com/kuayle/kuayle-backend/pkg/crypto"
	githubclient "github.com/kuayle/kuayle-backend/pkg/github"
	log "github.com/sirupsen/logrus"
)

type ManagerStore interface {
	GetManualCheck(context.Context, domain.DevMachineOperation) (*domain.DevMachineAgentRunStep, error)
	StartManualCheck(context.Context, domain.DevMachineOperation, string) error
	CompleteManualCheck(context.Context, domain.DevMachineOperation, int) error
	CreateManualCheckOutput(context.Context, domain.DevMachineOperation, *domain.DevMachineLogChunk) error
	ReserveMachineCapacity(context.Context, *domain.DevMachine, repository.HostCapacity) error
	ReleaseMachineReservation(context.Context, *domain.DevMachine) error
	QueueFailedMachineRecovery(context.Context, *domain.DevMachine) error
	RestoreResizeCapacity(context.Context, *domain.DevMachine) error
	RecordNativeSession(context.Context, uuid.UUID, string) error
	SaveValidationArtifacts(context.Context, domain.DevMachineOperation, []domain.ValidationArtifact) error
	FailManualCheck(context.Context, domain.DevMachineOperation, string) error
	// Custom tool runs (run_tool) re-check the run's authority on every call.
	GetToolRun(context.Context, domain.DevMachineOperation) (*domain.AssistantToolRunExecution, error)
	StartToolRun(context.Context, domain.DevMachineOperation, string) error
	AppendToolRunOutput(context.Context, domain.DevMachineOperation, string, bool) error
	CompleteToolRun(context.Context, domain.DevMachineOperation, int) error
	FailToolRun(context.Context, domain.DevMachineOperation, string) error
	// Assistant command runs (run_command) re-check the run's authority on
	// every call, like tool runs.
	GetCommandRun(context.Context, domain.DevMachineOperation) (*domain.CommandRun, error)
	StartCommandRun(context.Context, domain.DevMachineOperation) error
	AppendCommandRunOutput(context.Context, domain.DevMachineOperation, string, bool) error
	CompleteCommandRun(context.Context, domain.DevMachineOperation, int) error
	FailCommandRun(context.Context, domain.DevMachineOperation, string) error
	AssistantProcessToStart(context.Context, domain.DevMachineOperation) (*domain.AssistantProcess, error)
	MarkAssistantProcessRunning(context.Context, domain.DevMachineOperation) (bool, error)
	AssistantProcessesToCheck(context.Context) ([]domain.AssistantProcess, error)
	FinishAssistantProcess(context.Context, uuid.UUID, string) error
	// MigrationActionSecret returns a migration action's encrypted secret;
	// the manager decrypts it with the instance key when the run starts.
	MigrationActionSecret(ctx context.Context, ws, machine uuid.UUID, name string) (string, error)
	// ListExpiredTemporaryMachines lists temporary machines past their
	// expiry that are not being deleted yet.
	ListExpiredTemporaryMachines(context.Context, time.Time, int) ([]domain.DevMachine, error)
	MachinePorts(context.Context, uuid.UUID) ([]domain.DevMachinePort, error)
	CreatePort(context.Context, *domain.DevMachinePort) error
	DeleteAgentPort(context.Context, uuid.UUID, int) (bool, error)
	SetListeningPorts(context.Context, uuid.UUID, []int, []int) error
	ListPortScanMachines(context.Context, int) ([]domain.DevMachine, error)
	TaskForWorktree(context.Context, uuid.UUID, string) (*uuid.UUID, error)
	QueueTaskResourceCleanup(context.Context, time.Time, int) (int64, error)
	BeginTaskResourceCleanup(context.Context, domain.DevMachineOperation, time.Time) (*domain.DevMachineCheckout, []uuid.UUID, error)
	PreviewTarget(context.Context, uuid.UUID) (*repository.TaskPreviewTarget, error)
	SetTaskPreview(context.Context, uuid.UUID, string, *string, *domain.DevMachinePort) error
	StopTaskPreview(context.Context, uuid.UUID) error
	StopMachinePreviews(context.Context, uuid.UUID) error
	// Environment checks cache what the developer container's probe found;
	// they describe one container and are deleted when it stops.
	GetEnvironmentCheck(context.Context, uuid.UUID) (*domain.DevMachineEnvironmentCheck, error)
	UpsertPackageIndexProbe(context.Context, uuid.UUID, uuid.UUID, string, string, *time.Time) error
	SetPackageIndexRefresh(context.Context, uuid.UUID, string, string, *int, *string) error
	DeleteEnvironmentCheck(context.Context, uuid.UUID) error
	DeferOperation(context.Context, uuid.UUID, string, string, string, time.Duration) error
	HasTaskWaitingForMachine(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	RequeueHostDiskRefusals(context.Context, string) error
	LastPublishedCommit(context.Context, uuid.UUID) (string, error)
	GetPublication(context.Context, domain.DevMachineOperation) (*domain.AgentPublication, error)
	StartPublication(context.Context, domain.DevMachineOperation) error
	CompletePublication(context.Context, domain.DevMachineOperation, domain.AgentPublicationResult) error
	// Worktree scans (scan_worktree) are read-only; their result is stored on
	// the scan row, whose ID is the operation's.
	WorktreeScanForOperation(context.Context, uuid.UUID) (*domain.WorktreeScan, error)
	MachineSecretValues(context.Context, uuid.UUID, uuid.UUID, []byte) ([]string, error)
	CompleteWorktreeScan(context.Context, uuid.UUID, json.RawMessage, *string) error
	LeaseOperations(context.Context, string, int, time.Duration) ([]domain.DevMachineOperation, error)
	RenewOperationLease(context.Context, uuid.UUID, string, time.Duration) error
	CompleteOperation(context.Context, uuid.UUID, string) error
	FailOperation(context.Context, uuid.UUID, string, string, string, bool) (bool, error)
	GetMachineInternal(context.Context, uuid.UUID) (*domain.DevMachine, error)
	GetProvider(context.Context, uuid.UUID, uuid.UUID, string) (*domain.DevMachineAgentProvider, error)
	GetAgentRunInternal(context.Context, uuid.UUID) (*domain.DevMachineAgentRun, error)
	ListServices(context.Context, uuid.UUID, uuid.UUID) ([]domain.DevMachineService, error)
	// DockerAllowed reports the workspace policy's Docker daemon switch.
	DockerAllowed(context.Context, uuid.UUID) (bool, error)
	// SudoAllowed reports the workspace policy's sudo switch.
	SudoAllowed(context.Context, uuid.UUID) (bool, error)
	ListEnvVarsInternal(context.Context, uuid.UUID, *string, string) ([]domain.DevMachineEnvVar, error)
	GetModelServer(context.Context, uuid.UUID, *uuid.UUID) (*domain.AgentModelServer, error)
	GetAgentSignIn(context.Context, uuid.UUID, uuid.UUID, string) (string, error)
	GetAgentSignInToken(context.Context, uuid.UUID, uuid.UUID, string) (string, error)
	// GetPolicy reads the workspace policy's allowed agents for the owner's
	// terminal sign-ins; it returns nil without a policy.
	GetPolicy(context.Context, uuid.UUID) (*domain.DevMachineWorkspacePolicy, error)
	// ListAgentSignIns gives the saved token's expiry, without values.
	ListAgentSignIns(context.Context, uuid.UUID, uuid.UUID) ([]domain.AgentSignIn, error)
	SaveAgentSignIn(context.Context, uuid.UUID, uuid.UUID, string, string) error
	RefreshAgentSignIn(ctx context.Context, workspaceID, userID uuid.UUID, provider, previous, refreshed string) error
	SetMachineState(context.Context, uuid.UUID, domain.DevMachineStatus, *string, *string, *string, *string) error
	SetMachineStateForOperation(context.Context, uuid.UUID, int64, bool, domain.DevMachineStatus, *string, *string, *string, *string) (bool, error)
	UpdateServiceRuntime(context.Context, uuid.UUID, string, string, string, *string) error
	CreateRuntimeService(context.Context, *domain.DevMachineService) error
	MarkAgentRunStarting(context.Context, uuid.UUID) error
	UpdateAgentRunStarted(context.Context, uuid.UUID) error
	SealAgentRunSecrets(context.Context, uuid.UUID, string) (string, error)
	AuthorizeAgentRun(context.Context, uuid.UUID) error
	RecordAgentRunEnvironment(context.Context, uuid.UUID, domain.NullJSON) error
	CompleteAgentRun(context.Context, *domain.DevMachineAgentRun) error
	FailOrphanedAgentRun(context.Context, *domain.DevMachineAgentRun) (bool, error)
	CreateEvent(context.Context, *domain.DevMachineEvent) error
	CreateLogChunk(context.Context, *domain.DevMachineLogChunk) error
	CreateAgentOutput(context.Context, *domain.DevMachineLogChunk, []domain.DevMachineEvent) error
	RevokeMachineAccess(context.Context, uuid.UUID) error
	ListTimedOutAgentRuns(context.Context, int) ([]domain.DevMachineAgentRun, error)
	ListRuntimeMachines(context.Context, int, int) ([]domain.DevMachine, error)
	// ListSamplingMachines lists the running machines whose usage is sampled.
	ListSamplingMachines(ctx context.Context, limit, offset int) ([]domain.DevMachine, error)
	SetDesiredAndEnqueue(context.Context, uuid.UUID, uuid.UUID, domain.DevMachineStatus, *domain.DevMachineOperation) error
	RequestPermanentDelete(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) (*domain.DevMachineOperation, error)
	ListPermanentDeleteRequests(context.Context, int) ([]domain.DevMachine, error)
	PurgePermanentDeleteRequest(context.Context, uuid.UUID, uuid.UUID) error
	CreateResourceSample(context.Context, *domain.DevMachineResourceSample) error
	// PruneExpiredResourceSamples deletes up to limit samples older than before
	// for every machine and returns how many it deleted.
	PruneExpiredResourceSamples(ctx context.Context, before time.Time, limit int) (int, error)
	DeleteResourceSamples(ctx context.Context, machineID uuid.UUID) error
	UpdateVolumeUsage(context.Context, uuid.UUID, int64) error
	CreateGitRef(context.Context, *domain.DevMachineGitRef) error
	GetGitHubInstallationID(context.Context, uuid.UUID, string) (int64, error)
	GetGitHubAppConfig(context.Context, uuid.UUID) (*domain.GitHubAppConfig, error)
	GetCheckoutInternal(context.Context, uuid.UUID) (*domain.DevMachineCheckout, error)
	UpdateCheckoutState(context.Context, uuid.UUID, string, *string) error
	GetTerminalSessionInternal(context.Context, uuid.UUID) (*domain.DevMachineTerminalSession, error)
	CompleteTerminalSessionClose(context.Context, uuid.UUID) error
	FailTerminalSessionClose(context.Context, uuid.UUID) error
	ReconcileOrphanedCheckouts(context.Context, int) (int, error)
	UpsertRuntimeCredential(context.Context, *domain.DevMachineRuntimeCredential) error
	PurgeExpiredRuntimeCredentials(context.Context, time.Time) (int, error)
	PurgeAccessLogs(context.Context, time.Time, int) (int, error)
	// FinishResize applies (or, when applied is false, drops with the reason)
	// the machine's pending size; RecordResourceLimit keeps the latest limit
	// one of its containers hit.
	FinishResize(context.Context, uuid.UUID, bool, *string) error
	EnqueueImageUpdate(context.Context, *domain.DevMachineOperation) (bool, error)
	MachineBusyForImageUpdate(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	ReplaceServiceImage(context.Context, uuid.UUID, string) error
	UpdateProviderImage(context.Context, uuid.UUID, string) error
	RecordResourceLimit(context.Context, uuid.UUID, string, string) error
}

const gatewayAccessLogRetention = 90 * 24 * time.Hour

const gatewayAccessLogPurgeBatch = 1000

// DefaultShutdownDrain is how long a stopping manager lets operations other
// than following agent runs and checks finish (an agent's closing steps, a
// publication, lifecycle work) before it stops them and hands them to the
// next manager.
const DefaultShutdownDrain = 90 * time.Second

// errManagerShutdown hands an operation to the next manager: it never
// counts as a failed attempt.
var errManagerShutdown = errors.New("manager_restart: the machine manager is shutting down; the next manager continues this operation")

type githubAPI interface {
	GetPublicationToken(context.Context, int64, string) (githubclient.PublicationToken, error)
	GetRepositoryInstallationToken(int64, string) (string, time.Time, error)
	CreatePullRequest(string, string, string, string, string, string, string, bool) (*githubclient.PullRequest, error)
	UpdatePullRequestBody(string, string, string, int, string) error
	FindOpenPullRequest(string, string, string, string, string) (*githubclient.PullRequest, error)
	MarkPullRequestReadyForReview(string, string) error
	ConvertPullRequestToDraft(string, string) error
}

type DiskQuotaConfig struct {
	Mode               string
	HostMinFreePercent int
	HostMinFreeGB      int
}

func (c DiskQuotaConfig) monitored() bool {
	return monitoredDiskQuotaMode(c.Mode)
}

type Manager struct {
	store         ManagerStore
	runtime       Runtime
	agents        *agent.Registry
	github        githubAPI
	encryptionKey []byte
	githubKey     []byte
	owner         string
	pollInterval  time.Duration
	// sampleInterval, pruneInterval and sampleRetryDelay pace resource sampling
	// (resource_sampler.go); tests shorten them.
	sampleInterval   time.Duration
	pruneInterval    time.Duration
	sampleRetryDelay time.Duration
	diskQuota        DiskQuotaConfig

	agentGitIdentity GitIdentity
	frontendURL      string
	// attachmentFiles reads task images from storage; nil copies none.
	attachmentFiles attachmentReader

	capacity *CapacityConfig

	operationsCompleted atomic.Uint64
	operationsFailed    atomic.Uint64
	agentRunsCompleted  atomic.Uint64
	lastReconcileUnix   atomic.Int64
	hostDiskFreeBytes   atomic.Int64
	hostDiskTotalBytes  atomic.Int64
	hostDiskWait        atomic.Pointer[hostDiskWaitError]
	hostDiskNotices     *repository.NotificationRepository
	operationSlots      chan struct{}
	operations          sync.WaitGroup
	// detach closes when the manager stops: agent runs then keep running for
	// the next manager to re-adopt.
	detach            chan struct{}
	detachOnce        sync.Once
	shutdownDrain     time.Duration
	activeRunsMu      sync.Mutex
	activeRuns        map[uuid.UUID]map[uuid.UUID]context.CancelFunc
	diskQuotaWarnMu   sync.Mutex
	diskQuotaWarnings map[uuid.UUID]int64

	// machineDomain builds app port URLs for agents; empty omits them.
	machineDomain string
	portScanning  atomic.Bool
	portStateMu   sync.Mutex
	portStates    map[uuid.UUID]publishedPortState

	// limitReports is when each container's memory limit hit was last reported.
	limitReportsMu sync.Mutex
	limitReports   map[string]time.Time

	// liveInterval overrides liveChannelInterval (tests).
	liveInterval time.Duration

	// images are the installed release's machine images; see SetImages.
	images MachineImages

	// Shared agent CLI refresh (agent_clis.go).
	agentCLIMu       sync.Mutex
	agentCLIUpdates  AgentCLIUpdates
	agentCLINext     time.Time
	agentCLIVersions map[string]string
	agentCLIRunning  atomic.Bool
	reconciling      atomic.Bool

	// Resource sampling: one in-flight sample per machine, and the counters
	// behind the resource_sample* metrics.
	samplingMu                 sync.Mutex
	sampling                   map[uuid.UUID]struct{}
	sampleListing              atomic.Bool
	pruningSamples             atomic.Bool
	sampleSlots                chan struct{}
	resourceSamplesRecorded    atomic.Uint64
	resourceSamplesMissed      atomic.Uint64
	resourceSampleStatsFailed  atomic.Uint64
	resourceSampleInsertFailed atomic.Uint64
}

type terminalOperationError struct {
	code    string
	message string
}

type hostDiskWaitError struct {
	breach  uuid.UUID
	message string
}

func (e *hostDiskWaitError) Error() string { return e.message }

func (e *terminalOperationError) Error() string {
	return e.code + ": " + e.message
}

func (m *Manager) SetHostDiskNotifications(notices *repository.NotificationRepository) {
	m.hostDiskNotices = notices
}

func NewManager(store ManagerStore, runtime Runtime, agents *agent.Registry, github githubAPI, encryptionKey, githubKey []byte, owner string, diskQuotas ...DiskQuotaConfig) *Manager {
	// The optional global client arrives as a typed nil when only workspace apps
	// are configured. Normalize it so repositoryToken can use its workspace fallback.
	if client, ok := github.(*githubclient.Client); ok && client == nil {
		github = nil
	}
	var diskQuota DiskQuotaConfig
	if len(diskQuotas) > 0 {
		diskQuota = diskQuotas[0]
	}
	return &Manager{
		store: store, runtime: runtime, agents: agents, github: github, encryptionKey: encryptionKey,
		githubKey: githubKey, owner: owner, pollInterval: time.Second, operationSlots: make(chan struct{}, 8),
		sampleInterval: domain.DevMachineResourceSampleInterval, pruneInterval: resourceSamplePruneInterval,
		sampleRetryDelay:  resourceSampleRetryDelay,
		activeRuns:        make(map[uuid.UUID]map[uuid.UUID]context.CancelFunc),
		diskQuotaWarnings: make(map[uuid.UUID]int64),
		diskQuota:         diskQuota,
		detach:            make(chan struct{}),
		shutdownDrain:     DefaultShutdownDrain,
	}
}

// SetShutdownDrain sets how long a stopping manager waits for operations other
// than following agents. A negative value restores the default; 0 stops at once.
func (m *Manager) SetShutdownDrain(d time.Duration) {
	if d < 0 {
		d = DefaultShutdownDrain
	}
	m.shutdownDrain = d
}

// beginShutdown stops following agent runs once. NewManager creates the
// channel; a manager built without it has no runs to detach.
func (m *Manager) beginShutdown() {
	m.detachOnce.Do(func() {
		if m.detach != nil {
			close(m.detach)
		}
	})
}

// shuttingDown reports whether the manager has stopped following agent runs.
func (m *Manager) shuttingDown() bool {
	select {
	case <-m.detach:
		return true
	default:
		return false
	}
}

// drainOperations waits up to the shutdown drain for the running operations and
// reports whether they all finished.
func (m *Manager) drainOperations() bool {
	done := make(chan struct{})
	go func() {
		m.operations.Wait()
		close(done)
	}()
	timer := time.NewTimer(m.shutdownDrain)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-timer.C:
		return false
	}
}

func (m *Manager) Run(ctx context.Context) error {
	m.reconcileHostDiskFloor(ctx)
	m.checkAgentCLIs(ctx)
	// Leased operations run under work, which outlives the signal: a stopping
	// manager lets them end their own way and hands them over.
	work, stopWork := context.WithCancelCause(context.WithoutCancel(ctx))
	defer stopWork(errManagerShutdown)
	operationTicker := time.NewTicker(m.pollInterval)
	reconcileTicker := time.NewTicker(30 * time.Second)
	portTicker := time.NewTicker(portScanInterval)
	sampleTicker := time.NewTicker(m.sampleInterval)
	pruneTicker := time.NewTicker(m.pruneInterval)
	defer operationTicker.Stop()
	defer reconcileTicker.Stop()
	defer portTicker.Stop()
	defer sampleTicker.Stop()
	defer pruneTicker.Stop()
	// Sample and prune once at start, so a restart does not leave a gap.
	m.scheduleResourceSampling(ctx)
	m.scheduleResourcePrune(ctx)
	if cleaner, ok := m.runtime.(environmentImageCleaner); ok {
		// Development Environments were removed: their snapshots only take
		// disk space on the host now.
		if removed, err := cleaner.RemoveEnvironmentImages(ctx); err != nil {
			log.WithError(err).Warn("development environment image cleanup failed")
		} else if removed > 0 {
			log.WithField("images", removed).Info("removed development environment images")
		}
	}
	if watcher, ok := m.runtime.(resourceLimitWatcher); ok {
		m.operations.Add(1)
		go func() {
			defer m.operations.Done()
			watcher.WatchResourceLimits(ctx, func(hit ResourceLimitHit) {
				m.recordMemoryLimit(ctx, hit, time.Now())
			})
		}()
	}
	for {
		select {
		case <-ctx.Done():
			m.beginShutdown()
			log.Info("machine manager stopping; agent runs keep running and the next manager re-adopts them")
			if !m.drainOperations() {
				log.WithField("drain", m.shutdownDrain).Warn("operations still running after the shutdown drain; stopping them for the next manager")
				stopWork(errManagerShutdown)
				m.operations.Wait()
			}
			return nil
		case <-portTicker.C:
			m.schedulePortScan(ctx)
		case <-sampleTicker.C:
			m.scheduleResourceSampling(ctx)
		case <-pruneTicker.C:
			m.scheduleResourcePrune(ctx)
		case <-operationTicker.C:
			if err := m.processBatch(ctx, work); err != nil {
				log.WithError(err).Error("dev machine operation batch failed")
			}
		case <-reconcileTicker.C:
			// Reconciliation never holds up leasing operations.
			if m.reconciling.CompareAndSwap(false, true) {
				m.operations.Add(1)
				go func() {
					defer m.operations.Done()
					defer m.reconciling.Store(false)
					if err := m.reconcile(ctx); err != nil {
						log.WithError(err).Error("dev machine reconciliation failed")
					}
				}()
			}
			// A refresh takes minutes; it never holds up operations.
			if m.agentCLIRunning.CompareAndSwap(false, true) {
				m.operations.Add(1)
				go func() {
					defer m.operations.Done()
					defer m.agentCLIRunning.Store(false)
					m.refreshAgentCLIs(ctx, time.Now().UTC())
				}()
			}
		}
	}
}

// environmentImageCleaner is implemented by runtimes that can remove the
// Development Environment snapshots of earlier releases.
type environmentImageCleaner interface {
	RemoveEnvironmentImages(context.Context) (int, error)
}

func (m *Manager) Ready(ctx context.Context) error {
	return m.runtime.Ping(ctx)
}

func (m *Manager) Metrics() map[string]uint64 {
	return map[string]uint64{
		"operations_completed_total":           m.operationsCompleted.Load(),
		"operations_failed_total":              m.operationsFailed.Load(),
		"agent_runs_completed_total":           m.agentRunsCompleted.Load(),
		"last_reconcile_unix":                  uint64(max(m.lastReconcileUnix.Load(), 0)),
		"resource_samples_recorded_total":      m.resourceSamplesRecorded.Load(),
		"resource_samples_missed_total":        m.resourceSamplesMissed.Load(),
		"resource_sample_stats_failed_total":   m.resourceSampleStatsFailed.Load(),
		"resource_sample_inserts_failed_total": m.resourceSampleInsertFailed.Load(),
		"host_disk_free_bytes":                 uint64(max(m.hostDiskFreeBytes.Load(), 0)),
		"host_disk_total_bytes":                uint64(max(m.hostDiskTotalBytes.Load(), 0)),
		"host_disk_floor_breached":             boolMetric(m.hostDiskWait.Load() != nil),
	}
}

func (m *Manager) processBatch(ctx, work context.Context) error {
	available := cap(m.operationSlots) - len(m.operationSlots)
	if available == 0 {
		return nil
	}
	operations, err := m.store.LeaseOperations(ctx, m.owner, available, 2*time.Minute)
	if err != nil {
		return err
	}
	for i := range operations {
		operation := operations[i]
		m.operationSlots <- struct{}{}
		m.operations.Add(1)
		go m.processLeasedOperation(work, operation)
	}
	return nil
}

func (m *Manager) processLeasedOperation(ctx context.Context, operation domain.DevMachineOperation) {
	defer func() {
		<-m.operationSlots
		m.operations.Done()
	}()
	started := time.Now()
	operationCtx, cancel := context.WithCancel(ctx)
	if (operation.Action == domain.DevMachineOpRunAgent || operation.Action == domain.DevMachineOpPublishAgent || operation.Action == domain.DevMachineOpRunCheck) && operation.AgentRunID != nil {
		m.registerActiveRun(operation.MachineID, *operation.AgentRunID, cancel)
		defer m.unregisterActiveRun(operation.MachineID, *operation.AgentRunID)
	}
	leaseErrors := make(chan error, 1)
	renewalDone := make(chan struct{})
	go func() {
		defer close(renewalDone)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-operationCtx.Done():
				return
			case <-ticker.C:
				if err := m.store.RenewOperationLease(operationCtx, operation.ID, m.owner, 2*time.Minute); err != nil {
					leaseErrors <- err
					cancel()
					return
				}
			}
		}
	}()
	err := m.processOperation(operationCtx, &operation)
	cancel()
	<-renewalDone
	select {
	case leaseErr := <-leaseErrors:
		if err == nil {
			err = leaseErr
		}
	default:
	}
	fields := log.Fields{
		"workspace_id": operation.WorkspaceID, "machine_id": operation.MachineID,
		"agent_run_id": operation.AgentRunID, "event_type": "machine.operation",
		"operation": operation.Action, "duration_ms": time.Since(started).Milliseconds(),
	}
	finalCtx, finalCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer finalCancel()
	if operation.SessionEpoch != 0 && (ctx.Err() != nil || errors.Is(err, ErrWorkerDisconnected) || errors.Is(err, repository.ErrWorkerFence)) {
		// The daemon may already have acted. Leave the grant to expire and inspect the same daemon on recovery.
		return
	}
	if errors.Is(err, ErrWorkerVolumeMissing) {
		err = &terminalOperationError{code: "worker_data_missing", message: err.Error()}
	}
	if errors.Is(err, ErrWorkerAmbiguous) {
		err = &terminalOperationError{code: "worker_interrupted", message: ErrWorkerAmbiguous.Error()}
	}
	shutdown := errors.Is(err, errManagerShutdown) || errors.Is(context.Cause(ctx), errManagerShutdown)
	if err != nil && shutdown && operation.Action == domain.DevMachineOpRunCommand {
		// The command container was removed. Requeuing would execute an approved command twice.
		err = &terminalOperationError{code: "command_interrupted", message: "The machine manager stopped before the command finished"}
	} else if err != nil && shutdown {
		// The manager is stopping: hand the operation to the next one, which
		// continues it. It never counts as a failed attempt.
		if deferErr := m.store.DeferOperation(finalCtx, operation.ID, m.owner, "manager_restart", "The machine manager restarted; the next manager continues this operation", 0); deferErr != nil {
			log.WithFields(fields).WithError(deferErr).Error("failed to hand the operation to the next machine manager")
		} else {
			log.WithFields(fields).Info("operation handed to the next machine manager")
		}
		return
	}
	var diskErr *hostDiskWaitError
	if errors.As(err, &diskErr) {
		if deferErr := m.store.DeferOperation(finalCtx, operation.ID, m.owner, "host_disk_low", diskErr.message, capacityRetryDelay); deferErr != nil {
			log.WithFields(fields).WithError(deferErr).Error("failed to defer operation for host disk space")
		} else if m.hostDiskNotices != nil {
			if notifyErr := m.hostDiskNotices.NotifyHostDiskWait(finalCtx, operation.WorkspaceID, operation.MachineID, diskErr.breach, diskErr.message); notifyErr != nil {
				log.WithFields(fields).WithError(notifyErr).Warn("could not notify workspace admins about the host disk floor")
			}
		}
		return
	}
	if operation.Action == domain.DevMachineOpResize && errors.Is(err, repository.ErrStaleAdmission) {
		// A resize outlives lifecycle changes. Re-read the pending size and
		// machine state on the next lease without spending an attempt.
		if deferErr := m.store.DeferOperation(finalCtx, operation.ID, m.owner, "machine_changed", err.Error(), 0); deferErr != nil {
			log.WithFields(fields).WithError(deferErr).Error("failed to requeue resize after machine changed")
		}
		return
	}
	var waitErr *repository.CapacityWaitError
	if errors.As(err, &waitErr) {
		if deferErr := m.store.DeferOperation(finalCtx, operation.ID, m.owner, "host_capacity_wait", waitErr.Message, capacityRetryDelay); deferErr != nil {
			log.WithFields(fields).WithError(deferErr).Error("failed to defer operation for host capacity")
		} else {
			log.WithFields(fields).Info("operation waiting for host capacity")
		}
		return
	}
	if err != nil {
		m.operationsFailed.Add(1)
		var terminalErr *terminalOperationError
		retryable := !errors.As(err, &terminalErr)
		// The remote store expires with the lease. Finish terminal run/machine
		// state before releasing it. Attempts came from the locked lease row.
		remoteFinal := operation.SessionEpoch != 0 && (!retryable || operation.Attempts >= operation.MaxAttempts)
		var willRetry bool
		var failErr error
		if !remoteFinal {
			willRetry, failErr = m.store.FailOperation(finalCtx, operation.ID, m.owner, errorCode(err), safeError(err), retryable)
		}
		if failErr != nil {
			log.WithFields(fields).WithError(failErr).Error("failed to record operation failure")
			return
		}
		if !willRetry && operation.Action == domain.DevMachineOpRunAgent && operation.AgentRunID != nil {
			m.failAgentRun(finalCtx, *operation.AgentRunID, err)
		}
		if !willRetry && operation.Action == domain.DevMachineOpRunCheck {
			if checkErr := m.store.FailManualCheck(finalCtx, operation, manualCheckFailure(err)); checkErr != nil {
				log.WithFields(fields).WithError(checkErr).Error("failed to record manual check failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpRunTool {
			if toolErr := m.store.FailToolRun(finalCtx, operation, toolRunFailure(err)); toolErr != nil {
				log.WithFields(fields).WithError(toolErr).Error("failed to record tool run failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpRunCommand {
			if commandErr := m.store.FailCommandRun(finalCtx, operation, commandRunFailure(err)); commandErr != nil {
				log.WithFields(fields).WithError(commandErr).Error("failed to record command run failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpScanWorktree {
			message := worktreeScanFailure(err)
			if scanErr := m.store.CompleteWorktreeScan(finalCtx, operation.ID, nil, &message); scanErr != nil {
				log.WithFields(fields).WithError(scanErr).Error("failed to record worktree scan failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpCheckoutIssue && operation.CheckoutID != nil {
			message := safeError(err)
			if checkoutErr := m.store.UpdateCheckoutState(finalCtx, *operation.CheckoutID, "failed", &message); checkoutErr != nil {
				log.WithFields(fields).WithError(checkoutErr).Error("failed to record checkout failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpRefreshPackageIndex {
			// A refresh that ended before recording its own result.
			exitCode, message := -1, safeError(err)
			if refreshErr := m.store.SetPackageIndexRefresh(finalCtx, operation.MachineID, "", domain.PackageIndexRefreshFailed, &exitCode, &message); refreshErr != nil {
				log.WithFields(fields).WithError(refreshErr).Error("failed to record package index refresh failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpResize {
			message := resizeFailureMessage(err)
			if resizeErr := m.store.FinishResize(finalCtx, operation.MachineID, false, &message); resizeErr != nil {
				log.WithFields(fields).WithError(resizeErr).Error("failed to record resize failure")
			}
		}
		if !willRetry && operation.Action == domain.DevMachineOpTerminateTerminal && operation.TerminalSessionID != nil {
			if terminalErr := m.store.FailTerminalSessionClose(finalCtx, *operation.TerminalSessionID); terminalErr != nil {
				log.WithFields(fields).WithError(terminalErr).Error("failed to record terminal close failure")
			}
		}
		if !willRetry && lifecycleFailureAffectsMachine(operation.Action) {
			code, message := errorCode(err), safeError(err)
			_, _ = m.store.SetMachineStateForOperation(finalCtx, operation.MachineID, operation.Generation, false, domain.DevMachineStatusFailed, nil, nil, &code, &message)
		}
		if remoteFinal {
			if _, failErr = m.store.FailOperation(finalCtx, operation.ID, m.owner, errorCode(err), safeError(err), false); failErr != nil {
				log.WithFields(fields).WithError(failErr).Error("failed to finalize worker operation")
			}
		}
		log.WithFields(fields).WithError(err).Warn("dev machine operation failed")
		return
	}
	if err := m.store.CompleteOperation(finalCtx, operation.ID, m.owner); err != nil {
		log.WithFields(fields).WithError(err).Error("failed to complete operation lease")
		return
	}
	if operation.SessionEpoch == 0 && operation.Action == domain.DevMachineOpTeardown {
		machine, getErr := m.store.GetMachineInternal(finalCtx, operation.MachineID)
		if getErr == nil && machine != nil && machine.DeleteRequestedAt != nil && domain.DevMachineSafelyPurgeable(machine) {
			if purgeErr := m.store.PurgePermanentDeleteRequest(finalCtx, machine.WorkspaceID, machine.ID); purgeErr != nil && !errors.Is(purgeErr, sql.ErrNoRows) {
				log.WithFields(fields).WithError(purgeErr).Warn("permanent machine purge deferred to reconciliation")
			}
		}
	}
	m.operationsCompleted.Add(1)
	log.WithFields(fields).Info("dev machine operation completed")
}

func (m *Manager) processOperation(ctx context.Context, operation *domain.DevMachineOperation) error {
	machine, err := m.store.GetMachineInternal(ctx, operation.MachineID)
	if err != nil {
		return err
	}
	if machine == nil {
		return fmt.Errorf("machine_not_found: machine does not exist")
	}
	if operation.Action == domain.DevMachineOpResize {
		return m.resize(ctx, machine)
	}
	if operation.Action == domain.DevMachineOpValidateAgent {
		// An earlier manager may have left check and Compose containers running.
		// The task waits for this cleanup before publishing or starting its next step.
		if operation.AgentRunID == nil {
			return repository.ErrAgentTaskConflict
		}
		run, err := m.store.GetAgentRunInternal(ctx, *operation.AgentRunID)
		if err != nil {
			return err
		}
		if run == nil || run.TaskID == nil || run.Status != domain.DevMachineAgentRunStatusSucceeded ||
			run.MachineID != machine.ID || run.WorkspaceID != machine.WorkspaceID || operation.WorkspaceID != machine.WorkspaceID {
			return repository.ErrAgentTaskConflict
		}
		if err := m.runtime.CancelAgent(ctx, run); err != nil {
			return err
		}
		return m.cleanMachineRun(ctx, run)
	}
	if operation.Generation < machine.Generation {
		switch operation.Action {
		case domain.DevMachineOpTeardown, domain.DevMachineOpCancelAgent, domain.DevMachineOpTerminateTerminal, domain.DevMachineOpPurgeTaskSession, domain.DevMachineOpCleanupTask, domain.DevMachineOpStopPreview:
			// Destructive cleanup must still converge after a newer generation.
		case domain.DevMachineOpStartPreview:
			return m.stalePreview(ctx, operation)
		case domain.DevMachineOpCheckoutIssue:
			if operation.CheckoutID != nil {
				message := "machine state changed before checkout preparation; try again"
				return m.store.UpdateCheckoutState(ctx, *operation.CheckoutID, "failed", &message)
			}
			return nil
		case domain.DevMachineOpRunCheck:
			return &terminalOperationError{code: "check_stale", message: "The machine changed before the check ran"}
		case domain.DevMachineOpRunTool:
			return &terminalOperationError{code: "tool_stale", message: "The machine changed before the tool ran"}
		case domain.DevMachineOpRefreshPackageIndex:
			return &terminalOperationError{code: "package_index_refresh_stale", message: "The machine changed before the package index refresh ran"}
		case domain.DevMachineOpRunCommand:
			return &terminalOperationError{code: "command_stale", message: "The machine changed before the command ran"}
		case domain.DevMachineOpScanWorktree:
			return m.completeStaleWorktreeScan(ctx, operation)
		case domain.DevMachineOpPublishAgent:
			return &terminalOperationError{code: "publication_stale", message: "Machine changed during publication"}
		case domain.DevMachineOpRunAgent:
			if operation.AgentRunID != nil {
				m.cancelStaleAgentRun(ctx, *operation.AgentRunID)
			}
			return nil
		default:
			return nil
		}
	}
	if operation.Action == domain.DevMachineOpSpawn || operation.Action == domain.DevMachineOpStart {
		if wait := m.hostDiskWait.Load(); wait != nil {
			hasTask, err := m.store.HasTaskWaitingForMachine(ctx, operation.WorkspaceID, operation.MachineID)
			if err != nil {
				return err
			}
			if hasTask {
				return wait
			}
			return &terminalOperationError{
				code: "host_disk_low",
				message: "host free disk space is below the configured Dev Machine floor; " +
					"wait for disk usage to fall before starting another machine",
			}
		}
	}
	services, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	if err != nil {
		return err
	}
	if (operation.Action == domain.DevMachineOpSpawn || operation.Action == domain.DevMachineOpStart) && hasDockerService(services) {
		allowed, err := m.store.DockerAllowed(ctx, machine.WorkspaceID)
		if err != nil {
			return err
		}
		if !allowed {
			return &terminalOperationError{code: "docker_not_allowed", message: "this machine has a Docker daemon, which the workspace no longer allows; delete it and create a new machine"}
		}
	}
	if (operation.Action == domain.DevMachineOpSpawn || operation.Action == domain.DevMachineOpStart) && machine.SudoEnabled {
		allowed, err := m.store.SudoAllowed(ctx, machine.WorkspaceID)
		if err != nil {
			return err
		}
		if !allowed {
			return &terminalOperationError{code: "sudo_not_allowed", message: "this machine was created with sudo, which the workspace no longer allows; delete it and create a new machine"}
		}
	}
	switch operation.Action {
	case domain.DevMachineOpSpawn, domain.DevMachineOpStart:
		return m.start(ctx, machine, services, operation)
	case domain.DevMachineOpPause:
		if machine.Status == domain.DevMachineStatusPaused {
			return m.store.RevokeMachineAccess(ctx, machine.ID)
		}
		if err := m.store.RevokeMachineAccess(ctx, machine.ID); err != nil {
			return err
		}
		if err := m.runtime.Pause(ctx, machine, services); err != nil {
			return err
		}
		for _, service := range services {
			if service.ContainerID != nil && (service.ServiceType != "agent" || service.Status == "running") {
				_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "paused", "paused", nil)
			}
		}
		m.environmentEnded(ctx, machine)
		return m.setStateAndEventForOperation(ctx, machine, operation, domain.DevMachineStatusPaused, "machine.paused", nil, false)
	case domain.DevMachineOpStop:
		if machine.Status == domain.DevMachineStatusStopped && !machine.HasCapacityReservation() {
			return nil
		}
		updated, err := m.store.SetMachineStateForOperation(ctx, machine.ID, operation.Generation, false, domain.DevMachineStatusStopping, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if !updated {
			return nil
		}
		// Task previews are not services: their containers go with the stop.
		if err := m.runtime.RemovePreviews(ctx, machine); err != nil {
			return err
		}
		if err := m.runtime.Stop(ctx, machine, services); err != nil {
			return err
		}
		for _, service := range services {
			if service.ContainerID != nil {
				_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "stopped", "stopped", nil)
			}
		}
		_ = m.store.RevokeMachineAccess(ctx, machine.ID)
		m.previewsEnded(ctx, machine)
		m.environmentEnded(ctx, machine)
		return m.setStateAndEventForOperation(ctx, machine, operation, domain.DevMachineStatusStopped, "machine.stopped", nil, false)
	case domain.DevMachineOpTeardown:
		if machine.Status == domain.DevMachineStatusDestroyed {
			return nil
		}
		updated, err := m.store.SetMachineStateForOperation(ctx, machine.ID, operation.Generation, true, domain.DevMachineStatusTearingDown, nil, nil, nil, nil)
		if err != nil {
			return err
		}
		if !updated {
			return nil
		}
		m.cancelActiveRuns(ctx, machine.ID, nil, "")
		_ = m.store.RevokeMachineAccess(ctx, machine.ID)
		if err := m.runtime.Teardown(ctx, machine, services); err != nil {
			return err
		}
		for _, service := range services {
			if service.ContainerID != nil {
				_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "destroyed", "stopped", nil)
			}
		}
		// The usage history describes the runtime that is now gone.
		if err := m.store.DeleteResourceSamples(ctx, machine.ID); err != nil {
			return err
		}
		m.previewsEnded(ctx, machine)
		m.environmentEnded(ctx, machine)
		return m.setStateAndEventForOperation(ctx, machine, operation, domain.DevMachineStatusDestroyed, "machine.destroyed", nil, true)
	case domain.DevMachineOpRunCheck:
		return m.runManualCheck(ctx, machine, operation)
	case domain.DevMachineOpRunTool:
		return m.runTool(ctx, machine, operation)
	case domain.DevMachineOpRefreshPackageIndex:
		return m.refreshPackageIndex(ctx, machine, services)
	case domain.DevMachineOpRunCommand:
		return m.runCommand(ctx, machine, operation)
	case domain.DevMachineOpStartProcess:
		return m.startAssistantProcess(ctx, machine, services, operation)
	case domain.DevMachineOpScanWorktree:
		return m.runWorktreeScan(ctx, machine, operation)
	case domain.DevMachineOpPublishAgent:
		err := m.publishAgent(ctx, machine, operation)
		switch {
		case errors.Is(err, repository.ErrStoppedPublicationForbidden):
			return &terminalOperationError{code: "publication_forbidden", message: err.Error()}
		case errors.Is(err, repository.ErrStoppedPublicationUnavailable):
			return &terminalOperationError{code: "publication_unavailable", message: err.Error()}
		}
		return err
	case domain.DevMachineOpPurgeTaskSession:
		return m.purgeTaskSession(ctx, machine, operation)
	case domain.DevMachineOpCleanupTask:
		return m.cleanupTask(ctx, machine, services, operation)
	case domain.DevMachineOpStartPreview:
		return m.startPreview(ctx, machine, operation)
	case domain.DevMachineOpStopPreview:
		return m.stopPreview(ctx, machine, operation)
	case domain.DevMachineOpCaptureSignIn:
		return m.captureSignIn(ctx, machine, operation)
	case domain.DevMachineOpSyncAgentSignIns:
		// A machine that is not running syncs when it starts.
		if machine.Status != domain.DevMachineStatusRunning {
			return nil
		}
		return m.syncTerminalSignIns(ctx, machine)
	case domain.DevMachineOpUpdateImages:
		return m.updateImages(ctx, machine, services, operation)
	case domain.DevMachineOpRunAgent:
		return m.runAgent(ctx, machine, operation)
	case domain.DevMachineOpCancelAgent:
		if operation.AgentRunID == nil {
			return fmt.Errorf("invalid_operation: cancel operation has no agent run")
		}
		run, err := m.store.GetAgentRunInternal(ctx, *operation.AgentRunID)
		if err != nil || run == nil {
			return err
		}
		// A task's attempt already has the class and cause the repository
		// wrote with its cancellation (a person's cancel, pause, message,
		// policy or the failure that cleanup follows); the manager must not
		// label every cancel operation "person". A manual run is a person's.
		cancelledBy := domain.CancelledByPerson
		if run.TaskID != nil {
			cancelledBy = ""
		}
		m.cancelActiveRuns(ctx, machine.ID, &run.ID, cancelledBy)
		if err := m.runtime.CancelAgent(ctx, run); err != nil {
			return err
		}
		if err := m.cleanMachineRun(ctx, run); err != nil {
			return err
		}
		for _, service := range services {
			if service.AgentRunID != nil && *service.AgentRunID == run.ID && service.ContainerID != nil {
				_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "stopped", "stopped", nil)
			}
		}
		return nil
	case domain.DevMachineOpCheckoutIssue:
		if operation.CheckoutID == nil {
			return fmt.Errorf("invalid_operation: checkout operation has no checkout")
		}
		checkout, err := m.store.GetCheckoutInternal(ctx, *operation.CheckoutID)
		if err != nil || checkout == nil {
			return err
		}
		if checkout.Status == "ready" {
			return nil
		}
		if err := m.store.UpdateCheckoutState(ctx, checkout.ID, "preparing", nil); err != nil {
			return err
		}
		_, token, err := m.repositoryTokenFor(ctx, machine, checkout.RepositoryFullName, true)
		if err != nil {
			return fmt.Errorf("github_token_failed: %w", err)
		}
		if err := m.runtime.PrepareCheckout(ctx, machine, services, checkout, token); err != nil {
			return err
		}
		if err := m.store.UpdateCheckoutState(ctx, checkout.ID, "ready", nil); err != nil {
			return err
		}
		return m.createEvent(ctx, machine, nil, "git", "checkout.ready", map[string]any{
			"checkout_id": checkout.ID, "issue_id": checkout.IssueID, "branch": checkout.WorkingBranch,
		})
	case domain.DevMachineOpTerminateTerminal:
		if operation.TerminalSessionID == nil {
			return fmt.Errorf("invalid_operation: terminal close operation has no session")
		}
		session, err := m.store.GetTerminalSessionInternal(ctx, *operation.TerminalSessionID)
		if err != nil || session == nil {
			return err
		}
		if session.MachineID != machine.ID || session.WorkspaceID != machine.WorkspaceID {
			return &terminalOperationError{code: "terminal_session_mismatch", message: "terminal session does not belong to the operation machine"}
		}
		if session.Status == "closed" {
			return nil
		}
		if err := m.runtime.TerminateTerminal(ctx, machine, services, session); err != nil {
			return fmt.Errorf("terminal_termination_failed: %w", err)
		}
		return m.store.CompleteTerminalSessionClose(ctx, session.ID)
	case domain.DevMachineOpReconcile:
		if operation.SessionEpoch != 0 {
			if err := m.reconcileTimedOutRuns(ctx); err != nil {
				return err
			}
			if err := m.reconcileAssistantProcesses(ctx); err != nil {
				return err
			}
			if _, err := m.store.ReconcileOrphanedCheckouts(ctx, 100); err != nil {
				return err
			}
			m.expireTemporaryMachines(ctx, time.Now())
			breached := m.reconcileHostDiskFloor(ctx)
			m.reconcileMachine(ctx, machine, breached, time.Now())
			if machine.Status == domain.DevMachineStatusRunning && !breached {
				m.sampleMachine(ctx, machine)
				return m.syncMachinePorts(ctx, machine, services)
			}
		}
		return nil
	default:
		return fmt.Errorf("invalid_operation: unsupported action %s", operation.Action)
	}
}

// start admits only operations that will provision or resume a runtime. A
// replay against an already settled machine must not leave a reservation.
func (m *Manager) start(ctx context.Context, machine *domain.DevMachine, services []domain.DevMachineService, operation *domain.DevMachineOperation) error {
	provision := operation.Action == domain.DevMachineOpSpawn
	if !provision {
		switch machine.Status {
		case domain.DevMachineStatusFailed, domain.DevMachineStatusSpawning, domain.DevMachineStatusQueued:
			provision = true
		case domain.DevMachineStatusPaused, domain.DevMachineStatusStopped:
			// Resume the existing services.
		default:
			return nil
		}
	}
	if err := m.admit(ctx, machine); err != nil {
		if errors.Is(err, repository.ErrStaleAdmission) {
			return nil
		}
		return err
	}
	if provision {
		return m.spawn(ctx, machine, services, operation)
	}
	if machine.Status == domain.DevMachineStatusStopped {
		// A stopped machine runs no processes: it starts on the
		// installed release's images.
		changes, err := m.replaceOutdatedServices(ctx, machine, services)
		if err != nil {
			return err
		}
		if len(changes) > 0 {
			if services, err = m.store.ListServices(ctx, machine.WorkspaceID, machine.ID); err != nil {
				return err
			}
			if err := m.spawn(ctx, machine, services, operation); err != nil {
				return err
			}
			return m.imagesUpdatedEvent(ctx, machine, changes)
		}
	}
	if machine.Status == domain.DevMachineStatusPaused {
		if err := m.store.RevokeMachineAccess(ctx, machine.ID); err != nil {
			return err
		}
	}
	serviceSecrets, err := m.serviceSecrets(ctx, machine, services)
	if err != nil {
		return err
	}
	if err := m.runtime.Start(ctx, machine, services, serviceSecrets); err != nil {
		if errors.Is(err, ErrRuntimeIncomplete) {
			log.WithField("machine_id", machine.ID).WithError(err).Info("provisioning incomplete machine runtime on start")
			return m.spawn(ctx, machine, services, operation)
		}
		return err
	}
	for _, service := range services {
		if service.ContainerID == nil || (service.ServiceType == "agent" && (machine.Status != domain.DevMachineStatusPaused || (service.Status != "running" && service.Status != "paused"))) {
			continue
		}
		_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "running", "healthy", nil)
	}
	m.syncTerminalSignInsAfterStart(ctx, machine)
	m.cleanSettledJournalsAfterStart(ctx, machine)
	return m.setStateAndEventForOperation(ctx, machine, operation, domain.DevMachineStatusRunning, "machine.started", nil, false)
}

func (m *Manager) spawn(ctx context.Context, machine *domain.DevMachine, services []domain.DevMachineService, operation *domain.DevMachineOperation) error {
	updated, err := m.store.SetMachineStateForOperation(ctx, machine.ID, operation.Generation, false, domain.DevMachineStatusSpawning, nil, nil, nil, nil)
	if err != nil {
		return err
	}
	if !updated {
		return nil
	}
	// Provisioning starts the machine anew: task previews end with it.
	if err := m.runtime.RemovePreviews(ctx, machine); err != nil {
		return err
	}
	m.previewsEnded(ctx, machine)
	// Its containers are created from the installed release's images: an
	// upgrade can leave a service on a retired image, or on none (a terminal
	// that ran in the retired IDE container).
	if changes, err := m.replaceOutdatedServices(ctx, machine, services); err != nil {
		return err
	} else if len(changes) > 0 {
		if services, err = m.store.ListServices(ctx, machine.WorkspaceID, machine.ID); err != nil {
			return err
		}
	}
	runtimeServices := make([]domain.DevMachineService, 0, len(services))
	for _, service := range services {
		if service.ServiceType != "agent" {
			runtimeServices = append(runtimeServices, service)
		}
	}
	serviceSecrets, err := m.serviceSecrets(ctx, machine, runtimeServices)
	if err != nil {
		return err
	}
	networkName, volumeName, containers, err := m.runtime.Spawn(ctx, machine, runtimeServices, serviceSecrets)
	if err != nil {
		return err
	}
	for _, service := range runtimeServices {
		containerID := containers[service.ServiceKey]
		if err := m.store.UpdateServiceRuntime(ctx, service.ID, containerID, "running", "healthy", nil); err != nil {
			return err
		}
	}
	updated, err = m.store.SetMachineStateForOperation(ctx, machine.ID, operation.Generation, false, domain.DevMachineStatusRunning, &networkName, &volumeName, nil, nil)
	if err != nil {
		return err
	}
	if !updated {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = m.runtime.Teardown(cleanupCtx, machine, runtimeServices)
		return nil
	}
	m.syncTerminalSignInsAfterStart(ctx, machine)
	m.cleanSettledJournalsAfterStart(ctx, machine)
	return m.createEvent(ctx, machine, nil, "lifecycle", "machine.running", map[string]any{
		"docker_network_name": networkName, "workspace_volume_name": volumeName,
	})
}

func (m *Manager) registerActiveRun(machineID, runID uuid.UUID, cancel context.CancelFunc) {
	m.activeRunsMu.Lock()
	defer m.activeRunsMu.Unlock()
	if m.activeRuns[machineID] == nil {
		m.activeRuns[machineID] = make(map[uuid.UUID]context.CancelFunc)
	}
	m.activeRuns[machineID][runID] = cancel
}

func (m *Manager) unregisterActiveRun(machineID, runID uuid.UUID) {
	m.activeRunsMu.Lock()
	defer m.activeRunsMu.Unlock()
	delete(m.activeRuns[machineID], runID)
	if len(m.activeRuns[machineID]) == 0 {
		delete(m.activeRuns, machineID)
	}
}

func (m *Manager) cancelActiveRuns(ctx context.Context, machineID uuid.UUID, runID *uuid.UUID, cancelledBy string) {
	m.activeRunsMu.Lock()
	active := make(map[uuid.UUID]context.CancelFunc)
	for activeRunID, cancel := range m.activeRuns[machineID] {
		if runID == nil || activeRunID == *runID {
			active[activeRunID] = cancel
		}
	}
	m.activeRunsMu.Unlock()
	for activeRunID, cancel := range active {
		m.cancelAgentRun(ctx, activeRunID, cancelledBy)
		cancel()
	}
}

func (m *Manager) serviceSecrets(ctx context.Context, machine *domain.DevMachine, services []domain.DevMachineService) (map[string]map[string]string, error) {
	serviceSecrets := make(map[string]map[string]string, len(services))
	includeWorkspaceModel := false
	for _, service := range services {
		if service.ServiceType == "agent" {
			continue
		}
		if service.ServiceType == "terminal" {
			includeWorkspaceModel = true
		}
		envVars, err := m.store.ListEnvVarsInternal(ctx, machine.ID, nil, service.ServiceType)
		if err != nil {
			return nil, err
		}
		values := make(map[string]string, len(envVars))
		for _, envVar := range envVars {
			value, err := cryptoutil.Decrypt(envVar.EncryptedValue, m.encryptionKey)
			if err != nil {
				return nil, fmt.Errorf("secret_decryption_failed: %w", err)
			}
			values[envVar.Name] = value
		}
		serviceSecrets[service.ServiceKey] = values
	}
	if includeWorkspaceModel {
		// The developer terminal gets the workspace's default model server.
		modelSecrets, err := m.modelServerSecrets(ctx, machine.WorkspaceID, nil)
		if err != nil {
			return nil, err
		}
		for _, service := range services {
			if service.ServiceType != "terminal" {
				continue
			}
			for name, value := range modelSecrets {
				serviceSecrets[service.ServiceKey][name] = value
			}
		}
	}
	if hasDockerService(services) {
		client, err := m.dockerClientSecrets(ctx, machine)
		if err != nil {
			return nil, err
		}
		for _, service := range services {
			if service.ServiceType != "terminal" {
				continue
			}
			for name, value := range client {
				serviceSecrets[service.ServiceKey][name] = value
			}
		}
	}
	if _, hasTerminal := serviceSecrets["terminal"]; hasTerminal {
		_, githubToken, err := m.repositoryToken(ctx, machine, "")
		if err == nil && githubToken != "" {
			serviceSecrets["terminal"]["GITHUB_TOKEN"] = githubToken
		} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("github_token_failed: %w", err)
		}
	}
	return serviceSecrets, nil
}

// dockerClientSecrets decrypts the machine daemon's client TLS material.
func (m *Manager) dockerClientSecrets(ctx context.Context, machine *domain.DevMachine) (map[string]string, error) {
	envVars, err := m.store.ListEnvVarsInternal(ctx, machine.ID, nil, "docker-client")
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(envVars))
	for _, envVar := range envVars {
		value, err := cryptoutil.Decrypt(envVar.EncryptedValue, m.encryptionKey)
		if err != nil {
			return nil, fmt.Errorf("secret_decryption_failed: %w", err)
		}
		values[envVar.Name] = value
	}
	return values, nil
}

// dockerDaemonAccess is what an agent attempt or a task preview on a machine
// with a Docker daemon needs to use it: the client material and the address.
func (m *Manager) dockerDaemonAccess(ctx context.Context, machine *domain.DevMachine) (map[string]string, error) {
	client, err := m.dockerClientSecrets(ctx, machine)
	if err != nil {
		return nil, err
	}
	client["KUAYLE_DOCKER_HOST"] = "tcp://" + machine.RoutingKey + "-docker:" + strconv.Itoa(dockerDaemonPort)
	return client, nil
}

// modelServerSecrets is the environment that points Codex and Claude Code at a
// model server: the server with id, or the workspace default when id is nil.
// Codex reads the OpenAI-compatible URL, Claude Code the Anthropic one.
func (m *Manager) modelServerSecrets(ctx context.Context, workspaceID uuid.UUID, id *uuid.UUID) (map[string]string, error) {
	server, err := m.store.GetModelServer(ctx, workspaceID, id)
	if err != nil || server == nil {
		return nil, err
	}
	apiKey, err := cryptoutil.Decrypt(server.EncryptedAPIKey, m.encryptionKey)
	if err != nil {
		return nil, fmt.Errorf("secret_decryption_failed: %w", err)
	}
	fast := server.FastModel
	if fast == "" {
		fast = server.DefaultModel
	}
	secrets := map[string]string{
		"KUAYLE_MODEL_API_KEY":  apiKey,
		"KUAYLE_MODEL":          server.DefaultModel,
		"KUAYLE_MODEL_THINKING": server.Thinking,
		"KUAYLE_MODEL_LIST":     strings.Join(server.ModelList(), ","),
	}
	if server.OpenAIBaseURL != nil {
		secrets["KUAYLE_MODEL_OPENAI_BASE_URL"] = *server.OpenAIBaseURL
	}
	if server.AnthropicBaseURL != nil {
		secrets["ANTHROPIC_BASE_URL"] = *server.AnthropicBaseURL
		secrets["ANTHROPIC_AUTH_TOKEN"] = apiKey
		secrets["ANTHROPIC_MODEL"] = server.DefaultModel
		secrets["ANTHROPIC_DEFAULT_OPUS_MODEL"] = server.DefaultModel
		secrets["ANTHROPIC_DEFAULT_SONNET_MODEL"] = server.DefaultModel
		secrets["ANTHROPIC_DEFAULT_HAIKU_MODEL"] = fast
		secrets["CLAUDE_CODE_SUBAGENT_MODEL"] = fast
		secrets["CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC"] = "1"
		if server.Thinking != "off" {
			secrets["CLAUDE_CODE_EFFORT_LEVEL"] = server.Thinking
		}
	}
	return secrets, nil
}

// Keep injected public configuration separate from credentials: redacting values
// such as "1" or "high" corrupts native JSON and ordinary terminal output.
// Both maps are sealed together so recovery uses exactly the original policy.
func (m *Manager) agentRunSecrets(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, checkout *domain.DevMachineCheckout) (*domain.AgentRunSecretSnapshot, error) {
	if run.EncryptedOutputSecrets != nil {
		return m.decodeAgentRunSecrets(*run.EncryptedOutputSecrets)
	}
	if run.Status != domain.DevMachineAgentRunStatusQueued && run.Status != domain.DevMachineAgentRunStatusStarting {
		return nil, repository.ErrAgentRunSecretsUnavailable
	}
	envVars, err := m.store.ListEnvVarsInternal(ctx, machine.ID, &run.ProviderID, "agent")
	if err != nil {
		return nil, err
	}
	secrets := make(map[string]string, len(envVars))
	redactions := make(map[string]string)
	var allowedSecrets []string
	_ = json.Unmarshal(run.AllowedSecrets, &allowedSecrets)
	allowedSecretSet := make(map[string]bool, len(allowedSecrets))
	for _, name := range allowedSecrets {
		allowedSecretSet[name] = true
	}
	for _, envVar := range envVars {
		if !allowedSecretSet[envVar.Name] {
			continue
		}
		value, err := cryptoutil.Decrypt(envVar.EncryptedValue, m.encryptionKey)
		if err != nil {
			return nil, fmt.Errorf("secret_decryption_failed: %w", err)
		}
		secrets[envVar.Name] = value
		redactions[envVar.Name] = value
	}
	// A run uses only the model server recorded on it; without one the harness
	// relies on its own sign-in.
	if (run.ProviderID == "codex" || run.ProviderID == "claude-code") && run.ModelServerID != nil {
		modelSecrets, modelErr := m.modelServerSecrets(ctx, machine.WorkspaceID, run.ModelServerID)
		if modelErr != nil {
			return nil, modelErr
		}
		if run.Model != "" && len(modelSecrets) > 0 {
			modelSecrets["KUAYLE_MODEL"] = run.Model
			if _, ok := modelSecrets["ANTHROPIC_MODEL"]; ok {
				modelSecrets["ANTHROPIC_MODEL"] = run.Model
			}
		}
		if run.Thinking != "" && len(modelSecrets) > 0 {
			delete(modelSecrets, "CLAUDE_CODE_EFFORT_LEVEL")
			if run.Thinking != "off" {
				modelSecrets["CLAUDE_CODE_EFFORT_LEVEL"] = run.Thinking
			}
		}
		for name, value := range modelSecrets {
			secrets[name] = value
			delete(redactions, name)
			if name == "KUAYLE_MODEL_API_KEY" || name == "ANTHROPIC_AUTH_TOKEN" {
				redactions[name] = value
			}
		}
	}
	if err := m.agentSignInSecrets(ctx, run, secrets, redactions); err != nil {
		return nil, err
	}
	// Attempts on a machine with a Docker daemon may use it like the
	// developer container; the client key is redacted from their output.
	if services, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID); err != nil {
		return nil, err
	} else if hasDockerService(services) {
		client, err := m.dockerDaemonAccess(ctx, machine)
		if err != nil {
			return nil, err
		}
		for name, value := range client {
			secrets[name] = value
		}
		if value, ok := client["KUAYLE_DOCKER_KEY"]; ok {
			redactions["KUAYLE_DOCKER_KEY"] = value
		}
	}
	githubToken := ""
	if run.PushBranch {
		_, githubToken, err = m.repositoryTokenFor(ctx, machine, checkoutRepositoryFullName(machine, checkout), !run.PushBranch && !run.OpenPullRequest)
		if err != nil || githubToken == "" {
			if err == nil {
				err = errors.New("no linked GitHub App installation")
			}
			return nil, fmt.Errorf("github_token_failed: repository-scoped GitHub App token is unavailable: %w", err)
		}
		secrets["GITHUB_TOKEN"] = githubToken
		redactions["GITHUB_TOKEN"] = githubToken
	}

	payload, err := json.Marshal(domain.AgentRunSecretSnapshot{Version: 1, Environment: secrets, Redactions: redactions})
	if err != nil {
		return nil, repository.ErrAgentRunSecretsUnavailable
	}
	encrypted, err := cryptoutil.Encrypt(string(payload), m.encryptionKey)
	if err != nil {
		return nil, repository.ErrAgentRunSecretsUnavailable
	}
	sealed, err := m.store.SealAgentRunSecrets(ctx, run.ID, encrypted)
	if err != nil {
		return nil, err
	}
	return m.decodeAgentRunSecrets(sealed)
}
func (m *Manager) decodeAgentRunSecrets(encrypted string) (*domain.AgentRunSecretSnapshot, error) {
	payload, err := cryptoutil.Decrypt(encrypted, m.encryptionKey)
	if err != nil {
		return nil, repository.ErrAgentRunSecretsUnavailable
	}
	snapshot, err := domain.DecodeAgentRunSecretSnapshot(payload)
	if err != nil {
		return nil, repository.ErrAgentRunSecretsUnavailable
	}
	return snapshot, nil
}

func (m *Manager) runAgent(ctx context.Context, machine *domain.DevMachine, operation *domain.DevMachineOperation) error {
	if operation.AgentRunID == nil {
		return fmt.Errorf("invalid_operation: agent operation has no run")
	}
	run, err := m.store.GetAgentRunInternal(ctx, *operation.AgentRunID)
	if err != nil || run == nil {
		return err
	}
	if terminalAgentStatus(run.Status) {
		return m.cleanMachineRun(ctx, run)
	}
	if machine.RepositoryAffinityID != nil && run.CheckoutID == nil {
		return &terminalOperationError{code: "checkout_not_ready", message: "repository-linked agent run has no checkout"}
	}
	var checkout *domain.DevMachineCheckout
	if run.CheckoutID != nil {
		checkout, err = m.store.GetCheckoutInternal(ctx, *run.CheckoutID)
		if err != nil {
			return err
		}
		if checkout == nil || checkout.Status != "ready" {
			return fmt.Errorf("checkout_not_ready: agent checkout is unavailable")
		}
	}
	providerRecord, err := m.store.GetProvider(ctx, machine.WorkspaceID, machine.ID, run.ProviderID)
	if err != nil || providerRecord == nil {
		return fmt.Errorf("provider_not_found: %s", run.ProviderID)
	}
	runServices, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	if err != nil {
		return err
	}
	providerRecord.ImageRef = m.runImage(ctx, machine, run, providerRecord, runServices)
	provider, ok := m.agents.Get(run.ProviderID)
	if !ok {
		return fmt.Errorf("provider_not_found: %s", run.ProviderID)
	}
	currentMachine, err := m.store.GetMachineInternal(ctx, machine.ID)
	if err != nil {
		return err
	}
	if currentMachine == nil || currentMachine.Generation != operation.Generation || currentMachine.DesiredStatus != domain.DevMachineStatusRunning {
		m.cancelStaleAgentRun(ctx, run.ID)
		return nil
	}
	if err := m.store.AuthorizeAgentRun(ctx, run.ID); err != nil {
		if errors.Is(err, repository.ErrAgentTaskUnauthorized) {
			return m.cancelUnauthorizedRun(ctx, run)
		}
		if errors.Is(err, sql.ErrNoRows) {
			current, currentErr := m.store.GetAgentRunInternal(ctx, run.ID)
			if currentErr == nil && current != nil && terminalAgentStatus(current.Status) {
				return nil
			}
		}
		return err
	}
	secrets, err := m.agentRunSecrets(ctx, machine, run, checkout)
	if err != nil {
		if errors.Is(err, repository.ErrAgentRunSecretsUnavailable) {
			cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 30*time.Second)
			cleanupErr := m.runtime.CancelAgent(cleanupCtx, run)
			cancelCleanup()
			if cleanupErr != nil {
				return fmt.Errorf("agent_recovery_cleanup_failed: %w", cleanupErr)
			}
			return &terminalOperationError{code: "agent_recovery_credentials_unavailable", message: "Native iteration cannot recover its original credentials"}
		}
		return err
	}
	// Only the first start of an attempt clears what earlier attempts left.
	firstStart := run.Status == domain.DevMachineAgentRunStatusQueued
	if firstStart && run.TaskID != nil && checkout != nil && checkout.ScopeKey == run.TaskID.String() {
		if checkout.MachineID != machine.ID || checkout.WorkspaceID != machine.WorkspaceID {
			return &terminalOperationError{code: "checkout_not_ready", message: "Task checkout is unavailable"}
		}
		if err := m.syncBeforeTaskVisit(ctx, machine, run, runServices, checkout); err != nil {
			return err
		}
	}
	if err := m.store.MarkAgentRunStarting(ctx, run.ID); err != nil {
		if errors.Is(err, repository.ErrAgentTaskUnauthorized) {
			return m.cancelUnauthorizedRun(ctx, run)
		}
		if errors.Is(err, sql.ErrNoRows) {
			current, currentErr := m.store.GetAgentRunInternal(ctx, run.ID)
			if currentErr == nil && current != nil && terminalAgentStatus(current.Status) {
				return nil
			}
		}
		return err
	}
	if run.Status == domain.DevMachineAgentRunStatusQueued {
		run.Status = domain.DevMachineAgentRunStatusStarting
	}
	if err := m.store.AuthorizeAgentRun(ctx, run.ID); err != nil {
		if errors.Is(err, repository.ErrAgentTaskUnauthorized) || errors.Is(err, sql.ErrNoRows) {
			return m.cancelUnauthorizedRun(ctx, run)
		}
		return err
	}
	// Reattachment must not reset a member's live checkout to the pinned commit.
	prepareCheckout := func() {
		m.stageAttachments(ctx, machine, run, checkout)
		if firstStart {
			// A notebook file an earlier attempt left never counts for this one.
			m.clearNotebookLeftovers(ctx, machine, run, runServices, checkout)
		}
		if prepared := m.prepareOutbox(ctx, machine, run, checkout); run.WorktreeReadOnly && (!prepared || !m.pinWorktree(ctx, machine, run, checkout)) {
			// Without its .kuayle directory the read-only mount could not keep
			// the outbox writable and the container would not start, and a
			// member's worktree not at its commit could not be read as asked:
			// the run gets a writable worktree, as on a harness that cannot run
			// read-only. The comparison after it guards a planning step; a
			// member's changes are never published.
			run.WorktreeReadOnly = false
			log.WithFields(log.Fields{"machine_id": machine.ID, "agent_run_id": run.ID}).Warn("the read-only worktree could not be prepared; it is mounted writable")
			if store, ok := m.store.(interface {
				ClearWorktreeReadOnly(context.Context, uuid.UUID) error
			}); ok {
				if err := store.ClearWorktreeReadOnly(ctx, run.ID); err != nil {
					log.WithField("agent_run_id", run.ID).WithError(err).Warn("the writable worktree could not be recorded on the run")
				}
			}
		}
	}
	if run.Execution != "machine" {
		prepareCheckout()
	}
	if m.shuttingDown() {
		// A stopping manager starts no container: the next manager does.
		return errManagerShutdown
	}
	service := &domain.DevMachineService{
		ID: uuid.New(), WorkspaceID: machine.WorkspaceID, MachineID: machine.ID, AgentRunID: &run.ID, ServiceType: "agent",
		ServiceKey: "agent-" + run.ID.String(), ContainerName: "kuayle-" + machine.RoutingKey + "-agent-" + run.ID.String(),
		ImageRef: providerRecord.ImageRef, InternalHost: "agent-" + run.ID.String(), InternalPort: 8080,
		Status: "pending", HealthStatus: "unknown",
	}
	if run.Execution == "machine" {
		service = nil
		for i := range runServices {
			if runServices[i].ServiceType == "terminal" {
				service = &runServices[i]
				break
			}
		}
		if service == nil {
			return fmt.Errorf("agent terminal service is unavailable")
		}
	} else if err := m.store.CreateRuntimeService(ctx, service); err != nil {
		return err
	}
	startEnvironment := m.runEnvironment(ctx, machine, run, providerRecord, nil)
	if startEnvironment.HarnessVersion == "" {
		startEnvironment.HarnessVersion, startEnvironment.HarnessVersionFrom = m.harnessVersion(run.ProviderID)
	}
	m.recordRunEnvironment(ctx, run, startEnvironment)
	runContext, cancel := context.WithDeadline(ctx, closingDeadline(run, time.Now().Add(time.Duration(run.MaxRuntimeSeconds)*time.Second)))
	defer cancel()
	// OpenCode names its session on every event: it is recorded once.
	sessionRecorded := false
	output := newAgentOutputBuffer(secrets.Redactions, func(stream string, sequence int64, source string, content string, truncated bool) error {
		var events []domain.DevMachineEvent
		if stream == "stdout" && !truncated {
			for _, parsed := range provider.ParseEvents([]byte(content)) {
				if id := harnessSessionID(run, parsed); !sessionRecorded && id != "" {
					err := retryAgentWrite(runContext, func(writeCtx context.Context) error {
						return m.store.RecordNativeSession(writeCtx, run.ID, id)
					})
					if err != nil {
						return fmt.Errorf("agent_session_persistence_failed: %w", err)
					}
					sessionRecorded = true
				}
				eventType, payload := agentEventRecord(parsed)
				events = append(events, domain.DevMachineEvent{WorkspaceID: machine.WorkspaceID, MachineID: machine.ID, AgentRunID: &run.ID, Source: "agent", EventType: eventType, Payload: payload})
			}
		}
		chunk := domain.DevMachineLogChunk{
			WorkspaceID: machine.WorkspaceID, MachineID: machine.ID, AgentRunID: &run.ID, ServiceID: &service.ID,
			Stream: stream, Sequence: sequence, SourceKey: source, Content: content, Truncated: truncated,
		}
		if err := retryAgentWrite(runContext, func(writeCtx context.Context) error {
			attempt := chunk
			return m.store.CreateAgentOutput(writeCtx, &attempt, events)
		}); err != nil {
			return fmt.Errorf("agent_output_persistence_failed: %w", err)
		}
		return nil
	})
	observer := &AgentObserver{Authorize: func() error { return m.store.AuthorizeAgentRun(runContext, run.ID) }, Output: output.WriteDocker, Started: func(containerID string) error {
		if err := m.store.UpdateAgentRunStarted(runContext, run.ID); err != nil {
			return err
		}
		if run.Status != domain.DevMachineAgentRunStatusWaitingInput {
			run.Status = domain.DevMachineAgentRunStatusRunning
		}
		if run.Execution == "machine" {
			return nil
		}
		return m.store.UpdateServiceRuntime(runContext, service.ID, containerID, "running", "healthy", nil)
	}, Detach: m.detach}
	observer.FlushOutput = func(final bool) error {
		if final {
			return output.Finish()
		}
		return nil
	}
	if run.Execution == "machine" {
		observer.Output = output.Write
	}
	if store, ok := m.store.(interface {
		PromptLiveImages(context.Context, uuid.UUID) ([]domain.ConversationAttachment, error)
	}); ok && run.TaskID != nil {
		images, err := store.PromptLiveImages(runContext, run.ID)
		if err != nil {
			return err
		}
		if len(images) > 0 {
			observer.PrepareInbox = func(ctx context.Context) error {
				for _, image := range images {
					if err := m.writeLiveImage(ctx, machine, run, image); err != nil {
						return err
					}
				}
				return nil
			}
		}
	}
	// While an unattended attempt runs, queued live messages reach its inbox
	// and its outbox is collected every few seconds.
	stopLive := func() {}
	if run.Mode != "interactive" {
		stopLive = m.startLiveChannel(runContext, machine, run)
	}
	var worktreeBefore string
	if run.Execution == "machine" {
		if run.WorktreeBefore != nil {
			worktreeBefore = *run.WorktreeBefore
		}
		observer.PrepareCheckout = func() {
			prepareCheckout()
			worktreeBefore = m.worktreeBefore(ctx, machine, run, runServices, checkout)
		}
	} else {
		worktreeBefore = m.worktreeBefore(ctx, machine, run, runServices, checkout)
	}
	execution, executionErr := m.runtime.RunAgent(runContext, machine, run, providerRecord, checkout, secrets.Environment, observer)
	if operation.SessionEpoch != 0 && (errors.Is(executionErr, ErrWorkerDisconnected) || ctx.Err() != nil) {
		stopLive()
		return ErrWorkerDisconnected
	}
	if errors.Is(executionErr, ErrAgentDetached) {
		// The container keeps running; the next manager re-adopts it.
		stopLive()
		return errManagerShutdown
	}
	if errors.Is(executionErr, ErrRetryMachineLaunch) {
		stopLive()
		return executionErr
	}
	if errors.Is(executionErr, ErrAgentContainerGone) {
		stopLive()
		return m.completeOrphanedRun(ctx, machine, run)
	}
	// When the harness exited: what reached its inbox just before that may
	// not have been read, however long the steps below take.
	exited := time.Now()
	stopLive()
	if used := secrets.Environment[signInSecretNames[run.ProviderID]]; used != "" && !(run.Execution == "machine" && run.ClosingAskedAt != nil) {
		returnCtx, cancelReturn := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		if err := m.returnSignIn(returnCtx, machine, run, used); err != nil {
			log.WithField("agent_run_id", run.ID).WithError(err).Warn("refreshed agent sign-in could not be kept")
		}
		cancelReturn()
	}
	memoryLimit := m.recordRunMemoryLimit(ctx, machine, run, "agent", execution)
	if memoryLimit != "" && executionErr == nil {
		if run.Execution == "machine" {
			_ = output.Write("stderr", []byte("Kuayle: "+memoryLimit+"\n"))
		} else {
			writeKuayleNote(output, run.ID, memoryLimit)
		}
	}
	if executionErr == nil {
		executionErr = output.Finish()
	}
	timedOut := errors.Is(executionErr, context.DeadlineExceeded) || errors.Is(runContext.Err(), context.DeadlineExceeded)
	if timedOut {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		cleanupErr := m.runtime.CancelAgent(cleanupCtx, run)
		cleanupCancel()
		if cleanupErr != nil {
			return fmt.Errorf("agent_timeout_cleanup_failed: %w", cleanupErr)
		}
	}
	if run.Mode == "interactive" && run.Execution != "machine" && executionErr == nil {
		return m.createEvent(ctx, machine, &run.ID, "agent", "agent_run.interactive_started", map[string]any{"provider_id": run.ProviderID})
	}
	if execution == nil {
		execution = &AgentExecution{ExitCode: -1}
	}
	services, _ := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	// Messages the agent left are recorded before the next step can deliver
	// them, without waiting for the next port scan.
	collectCtx, cancelCollect := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	collectErr := m.collectOutbox(collectCtx, machine, services)
	cancelCollect()
	// An update that changed nothing is enough only for an attempt that left
	// the worktree as it found it (Kuayle's own comparison).
	unchangedRun := func() bool {
		runtime, ok := m.runtime.(worktreeRuntime)
		if !ok || worktreeBefore == "" {
			return false
		}
		after, err := runtime.WorktreeState(ctx, machine, services, checkout)
		if err != nil {
			return false
		}
		changed, _, _ := worktreeChange(worktreeBefore, after)
		return !changed
	}
	// With the outbox collected, what the attempt still lacks is known: a
	// reply to a message of the task's owner, a notebook update. It is asked
	// for all of it once, in its own session, before its inbox and run
	// directory go (settleClosing).
	ended := executionErr == nil && !timedOut && execution.ExitCode == 0
	first := provider.ParseResult(output.ResultText("stdout"), output.ResultText("stderr"), execution.ExitCode)
	status := first.Status
	limit, _ := runContext.Deadline()
	// After a restart the context's limit starts over; the attempt's does not.
	limit = closingDeadline(run, limit)
	closing, closingErr := m.settleClosing(ctx,
		closingAttempt{machine: machine, run: run, provider: providerRecord, checkout: checkout, secrets: secrets, deadline: limit},
		closingState{services: services, collectErr: collectErr, exited: exited, concluded: ended && status != "failed", succeeded: ended && status == "succeeded", unchangedRun: unchangedRun,
			planTooLong: run.WorktreeReadOnly && first.FinalMessage && first.SummaryTruncated, summary: first.Summary,
			parseReply: func(stdout, stderr string) agent.RunResult { return provider.ParseResult(stdout, stderr, 0) }})
	if closingErr != nil {
		// The attempt's container has exited; the next manager re-adopts it,
		// replays its log and asks then, since closing_asked_at was not taken.
		return closingErr
	}
	notebookNotCollected, replies := closing.notebookNotCollected, closing.replies
	outboxCtx, cancelOutbox := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	m.closeLiveInbox(outboxCtx, machine, run)
	if cleaner, ok := m.runtime.(runTmpRuntime); ok && run.Mode != "interactive" && run.Execution != "machine" {
		if err := cleaner.RemoveRunTmp(outboxCtx, services, agentRunTmpKey(run)); err != nil {
			log.WithField("agent_run_id", run.ID).WithError(err).Warn("agent run directory could not be removed")
		}
	}
	cancelOutbox()
	stdout, stderr := output.ResultText("stdout"), output.ResultText("stderr")
	result := provider.ParseResult(stdout, stderr, execution.ExitCode)
	// What the harness reported the attempt spent, with what its closing
	// continuation spent; the store keeps the run's share of a session total.
	usage := agent.ParseUsage(run.ProviderID, stdout).Then(closing.usage)
	run.AgentRunUsage, run.UsageSessionTotal = domain.AgentRunUsage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens,
		CacheReadTokens: usage.CacheReadTokens, CacheWriteTokens: usage.CacheWriteTokens, CostUSD: usage.CostUSD}, usage.SessionTotal
	// A final message Kuayle may not have seen is not a missing one.
	if result.NoFinalMessage && output.Incomplete("stdout") {
		result.Status, result.NoFinalMessage = "succeeded", false
		result.RiskNotes = append(result.RiskNotes, "Kuayle did not keep all of the agent's output, so its final message may be missing from the summary.")
	}
	// A planning step's plan that fit after the one ask replaces the cut one:
	// it is the plan handed to the next agent, and the run says how it came.
	if closing.plan != "" && result.SummaryTruncated {
		result.Summary, result.SummaryTruncated = closing.plan, false
		result.RiskNotes = append(result.RiskNotes, domain.PlanShortenedNote)
	}
	repositoryFullName := checkoutRepositoryFullName(machine, checkout)
	if result.PullRequestURL != "" {
		if safeURL, ok := safeGitHubPullRequestURL(result.PullRequestURL, repositoryFullName); ok {
			result.PullRequestURL = safeURL
		} else {
			result.PullRequestURL = ""
			result.RiskNotes = append(result.RiskNotes, "Agent-reported pull request URL was ignored because it did not match the selected GitHub repository.")
		}
	}
	currentRun, currentErr := m.store.GetAgentRunInternal(ctx, run.ID)
	if currentErr == nil && currentRun != nil && currentRun.Status == domain.DevMachineAgentRunStatusCancelled {
		result.Status = "cancelled"
		run.Status = domain.DevMachineAgentRunStatusCancelled
		// The cancellation operation already recorded who stopped the run.
		run.FailureClass, run.FailureRule, run.FailureCause = currentRun.FailureClass, currentRun.FailureRule, currentRun.FailureCause
	} else if timedOut {
		result.Status = "timeout"
		run.Status = domain.DevMachineAgentRunStatusTimeout
	} else if executionErr != nil || execution.ExitCode != 0 || result.Status == "failed" {
		result.Status = "failed"
		run.Status = domain.DevMachineAgentRunStatusFailed
	} else {
		run.Status = domain.DevMachineAgentRunStatusSucceeded
	}
	// A missing reply is said, and never changes how the attempt ended.
	result.UnansweredMessages, result.RepliesUnknown = replies.unanswered, replies.unknown
	result.RiskNotes = append(result.RiskNotes, replies.notes...)
	// The work is never lost over a missing notebook update: Kuayle records
	// the attempt itself and says so on the run.
	if run.Status == domain.DevMachineAgentRunStatusSucceeded {
		if note := m.closeNotebook(ctx, run, result.Summary, notebookNotCollected, unchangedRun); note != "" {
			result.RiskNotes = append(result.RiskNotes, note)
		}
	}
	if gitState, gitErr := m.runtime.GitState(ctx, machine, services, checkout); gitErr == nil {
		result.Branch = gitState.Branch
		result.Commits = gitState.Commits
		result.ChangedFiles = gitState.ChangedFiles
		run.Diff, run.DiffTruncated = gitState.Diff, gitState.DiffTruncated
	}
	worktreeAfter := m.recordWorktreeChange(ctx, machine, run, services, checkout, worktreeBefore)
	environment := m.runEnvironment(ctx, machine, run, providerRecord, execution)
	environment.WorktreeBefore, environment.WorktreeAfter = worktreeBefore, worktreeAfter
	if encoded, err := json.Marshal(environment); err == nil {
		run.Environment = domain.NullJSON(encoded)
	}
	if encoded, err := json.Marshal(output.Cuts()); err == nil {
		run.OutputCuts = encoded
	}
	resultJSON, _ := json.Marshal(result)
	resultRaw := json.RawMessage(resultJSON)
	changedFiles, _ := json.Marshal(result.ChangedFiles)
	commits, _ := json.Marshal(result.Commits)
	testsRun, _ := json.Marshal(result.TestsRun)
	riskNotes, _ := json.Marshal(result.RiskNotes)
	run.Result = &resultRaw
	run.Summary = &result.Summary
	run.ChangedFiles = changedFiles
	run.Commits = commits
	run.TestsRun = testsRun
	run.TestStatus = result.TestStatus
	run.RiskNotes = riskNotes
	run.ExitCode = &execution.ExitCode
	if result.Branch != "" {
		run.Branch = &result.Branch
		_ = m.persistGitRef(ctx, machine, checkout, run, "branch", result.Branch, "", nil, "")
	}
	run.PullRequestURL = nil
	if result.PullRequestURL != "" {
		run.PullRequestURL = &result.PullRequestURL
	}
	usageLimit, providerCredit, modelNotFound, missingModel := "", "", false, ""
	if executionErr != nil {
		message := safeError(executionErr)
		run.ErrorMessage = &message
	}
	if run.Status == domain.DevMachineAgentRunStatusFailed {
		if memoryLimit != "" {
			run.ErrorMessage = &memoryLimit
		} else if limit, ok := domain.DetectUsageLimit(stdout, stderr, result.Summary, time.Now()); ok {
			// The provider's usage limit: the task pauses until the reset.
			message := limit.ErrorMessage()
			run.ErrorMessage = &message
			usageLimit = limit.Message
		} else if credit, ok := domain.DetectProviderCredit(result.FailureReason, stdout); ok {
			// The provider account has no credit: the task pauses until a
			// person tops it up (KUA-218).
			message := domain.ProviderCreditErrorMessage(credit)
			run.ErrorMessage = &message
			providerCredit = credit
		} else if model, ok := domain.DetectModelNotFound(result.FailureReason, stdout, stderr); ok {
			// The provider does not offer the model: a configuration error
			// the same attempt would repeat (KUA-218).
			message := domain.ModelNotFoundErrorMessage(model)
			run.ErrorMessage = &message
			modelNotFound, missingModel = true, model
		} else if run.ErrorMessage == nil && result.NoFinalMessage {
			// The harness exited normally but the agent never concluded.
			message := domain.NoFinalMessageReason(result.FailureReason)
			run.ErrorMessage = &message
		} else if run.ErrorMessage == nil && result.FailureReason != "" {
			run.ErrorMessage = &result.FailureReason
		} else if run.ErrorMessage == nil && execution.ExitCode == 137 {
			message := "The agent process was killed (exit code 137) without an out-of-memory event; it may have been stopped by a signal."
			run.ErrorMessage = &message
		}
	}
	if run.Status == domain.DevMachineAgentRunStatusFailed || run.Status == domain.DevMachineAgentRunStatusTimeout || run.Status == domain.DevMachineAgentRunStatusCancelled {
		if run.FailureClass == nil {
			evidence := runFailureEvidence(string(run.Status), run.MaxRuntimeSeconds, execution, result, executionErr, memoryLimit, usageLimit, "", stderr)
			evidence.ProviderCredit, evidence.ModelNotFound, evidence.MissingModel = providerCredit, modelNotFound, missingModel
			failure := domain.ClassifyRunFailure(evidence)
			// A specific message (memory, usage limit, an account without
			// credit, a model not found, no final message, what the harness
			// said) stays the run's error; the class and cause are added.
			preserve := memoryLimit != "" || usageLimit != "" || providerCredit != "" || modelNotFound || result.NoFinalMessage || result.FailureReason != "" || execution.ExitCode == 137
			if failure.Rule == domain.FailureRuleManagerRestart {
				// A restart says what really ended the run; the generic killed
				// message would hide it.
				preserve = false
			}
			applyRunFailure(run, failure, preserve)
		}
	}
	for _, commit := range result.Commits {
		repositoryFullName := checkoutRepositoryFullName(machine, checkout)
		_ = m.persistGitRef(ctx, machine, checkout, run, "commit", result.Branch, commit, nil, "https://github.com/"+repositoryFullName+"/commit/"+commit)
	}
	if err := m.store.CompleteAgentRun(ctx, run); err != nil {
		return err
	}
	if run.Execution == "machine" {
		if err := m.cleanMachineRun(ctx, run); err != nil {
			return err
		}
	} else if executionErr == nil {
		_ = m.store.UpdateServiceRuntime(ctx, service.ID, execution.ContainerID, "stopped", "stopped", nil)
	}
	m.agentRunsCompleted.Add(1)
	return m.createEvent(ctx, machine, &run.ID, "agent", "agent_run.completed", map[string]any{
		"provider_id": run.ProviderID, "status": run.Status, "exit_code": execution.ExitCode,
	})
}

// The journal is the recovery source until the result commits.
func (m *Manager) cleanMachineRun(ctx context.Context, run *domain.DevMachineAgentRun) error {
	cleaner, ok := m.runtime.(machineJournalRuntime)
	if run.Execution != "machine" || !ok {
		return nil
	}
	services, err := m.store.ListServices(ctx, run.WorkspaceID, run.MachineID)
	if err != nil {
		return err
	}
	if terminal := developerContainerID(services); terminal != "" {
		return cleaner.RemoveMachineJournal(ctx, terminal, run.ID)
	}
	return nil
}

func (m *Manager) cleanSettledJournalsAfterStart(ctx context.Context, machine *domain.DevMachine) {
	cleaner, ok := m.runtime.(machineJournalRuntime)
	if !machine.AgentTerminal || !ok {
		return
	}
	services, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	terminal := developerContainerID(services)
	if err == nil && terminal != "" {
		var ids []uuid.UUID
		ids, err = cleaner.MachineJournals(ctx, terminal)
		for _, id := range ids {
			var run *domain.DevMachineAgentRun
			run, err = m.store.GetAgentRunInternal(ctx, id)
			if err == nil && run != nil && run.MachineID == machine.ID && run.WorkspaceID == machine.WorkspaceID && run.Execution == "machine" && terminalAgentStatus(run.Status) {
				err = cleaner.RemoveMachineJournal(ctx, terminal, id)
			}
			if err != nil {
				break
			}
		}
	}
	if err != nil {
		log.WithField("machine_id", machine.ID).WithError(err).Warn("could not collect settled agent journals after start")
	}
}

// completeOrphanedRun records a run whose container was removed while no
// machine manager followed it. The container is not re-created: what the agent
// did is gone with it, so the run is a platform failure of the restart.
func (m *Manager) completeOrphanedRun(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun) error {
	current, err := m.store.GetAgentRunInternal(ctx, run.ID)
	if err != nil || current == nil || terminalAgentStatus(current.Status) {
		return err
	}
	failed := *current
	run = &failed
	run.Status = domain.DevMachineAgentRunStatusFailed
	code := -1
	run.ExitCode = &code
	applyRunFailure(run, domain.ClassifyRunFailure(domain.RunFailureEvidence{
		Status: "failed", ExitCode: &code, ManagerRestart: true,
	}), false)
	if run.Execution == "machine" {
		cause := "The machine agent process disappeared without recording its exit status."
		run.FailureCause, run.ErrorMessage = &cause, &cause
	}
	// The run's leftover networks and inbox volumes are removed best effort;
	// the run's ended state is what matters.
	cleanupCtx, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	m.closeLiveInbox(cleanupCtx, machine, run)
	if cleanupErr := m.runtime.CancelAgent(cleanupCtx, run); cleanupErr != nil {
		log.WithFields(log.Fields{"machine_id": machine.ID, "agent_run_id": run.ID}).WithError(cleanupErr).Warn("the orphaned agent run's containers and networks could not be removed")
	}
	cancelCleanup()
	recorded, err := m.store.FailOrphanedAgentRun(ctx, run)
	if err != nil || !recorded {
		return err
	}
	if err := m.cleanMachineRun(ctx, run); err != nil {
		return err
	}
	m.agentRunsCompleted.Add(1)
	log.WithFields(log.Fields{"machine_id": machine.ID, "agent_run_id": run.ID}).Warn("agent run's container was gone after a machine manager restart; recorded as a platform failure")
	return m.createEvent(ctx, machine, &run.ID, "agent", "agent_run.completed", map[string]any{
		"provider_id": run.ProviderID, "status": run.Status, "exit_code": code,
	})
}

// Recovery may respawn a machine, which takes tens of seconds; anything longer
// is a stuck call.
const machineReconcileTimeout = 2 * time.Minute

func (m *Manager) reconcile(ctx context.Context) error {
	now := time.Now().UTC()
	m.lastReconcileUnix.Store(now.Unix())
	if err := m.reconcileAssistantProcesses(ctx); err != nil {
		log.WithError(err).Warn("assistant process listing failed")
	}
	if _, err := m.store.PurgeExpiredRuntimeCredentials(ctx, now); err != nil {
		log.WithError(err).Warn("expired runtime credential purge failed")
	}
	if _, err := m.store.PurgeAccessLogs(ctx, now.Add(-gatewayAccessLogRetention), gatewayAccessLogPurgeBatch); err != nil {
		log.WithError(err).Warn("gateway access log purge failed")
	}
	if _, err := m.store.QueueTaskResourceCleanup(ctx, now, 100); err != nil {
		log.WithError(err).Warn("task resource cleanup queue failed")
	}
	if err := m.reconcileTimedOutRuns(ctx); err != nil {
		return err
	}

	if _, err := m.store.ReconcileOrphanedCheckouts(ctx, 100); err != nil {
		return err
	}

	m.expireTemporaryMachines(ctx, now)
	deleteRequestedMachines, err := m.store.ListPermanentDeleteRequests(ctx, 100)
	if err != nil {
		return err
	}
	for i := range deleteRequestedMachines {
		machine := &deleteRequestedMachines[i]
		if domain.DevMachineSafelyPurgeable(machine) {
			if err := m.store.PurgePermanentDeleteRequest(ctx, machine.WorkspaceID, machine.ID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					if _, requestErr := m.store.RequestPermanentDelete(ctx, machine.WorkspaceID, machine.ID, nil); requestErr != nil && !errors.Is(requestErr, sql.ErrNoRows) {
						log.WithField("machine_id", machine.ID).WithError(requestErr).Warn("permanent delete teardown queue failed")
					}
				} else {
					log.WithField("machine_id", machine.ID).WithError(err).Warn("permanent machine purge failed")
				}
			}
			continue
		}
		if _, err := m.store.RequestPermanentDelete(ctx, machine.WorkspaceID, machine.ID, nil); err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.WithField("machine_id", machine.ID).WithError(err).Warn("permanent delete teardown queue failed")
		}
	}

	hostDiskFloorBreached := m.reconcileHostDiskFloor(ctx)
	diskReason := ""
	if wait := m.hostDiskWait.Load(); wait != nil {
		diskReason = wait.message
	}
	if err = m.store.RequeueHostDiskRefusals(ctx, diskReason); err != nil {
		log.WithError(err).Warn("could not requeue task machine starts refused by the host disk floor")
	}
	const runtimePageSize = 100
	for offset := 0; ; offset += runtimePageSize {
		machines, err := m.store.ListRuntimeMachines(ctx, runtimePageSize, offset)
		if err != nil {
			return err
		}
		for i := range machines {
			machineCtx, cancelMachine := context.WithTimeout(ctx, machineReconcileTimeout)
			m.reconcileMachine(machineCtx, &machines[i], hostDiskFloorBreached, now)
			cancelMachine()
			if errors.Is(machineCtx.Err(), context.DeadlineExceeded) {
				log.WithField("machine_id", machines[i].ID).Warn("dev machine reconciliation timed out")
			}
		}
		if len(machines) < runtimePageSize {
			break
		}
	}
	return nil
}

func (m *Manager) reconcileTimedOutRuns(ctx context.Context) error {
	timedOutRuns, err := m.store.ListTimedOutAgentRuns(ctx, 100)
	if err != nil {
		return err
	}
	for i := range timedOutRuns {
		run := &timedOutRuns[i]
		if err := m.runtime.CancelAgent(ctx, run); err != nil {
			log.WithField("agent_run_id", run.ID).WithError(err).Warn("timed out agent cleanup failed")
			continue
		}
		exitCode := -1
		run.Status = domain.DevMachineAgentRunStatusTimeout
		run.ExitCode = &exitCode
		execution := &AgentExecution{ExitCode: exitCode}
		evidence := runFailureEvidence(string(run.Status), run.MaxRuntimeSeconds, execution, agent.RunResult{}, nil, "", "", "", "")
		applyRunFailure(run, domain.ClassifyRunFailure(evidence), false)
		if len(run.ChangedFiles) == 0 {
			run.ChangedFiles = json.RawMessage(`[]`)
			run.Commits = json.RawMessage(`[]`)
			run.TestsRun = json.RawMessage(`[]`)
			run.RiskNotes = json.RawMessage(`[]`)
		}
		if err := m.store.CompleteAgentRun(ctx, run); err != nil {
			continue
		}
		if err := m.cleanMachineRun(ctx, run); err != nil {
			log.WithError(err).Warn("timed out run directory cleanup failed")
		}
		machine, _ := m.store.GetMachineInternal(ctx, run.MachineID)
		if machine != nil {
			services, _ := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
			for _, service := range services {
				if service.AgentRunID != nil && *service.AgentRunID == run.ID && service.ContainerID != nil {
					_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "stopped", "stopped", nil)
				}
			}
			_ = m.createEvent(ctx, machine, &run.ID, "agent", "agent_run.timeout", map[string]any{"provider_id": run.ProviderID})
		}
	}
	return nil
}

// One machine's Docker or database calls are bounded so a stuck daemon call
// cannot stop sampling and recovery for every machine.
func (m *Manager) reconcileMachine(ctx context.Context, machine *domain.DevMachine, hostDiskFloorBreached bool, now time.Time) {
	if machine.DesiredStatus == domain.DevMachineStatusRunning && machine.LastErrorCode != nil && (*machine.LastErrorCode == "worker_interrupted" || *machine.LastErrorCode == "worker_data_missing") {
		return
	}
	services, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	if err != nil {
		return
	}
	if hostDiskFloorBreached &&
		machine.Status == domain.DevMachineStatusRunning &&
		machine.DesiredStatus == domain.DevMachineStatusRunning {
		hostDisk := HostDiskUsage{
			TotalBytes: m.hostDiskTotalBytes.Load(),
			FreeBytes:  m.hostDiskFreeBytes.Load(),
		}
		minFreeBytes := int64(m.diskQuota.HostMinFreeGB) * 1024 * 1024 * 1024
		operation := &domain.DevMachineOperation{
			ID: uuid.New(), MachineID: machine.ID, WorkspaceID: machine.WorkspaceID,
			Action: domain.DevMachineOpStop, Status: domain.DevMachineOpStatusPending,
			Generation: machine.Generation + 1, IdempotencyKey: fmt.Sprintf("host-disk-floor:%d", machine.Generation), MaxAttempts: 3,
		}
		if err := m.store.SetDesiredAndEnqueue(ctx, machine.WorkspaceID, machine.ID, domain.DevMachineStatusStopped, operation); err != nil && !errors.Is(err, sql.ErrNoRows) {
			log.WithFields(log.Fields{"machine_id": machine.ID, "workspace_id": machine.WorkspaceID}).WithError(err).Warn("host disk floor stop queue failed")
		}
		_ = m.createEvent(ctx, machine, nil, "lifecycle", "resource.host_disk_floor", map[string]any{
			"free_bytes": hostDisk.FreeBytes, "total_bytes": hostDisk.TotalBytes,
			"min_free_bytes": minFreeBytes, "min_free_percent": m.diskQuota.HostMinFreePercent,
		})
		log.WithFields(log.Fields{
			"machine_id": machine.ID, "workspace_id": machine.WorkspaceID,
			"free_bytes": hostDisk.FreeBytes, "total_bytes": hostDisk.TotalBytes,
			"min_free_bytes": minFreeBytes, "min_free_percent": m.diskQuota.HostMinFreePercent,
		}).Warn("host disk free-space floor breached; stopping dev machine")
		return
	}
	terminal := machine.Status == domain.DevMachineStatusFailed || machine.Status == domain.DevMachineStatusExpired
	if terminal && machine.DesiredStatus != domain.DevMachineStatusStopped && machine.DesiredStatus != domain.DevMachineStatusDestroyed {
		idle, err := m.reconcileTerminalReservation(ctx, machine, services)
		if err != nil {
			log.WithField("machine_id", machine.ID).WithError(err).Warn("could not reconcile machine reservation")
			return
		}
		if idle || machine.Status == domain.DevMachineStatusExpired {
			return
		}
	}
	if machine.Status != machine.DesiredStatus || (machine.DesiredStatus == domain.DevMachineStatusStopped && machine.HasCapacityReservation()) {
		switch machine.DesiredStatus {
		case domain.DevMachineStatusDestroyed:
			m.cancelActiveRuns(ctx, machine.ID, nil, "")
			_ = m.store.RevokeMachineAccess(ctx, machine.ID)
			if err := m.runtime.Teardown(ctx, machine, services); err != nil {
				log.WithField("machine_id", machine.ID).WithError(err).Warn("teardown reconciliation failed")
				return
			}
			for _, service := range services {
				if service.ContainerID != nil {
					_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "destroyed", "stopped", nil)
				}
			}
			updated, stateErr := m.store.SetMachineStateForOperation(ctx, machine.ID, machine.Generation, true, domain.DevMachineStatusDestroyed, nil, nil, nil, nil)
			if stateErr == nil && updated {
				_ = m.createEvent(ctx, machine, nil, "lifecycle", "machine.destroyed", nil)
			}
			return
		case domain.DevMachineStatusStopped:
			if err := m.runtime.Stop(ctx, machine, services); err != nil {
				log.WithField("machine_id", machine.ID).WithError(err).Warn("stop reconciliation failed")
				return
			}
			if machine.Status == domain.DevMachineStatusStopped {
				if err := m.store.ReleaseMachineReservation(ctx, machine); err != nil {
					log.WithField("machine_id", machine.ID).WithError(err).Warn("could not release stopped machine reservation")
				}
				return
			}
			for _, service := range services {
				if service.ContainerID != nil {
					_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "stopped", "stopped", nil)
				}
			}
			_, _ = m.store.SetMachineStateForOperation(ctx, machine.ID, machine.Generation, false, domain.DevMachineStatusStopped, nil, nil, nil, nil)
			return
		case domain.DevMachineStatusPaused:
			if err := m.store.RevokeMachineAccess(ctx, machine.ID); err != nil {
				log.WithField("machine_id", machine.ID).WithError(err).Warn("pause access revocation failed")
				return
			}
			if err := m.runtime.Pause(ctx, machine, services); err != nil {
				log.WithField("machine_id", machine.ID).WithError(err).Warn("pause reconciliation failed")
				return
			}
			for _, service := range services {
				if service.ContainerID != nil {
					_ = m.store.UpdateServiceRuntime(ctx, service.ID, *service.ContainerID, "paused", "paused", nil)
				}
			}
			_, _ = m.store.SetMachineStateForOperation(ctx, machine.ID, machine.Generation, false, domain.DevMachineStatusPaused, nil, nil, nil, nil)
			return
		}
	}
	if machine.DesiredStatus == domain.DevMachineStatusRunning {
		if hostDiskFloorBreached {
			return
		}
		inspection, inspectErr := m.runtime.Inspect(ctx, machine, services)
		if inspectErr != nil {
			log.WithField("machine_id", machine.ID).WithError(inspectErr).Warn("runtime inspection failed")
			return
		}
		// Remote bridge routing is enabled separately. Health here covers the
		// local services and volume without waiting for a gateway attachment.
		if machine.ExecutionTargetID != nil && machine.ExecutionTargetID.String() != domain.LocalExecutionTargetID {
			inspection.GatewayAttached = true
			if !inspection.VolumeExists && (machine.WorkspaceVolumeName != nil || machine.StartedAt != nil) {
				code, message := "worker_data_missing", ErrWorkerVolumeMissing.Error()
				_, err := m.store.SetMachineStateForOperation(ctx, machine.ID, machine.Generation, false, domain.DevMachineStatusFailed, nil, nil, &code, &message)
				if err != nil {
					log.WithError(err).WithField("machine_id", machine.ID).Warn("could not record missing worker volume")
				}
				return
			}
		}
		if !runtimeReady(inspection, services) {
			if machine.Status == domain.DevMachineStatusFailed {
				// Take the next claim under a lease so another reconciliation
				// cannot release it while Docker is provisioning the machine.
				if err := m.store.QueueFailedMachineRecovery(ctx, machine); err != nil {
					log.WithField("machine_id", machine.ID).WithError(err).Warn("could not queue failed machine recovery")
				}
				return
			}
			runtimeServices := make([]domain.DevMachineService, 0, len(services))
			for _, service := range services {
				if service.ServiceType != "agent" {
					runtimeServices = append(runtimeServices, service)
				}
			}
			secrets, secretErr := m.serviceSecrets(ctx, machine, runtimeServices)
			if secretErr != nil {
				log.WithField("machine_id", machine.ID).WithError(secretErr).Warn("runtime recovery secrets failed")
				return
			}
			if err := m.admit(ctx, machine); err != nil {
				var wait *repository.CapacityWaitError
				entry := log.WithField("machine_id", machine.ID)
				if errors.As(err, &wait) {
					if eventErr := m.createEvent(ctx, machine, nil, "lifecycle", "host_capacity_wait", map[string]string{"message": wait.Message}); eventErr != nil {
						entry.WithError(eventErr).Warn("could not record runtime recovery capacity wait")
					}
					entry.WithError(wait).Info("runtime recovery waiting for host capacity")
				} else if !errors.Is(err, repository.ErrStaleAdmission) {
					entry.WithError(err).Warn("runtime recovery admission failed")
				}
				return
			}
			networkName, volumeName, containers, spawnErr := m.runtime.Spawn(ctx, machine, runtimeServices, secrets)
			if spawnErr != nil {
				log.WithField("machine_id", machine.ID).WithError(spawnErr).Warn("runtime recovery failed")
				return
			}
			for _, service := range runtimeServices {
				if containerID := containers[service.ServiceKey]; containerID != "" {
					_ = m.store.UpdateServiceRuntime(ctx, service.ID, containerID, "running", "healthy", nil)
				}
			}
			updated, stateErr := m.store.SetMachineStateForOperation(ctx, machine.ID, machine.Generation, false, domain.DevMachineStatusRunning, &networkName, &volumeName, nil, nil)
			if stateErr != nil {
				log.WithField("machine_id", machine.ID).WithError(stateErr).Warn("runtime recovery state update failed")
				return
			}
			if updated {
				m.syncTerminalSignInsAfterStart(ctx, machine)
				m.cleanSettledJournalsAfterStart(ctx, machine)
				_ = m.createEvent(ctx, machine, nil, "lifecycle", "machine.recovered", nil)
			}
			return
		}
		for _, service := range services {
			if actual, ok := inspection.Services[service.ServiceKey]; ok && actual.Exists {
				_ = m.store.UpdateServiceRuntime(ctx, service.ID, actual.ContainerID, "running", actual.HealthStatus, nil)
			}
		}
		if machine.Status != domain.DevMachineStatusRunning {
			updated, stateErr := m.store.SetMachineStateForOperation(ctx, machine.ID, machine.Generation, false, domain.DevMachineStatusRunning, &inspection.NetworkName, &inspection.VolumeName, nil, nil)
			if stateErr != nil || !updated {
				return
			}
			machine.Status = domain.DevMachineStatusRunning
			_ = m.createEvent(ctx, machine, nil, "lifecycle", "machine.recovered", nil)
		}
	}
	if machine.Status != domain.DevMachineStatusRunning {
		return
	}
	m.queueImageUpdate(ctx, machine, services, now)
}

func (m *Manager) reconcileHostDiskFloor(ctx context.Context) bool {
	if !m.diskQuota.monitored() {
		return false
	}
	measureCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	usage, err := m.runtime.HostDiskUsage(measureCtx)
	if err != nil {
		if !errors.Is(err, ErrHostDiskUnknown) {
			log.WithError(err).Warn("host disk usage unavailable")
		}
		return m.hostDiskWait.Load() != nil
	}
	m.hostDiskFreeBytes.Store(usage.FreeBytes)
	m.hostDiskTotalBytes.Store(usage.TotalBytes)
	minFreeBytes := int64(m.diskQuota.HostMinFreeGB) * 1024 * 1024 * 1024
	breached := usage.FreeBytes < minFreeBytes ||
		usage.TotalBytes > 0 && usage.FreeBytes*100/usage.TotalBytes < int64(m.diskQuota.HostMinFreePercent)
	if breached {
		id := uuid.New()
		if previous := m.hostDiskWait.Load(); previous != nil {
			id = previous.breach
		}
		free := fmt.Sprintf("%.1f GB free", float64(usage.FreeBytes)/(1024*1024*1024))
		if usage.TotalBytes > 0 {
			free += fmt.Sprintf(", %.1f%%", float64(usage.FreeBytes)*100/float64(usage.TotalBytes))
		}
		message := fmt.Sprintf("Host disk below the Dev Machine floor (%s, with floors of %d GB and %d%%). Tasks resume automatically when space is available.", free, m.diskQuota.HostMinFreeGB, m.diskQuota.HostMinFreePercent)
		m.hostDiskWait.Store(&hostDiskWaitError{breach: id, message: message})
	} else {
		m.hostDiskWait.Store(nil)
	}
	return breached
}

func boolMetric(value bool) uint64 {
	if value {
		return 1
	}
	return 0
}

func (m *Manager) claimDiskQuotaWarning(machineID uuid.UUID, generation int64) bool {
	m.diskQuotaWarnMu.Lock()
	defer m.diskQuotaWarnMu.Unlock()
	if warnedGeneration, warned := m.diskQuotaWarnings[machineID]; warned && warnedGeneration == generation {
		return false
	}
	m.diskQuotaWarnings[machineID] = generation
	return true
}

func runtimeReady(inspection RuntimeInspection, services []domain.DevMachineService) bool {
	if !inspection.NetworkExists || !inspection.VolumeExists || !inspection.GatewayAttached {
		return false
	}
	for _, service := range services {
		if service.ServiceType == "agent" {
			continue
		}
		actual, ok := inspection.Services[service.ServiceKey]
		if !ok || !actual.Exists || !actual.Running || !actual.OnNetwork || actual.HealthStatus != "healthy" {
			return false
		}
	}
	return true
}

func (m *Manager) setStateAndEventForOperation(ctx context.Context, machine *domain.DevMachine, operation *domain.DevMachineOperation, status domain.DevMachineStatus, eventType string, payload map[string]any, allowStale bool) error {
	var networkName, volumeName *string
	if payload != nil {
		if value, ok := payload["docker_network_name"].(string); ok {
			networkName = &value
		}
		if value, ok := payload["workspace_volume_name"].(string); ok {
			volumeName = &value
		}
	}
	updated, err := m.store.SetMachineStateForOperation(ctx, machine.ID, operation.Generation, allowStale, status, networkName, volumeName, nil, nil)
	if err != nil {
		return err
	}
	if !updated {
		return nil
	}
	return m.createEvent(ctx, machine, nil, "lifecycle", eventType, payload)
}

func (m *Manager) createEvent(ctx context.Context, machine *domain.DevMachine, runID *uuid.UUID, source, eventType string, payload any) error {
	data, _ := json.Marshal(payload)
	if payload == nil {
		data = []byte(`{}`)
	}
	return m.store.CreateEvent(ctx, &domain.DevMachineEvent{
		WorkspaceID: machine.WorkspaceID, MachineID: machine.ID, AgentRunID: runID,
		Source: source, EventType: eventType, Payload: data, OccurredAt: time.Now().UTC(),
	})
}

func redact(value string, secrets map[string]string) string {
	for _, secret := range secrets {
		if secret != "" {
			value = strings.ReplaceAll(value, secret, "[REDACTED]")
		}
	}
	return value
}

func terminalAgentStatus(status domain.DevMachineAgentRunStatus) bool {
	switch status {
	case domain.DevMachineAgentRunStatusSucceeded, domain.DevMachineAgentRunStatusFailed,
		domain.DevMachineAgentRunStatusCancelled, domain.DevMachineAgentRunStatusTimeout:
		return true
	default:
		return false
	}
}

func lifecycleFailureAffectsMachine(action domain.DevMachineOperationAction) bool {
	switch action {
	case domain.DevMachineOpSpawn, domain.DevMachineOpStart, domain.DevMachineOpStop, domain.DevMachineOpPause, domain.DevMachineOpTeardown:
		return true
	default:
		return false
	}
}

func (m *Manager) failAgentRun(ctx context.Context, runID uuid.UUID, runErr error) {
	run, err := m.store.GetAgentRunInternal(ctx, runID)
	if err != nil || run == nil || terminalAgentStatus(run.Status) {
		return
	}
	exitCode := -1
	message := safeError(runErr)
	run.Status = domain.DevMachineAgentRunStatusFailed
	run.ExitCode = &exitCode
	run.ErrorMessage = &message
	run.ChangedFiles = json.RawMessage(`[]`)
	run.Commits = json.RawMessage(`[]`)
	run.TestsRun = json.RawMessage(`[]`)
	run.RiskNotes = json.RawMessage(`[]`)
	execution := &AgentExecution{ExitCode: exitCode}
	evidence := runFailureEvidence(string(run.Status), run.MaxRuntimeSeconds, execution, agent.RunResult{}, runErr, "", "", "", "")
	applyRunFailure(run, domain.ClassifyRunFailure(evidence), true)
	if err := m.store.CompleteAgentRun(ctx, run); err == nil {
		if err := m.cleanMachineRun(ctx, run); err != nil {
			log.WithField("agent_run_id", run.ID).WithError(err).Warn("settled agent journal cleanup failed")
		}
	}
}

func (m *Manager) cancelStaleAgentRun(ctx context.Context, runID uuid.UUID) {
	m.cancelAgentRun(ctx, runID, "")
}

// cancelAgentRun records a run Kuayle stopped and who stopped it: a person,
// the policy, or empty when Kuayle itself (a restart, a stop) did.
func (m *Manager) cancelAgentRun(ctx context.Context, runID uuid.UUID, cancelledBy string) {
	run, err := m.store.GetAgentRunInternal(ctx, runID)
	if err != nil || run == nil || terminalAgentStatus(run.Status) {
		return
	}
	exitCode := -1
	run.Status = domain.DevMachineAgentRunStatusCancelled
	run.ExitCode = &exitCode
	run.ChangedFiles = json.RawMessage(`[]`)
	run.Commits = json.RawMessage(`[]`)
	run.TestsRun = json.RawMessage(`[]`)
	run.RiskNotes = json.RawMessage(`[]`)
	execution := &AgentExecution{ExitCode: exitCode}
	evidence := runFailureEvidence(string(run.Status), run.MaxRuntimeSeconds, execution, agent.RunResult{}, nil, "", "", cancelledBy, "")
	applyRunFailure(run, domain.ClassifyRunFailure(evidence), false)
	_ = m.store.CompleteAgentRun(ctx, run)
}

func safeError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if len(message) > 2000 {
		message = message[:2000]
	}
	return message
}

func errorCode(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if index := strings.IndexByte(message, ':'); index > 0 && index < 128 {
		code := strings.ReplaceAll(message[:index], " ", "_")
		return strings.ToLower(code)
	}
	return "runtime_error"
}

func (m *Manager) repositoryToken(ctx context.Context, machine *domain.DevMachine, repositoryFullName string) (githubAPI, string, error) {
	return m.repositoryTokenFor(ctx, machine, repositoryFullName, false)
}
func (m *Manager) repositoryTokenFor(ctx context.Context, machine *domain.DevMachine, repositoryFullName string, fetchOnly bool) (githubAPI, string, error) {
	client, installationID, repoName, err := m.repositoryInstallation(ctx, machine, repositoryFullName)
	if err != nil {
		return nil, "", err
	}
	var token string
	var expiresAt time.Time
	if fetchOnly && machine.ExecutionTargetID != nil && machine.ExecutionTargetID.String() != domain.LocalExecutionTargetID {
		reader, ok := client.(interface {
			GetReadOnlyRepositoryInstallationToken(context.Context, int64, string) (string, time.Time, error)
		})
		if !ok {
			return nil, "", errors.New("read-only repository token unavailable")
		}
		token, expiresAt, err = reader.GetReadOnlyRepositoryInstallationToken(ctx, installationID, repoName)
	} else {
		token, expiresAt, err = client.GetRepositoryInstallationToken(installationID, repoName)
	}
	if err != nil {
		return nil, "", err
	}
	if err := m.registerRuntimeCredential(ctx, machine.ID, token, expiresAt); err != nil {
		return nil, "", fmt.Errorf("runtime_credential_registration_failed: %w", err)
	}
	return client, token, nil
}

func (m *Manager) repositoryInstallation(ctx context.Context, machine *domain.DevMachine, repositoryFullName string) (githubAPI, int64, string, error) {
	if repositoryFullName == "" {
		repositoryFullName = checkoutRepositoryFullName(machine, nil)
	}
	repoOwner, repoName, ok := splitRepositoryFullName(repositoryFullName)
	if !ok {
		return nil, 0, "", sql.ErrNoRows
	}
	installationID, err := m.store.GetGitHubInstallationID(ctx, machine.WorkspaceID, repoOwner+"/"+repoName)
	if err != nil {
		return nil, 0, "", err
	}
	client := m.github
	if client == nil {
		config, err := m.store.GetGitHubAppConfig(ctx, machine.WorkspaceID)
		if err != nil {
			return nil, 0, "", err
		}
		if config == nil || len(m.githubKey) == 0 {
			return nil, 0, "", sql.ErrNoRows
		}
		privateKey, err := cryptoutil.Decrypt(config.PrivateKey, m.githubKey)
		if err != nil {
			return nil, 0, "", fmt.Errorf("github_app_decryption_failed: %w", err)
		}
		client, err = githubclient.NewClient(config.AppID, privateKey)
		if err != nil {
			return nil, 0, "", err
		}
	}
	return client, installationID, repoName, nil
}

func (m *Manager) registerRuntimeCredential(ctx context.Context, machineID uuid.UUID, token string, expiresAt time.Time) error {
	if token == "" {
		return errors.New("empty GitHub installation token")
	}
	fingerprint := sha256.Sum256([]byte(token))
	encrypted, err := cryptoutil.Encrypt(token, m.encryptionKey)
	if err != nil {
		return fmt.Errorf("credential_encryption_failed: %w", err)
	}
	return m.store.UpsertRuntimeCredential(ctx, &domain.DevMachineRuntimeCredential{
		ID: uuid.New(), MachineID: machineID,
		Scope:                domain.DevMachineRuntimeCredentialScopeMachine,
		CredentialType:       domain.DevMachineRuntimeCredentialTypeGitHubToken,
		FingerprintSHA256:    hex.EncodeToString(fingerprint[:]),
		EncryptedValue:       encrypted,
		EncryptionKeyVersion: 1,
		ExpiresAt:            expiresAt.UTC(),
	})
}

func checkoutRepositoryFullName(machine *domain.DevMachine, checkout *domain.DevMachineCheckout) string {
	if checkout != nil {
		return checkout.RepositoryFullName
	}
	if machine == nil || machine.RepoOwner == "" || machine.RepoName == "" {
		return ""
	}
	return machine.RepoOwner + "/" + machine.RepoName
}

func splitRepositoryFullName(fullName string) (string, string, bool) {
	parts := strings.SplitN(fullName, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (m *Manager) persistGitRef(ctx context.Context, machine *domain.DevMachine, checkout *domain.DevMachineCheckout, run *domain.DevMachineAgentRun, refType, refName, commit string, pullRequestNumber *int, refURL string) error {
	repositoryFullName := checkoutRepositoryFullName(machine, checkout)
	ref := &domain.DevMachineGitRef{
		WorkspaceID: machine.WorkspaceID, MachineID: machine.ID, AgentRunID: &run.ID, IssueID: machine.IssueID,
		RefType: refType, RepositoryFullName: repositoryFullName,
		PullRequestNumber: pullRequestNumber,
	}
	if checkout != nil {
		ref.IssueID = &checkout.IssueID
	}
	if refName != "" {
		ref.RefName = &refName
	}
	if commit != "" {
		ref.CommitSHA = &commit
	}
	if refURL != "" {
		ref.URL = &refURL
	}
	return m.store.CreateGitRef(ctx, ref)
}

var _ ManagerStore = (*repository.DevMachineRepository)(nil)

func (m *Manager) cancelUnauthorizedRun(ctx context.Context, run *domain.DevMachineAgentRun) error {
	if err := m.runtime.CancelAgent(ctx, run); err != nil {
		return err
	}
	m.cancelAgentRun(ctx, run.ID, domain.CancelledByPolicy)
	current, err := m.store.GetAgentRunInternal(ctx, run.ID)
	if err == nil && current != nil && terminalAgentStatus(current.Status) {
		return m.cleanMachineRun(ctx, current)
	}
	return err
}

// harnessSessionID returns the native session a task attempt's harness
// reported in its own event stream, if valid. Only task attempts are resumed.
// Codex names its thread in thread.started; OpenCode puts its session ID on
// every event, as the top-level sessionID (a part's own is not read); Qwen
// Code names its session in the system init event that starts its stream.
// Claude Code's, Kimi's and Goose's sessions are named by Kuayle when the
// run is created (agent.KuayleNamesSession).
func harnessSessionID(run *domain.DevMachineAgentRun, event agent.Event) string {
	if run.TaskID == nil {
		return ""
	}
	var reported struct {
		ThreadID  string `json:"thread_id"`
		SessionID string `json:"sessionID"`
		Subtype   string `json:"subtype"`
		Session   string `json:"session_id"`
	}
	var id string
	switch {
	case run.ProviderID == "codex" && event.Type == "thread.started":
		if json.Unmarshal(event.Payload, &reported) == nil {
			id = reported.ThreadID
		}
	case run.ProviderID == "opencode":
		if json.Unmarshal(event.Payload, &reported) == nil {
			id = reported.SessionID
		}
	case run.ProviderID == "qwen-code" && event.Type == "system":
		if json.Unmarshal(event.Payload, &reported) == nil && reported.Subtype == "init" {
			id = reported.Session
		}
	}
	if !agent.ValidSessionID(id) {
		return ""
	}
	return id
}

// purgeTaskSession removes a finished task's harness transcripts from the
// machine's workspace volume. It works while the machine is paused or stopped;
// a destroyed volume has nothing left to remove.
func (m *Manager) purgeTaskSession(ctx context.Context, machine *domain.DevMachine, op *domain.DevMachineOperation) error {
	if op.CheckoutID == nil || machine.WorkspaceVolumeName == nil || machine.Status == domain.DevMachineStatusDestroyed {
		return nil
	}
	checkout, err := m.store.GetCheckoutInternal(ctx, *op.CheckoutID)
	if err != nil {
		return err
	}
	if checkout == nil || checkout.MachineID != machine.ID {
		return nil
	}
	taskID, err := uuid.Parse(checkout.ScopeKey)
	if err != nil {
		return &terminalOperationError{code: "session_purge_invalid", message: "Checkout is not a task checkout"}
	}
	services, err := m.store.ListServices(ctx, machine.WorkspaceID, machine.ID)
	if err != nil {
		return err
	}
	image := ""
	for _, service := range services {
		if service.ServiceType == "terminal" {
			image = service.ImageRef
			break
		}
	}
	if image == "" {
		return &terminalOperationError{code: "session_purge_unavailable", message: "Developer environment image is unknown"}
	}
	return m.runtime.PurgeTaskSession(ctx, machine, image, taskID)
}
