package machine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/agent"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/stretchr/testify/require"
)

type capacityStoreFake struct {
	*managerStoreFake
	usage      repository.CapacityUsage
	reserveErr error
}

func (f *capacityStoreFake) ReserveMachineCapacity(_ context.Context, machine *domain.DevMachine, host repository.HostCapacity) error {
	if f.reserveErr != nil {
		return f.reserveErr
	}
	return host.Check(machine, f.usage)
}

func (f *capacityStoreFake) RestoreResizeCapacity(context.Context, *domain.DevMachine) error {
	return nil
}

func TestHostAdmissionUsesHostReservesAndCPUOvercommit(t *testing.T) {
	store := &capacityStoreFake{managerStoreFake: &managerStoreFake{}, usage: repository.CapacityUsage{OtherCPU: 2000, OtherMemory: 4096}}
	runtime := &runtimeFake{host: HostResources{CPUMillis: 4000, MemoryMB: 10240}}
	manager := &Manager{store: store, runtime: runtime}
	manager.SetCapacity(CapacityConfig{ReservedCPUMillis: 1000, ReservedMemoryMB: 2048, CPUOvercommit: 2})
	machine := &domain.DevMachine{ID: uuid.New(), CPUMillis: 4000, MemoryMB: 4096}
	require.NoError(t, manager.admit(context.Background(), machine))
	machine.CPUMillis++
	var wait *repository.CapacityWaitError
	require.ErrorAs(t, manager.admit(context.Background(), machine), &wait)
	require.Contains(t, wait.Message, "CPU")
	store.reserveErr = errors.New("reservation store unavailable")
	for _, host := range []HostResources{{CPUMillis: 4000}, {MemoryMB: 8192}} {
		runtime.host = host
		require.NoError(t, manager.admit(context.Background(), machine), "unknown host size bypasses the reservation store")
	}
	manager.capacity = nil
	require.NoError(t, manager.admit(context.Background(), machine), "disabled admission")
}

func TestRecoveryRecordsHostCapacityWait(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), Status: "queued", DesiredStatus: "running", CPUMillis: 1000, MemoryMB: 2048}
	store := &capacityStoreFake{
		managerStoreFake: &managerStoreFake{machine: machine, services: []domain.DevMachineService{{ServiceType: "egress", ServiceKey: "egress"}}},
		usage:            repository.CapacityUsage{OtherMemory: 2048},
	}
	runtime := &runtimeFake{host: HostResources{CPUMillis: 2000, MemoryMB: 2048}}
	manager := &Manager{store: store, runtime: runtime}
	manager.SetCapacity(CapacityConfig{})
	manager.reconcileMachine(context.Background(), machine, false, time.Now())
	require.Zero(t, runtime.spawned)
	require.Len(t, store.events, 1)
	require.Equal(t, "host_capacity_wait", store.events[0].EventType)
	require.Contains(t, string(store.events[0].Payload), "waiting for host memory")
}

func (f *capacityStoreFake) ReleaseMachineReservation(_ context.Context, machine *domain.DevMachine) error {
	f.machine.ReservedCPUMillis, f.machine.ReservedMemoryMB = 0, 0
	f.machine.DockerNetworkName, f.machine.WorkspaceVolumeName = machine.DockerNetworkName, machine.WorkspaceVolumeName
	return nil
}

func (f *capacityStoreFake) QueueFailedMachineRecovery(context.Context, *domain.DevMachine) error {
	f.actions = append(f.actions, domain.DevMachineOpStart)
	return nil
}

func TestReconcileReleasesStrandedReservationWithoutRestoppingMachine(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), Status: "stopped", DesiredStatus: "stopped", ReservedMemoryMB: 2048}
	store := &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine}}
	manager := &Manager{store: store, runtime: &runtimeFake{}}
	manager.reconcileMachine(context.Background(), machine, false, time.Now())
	require.False(t, machine.HasCapacityReservation())
	require.Empty(t, store.states, "recording another stop would reset stopped_at")
}

type reservationRuntimeFake struct {
	*runtimeFake
	live       bool
	listErr    error
	inspection RuntimeInspection
}

func (r *reservationRuntimeFake) HasLiveMachineContainers(context.Context, uuid.UUID) (bool, error) {
	return r.live, r.listErr
}

func (r *reservationRuntimeFake) Inspect(context.Context, *domain.DevMachine, []domain.DevMachineService) (RuntimeInspection, error) {
	return r.inspection, nil
}

func TestReleasingIdleFailedReservationKeepsUnrecordedWorkspaceForTeardown(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), Status: "failed", DesiredStatus: "running", ReservedMemoryMB: 2048}
	store := &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine}}
	runtime := &reservationRuntimeFake{runtimeFake: &runtimeFake{}, inspection: RuntimeInspection{VolumeExists: true, VolumeName: "old-workspace"}}
	manager := &Manager{store: store, runtime: runtime}
	manager.reconcileMachine(context.Background(), machine, true, time.Now())
	require.False(t, machine.HasCapacityReservation())
	require.False(t, domain.DevMachineSafelyPurgeable(machine), "deletion must still tear down the volume")
}

func TestReconcileReleasesTerminalReservationOnlyWhenRuntimeIsIdle(t *testing.T) {
	for _, status := range []domain.DevMachineStatus{"failed", "expired"} {
		for _, tc := range []struct {
			name            string
			live            bool
			listErr         error
			wantReservation bool
		}{
			{name: "idle"},
			{name: "live", live: true, wantReservation: true},
			{name: "docker unavailable", listErr: errors.New("list failed"), wantReservation: true},
		} {
			t.Run(string(status)+"/"+tc.name, func(t *testing.T) {
				machine := &domain.DevMachine{ID: uuid.New(), Status: status, DesiredStatus: "running", ReservedMemoryMB: 2048}
				store := &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine}}
				runtime := &reservationRuntimeFake{runtimeFake: &runtimeFake{}, live: tc.live, listErr: tc.listErr}
				manager := &Manager{store: store, runtime: runtime}
				// A disk-floor breach prevents provisioning. Idle reservations must still be reconciled.
				manager.reconcileMachine(context.Background(), machine, true, time.Now())
				require.Equal(t, tc.wantReservation, machine.HasCapacityReservation())
				require.Equal(t, status, machine.Status)
			})
		}
	}
}

func TestFailedRuntimeRecoveryUsesLeasedStart(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), Status: "failed", DesiredStatus: "running", Generation: 3}
	store := &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine, services: []domain.DevMachineService{{ServiceKey: "egress", ServiceType: "egress"}}}}
	runtime := &runtimeFake{}
	manager := &Manager{store: store, runtime: runtime}
	manager.reconcileMachine(context.Background(), machine, false, time.Now())
	require.Zero(t, runtime.spawned, "failed machines reacquire capacity under a lease")
	require.Equal(t, []domain.DevMachineOperationAction{domain.DevMachineOpStart}, store.actions)
}

func TestMissingTerminalRuntimeCannotAcquireAPausedAllocation(t *testing.T) {
	for _, status := range []domain.DevMachineStatus{"failed", "expired"} {
		t.Run(string(status), func(t *testing.T) {
			machine := &domain.DevMachine{ID: uuid.New(), Status: status, DesiredStatus: "paused", ReservedMemoryMB: 2048}
			store := &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine}}
			runtime := &reservationRuntimeFake{runtimeFake: &runtimeFake{}}
			manager := &Manager{store: store, runtime: runtime}
			for range 2 {
				manager.reconcileMachine(context.Background(), machine, false, time.Now())
				require.False(t, machine.HasCapacityReservation())
				require.Equal(t, status, machine.Status, "paused machines count toward host admission")
			}
			require.Zero(t, runtime.paused)
		})
	}
}

// A machine that does not fit says what it needs, beside what the running
// machines already use of the limit, so a person can tell why it waits.
func TestHostAdmissionNamesWhatTheWaitingMachineNeeds(t *testing.T) {
	store := &capacityStoreFake{managerStoreFake: &managerStoreFake{}, usage: repository.CapacityUsage{OtherCPU: 2000, OtherMemory: 4096}}
	manager := &Manager{store: store, runtime: &runtimeFake{host: HostResources{CPUMillis: 8000, MemoryMB: 16384}}}
	manager.SetCapacity(CapacityConfig{ReservedCPUMillis: 1000, ReservedMemoryMB: 2048, CPUOvercommit: 1})
	var wait *repository.CapacityWaitError
	err := manager.admit(context.Background(), &domain.DevMachine{ID: uuid.New(), CPUMillis: 1000, MemoryMB: 12288})
	require.ErrorAs(t, err, &wait)
	require.Equal(t, "waiting for host memory: this machine needs 12288 MB and running machines already use 4096 MB of the 14336 MB available to machines", wait.Message)

	err = manager.admit(context.Background(), &domain.DevMachine{ID: uuid.New(), CPUMillis: 6000, MemoryMB: 512})
	require.ErrorAs(t, err, &wait)
	require.Equal(t, "waiting for host CPU: this machine needs 6000 millicores and running machines already use 2000 of the 7000 available to machines", wait.Message)
}

type deferringStoreFake struct {
	*capacityStoreFake
	deferred []string
	failed   int
}

func (f *deferringStoreFake) DeferOperation(_ context.Context, _ uuid.UUID, _, code, _ string, _ time.Duration) error {
	f.deferred = append(f.deferred, code)
	return nil
}
func (f *deferringStoreFake) FailOperation(context.Context, uuid.UUID, string, string, string, bool) (bool, error) {
	f.failed++
	return false, nil
}

// A teardown may finish while another operation waits for a lease. A start
// with no runtime work to do must not acquire or wait for a reservation.
func TestSettledStartDoesNotReserveHostCapacity(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), Status: domain.DevMachineStatusDestroyed, Generation: 2, CPUMillis: 2000, MemoryMB: 4096}
	store := &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine}}
	manager := &Manager{store: store, runtime: &runtimeFake{host: HostResources{CPUMillis: 1000, MemoryMB: 1024}}}
	manager.SetCapacity(CapacityConfig{})
	err := manager.processOperation(context.Background(), &domain.DevMachineOperation{MachineID: machine.ID, Generation: 2, Action: domain.DevMachineOpStart})
	require.NoError(t, err)
}

func TestSupersededAdmissionCompletesLifecycleAndDefersPendingResize(t *testing.T) {
	for _, action := range []domain.DevMachineOperationAction{domain.DevMachineOpSpawn, domain.DevMachineOpStart, domain.DevMachineOpResize} {
		t.Run(string(action), func(t *testing.T) {
			machine := pendingResizeMachine("running", 2000, 2048, 20)
			if action != domain.DevMachineOpResize {
				machine.Status = domain.DevMachineStatusStopped
			}
			store := &deferringStoreFake{capacityStoreFake: &capacityStoreFake{
				managerStoreFake: &managerStoreFake{machine: machine}, reserveErr: repository.ErrStaleAdmission,
			}}
			runtime := &resizeRuntimeFake{runtimeFake: &runtimeFake{host: HostResources{CPUMillis: 4000, MemoryMB: 8192}}}
			manager := &Manager{store: store, runtime: runtime, operationSlots: make(chan struct{}, 1)}
			manager.SetCapacity(CapacityConfig{})
			manager.operationSlots <- struct{}{}
			manager.operations.Add(1)
			manager.processLeasedOperation(context.Background(), domain.DevMachineOperation{
				ID: uuid.New(), MachineID: machine.ID, Generation: machine.Generation, Action: action,
			})
			require.Zero(t, store.failed)
			require.Zero(t, runtime.started+runtime.spawned)
			require.Empty(t, runtime.updates)
			if action == domain.DevMachineOpResize {
				require.Equal(t, []string{"machine_changed"}, store.deferred)
				require.NotNil(t, machine.PendingCPUMillis)
			} else {
				require.Equal(t, 1, store.completedOperations)
			}
		})
	}
}

func TestSpawnWithoutHostCapacityIsDeferredNotFailed(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), Status: domain.DevMachineStatusQueued, DesiredStatus: domain.DevMachineStatusRunning, Generation: 1, CPUMillis: 1000, MemoryMB: 16384}
	store := &deferringStoreFake{capacityStoreFake: &capacityStoreFake{managerStoreFake: &managerStoreFake{machine: machine}}}
	runtime := &runtimeFake{host: HostResources{CPUMillis: 4000, MemoryMB: 8192}}
	manager := &Manager{store: store, runtime: runtime, operationSlots: make(chan struct{}, 1)}
	manager.SetCapacity(CapacityConfig{ReservedMemoryMB: 2048, CPUOvercommit: 1})
	manager.operationSlots <- struct{}{}
	manager.operations.Add(1)
	manager.processLeasedOperation(context.Background(), domain.DevMachineOperation{ID: uuid.New(), MachineID: machine.ID, WorkspaceID: machine.WorkspaceID, Action: domain.DevMachineOpSpawn, Generation: 1})
	require.Equal(t, []string{"host_capacity_wait"}, store.deferred)
	require.Zero(t, store.failed, "waiting for capacity is not a failure")
	require.Zero(t, runtime.spawned)
}

// A machine waiting for host capacity waits: an idle running machine is never
// stopped to make room, because booted machines stay up until their user
// stops them.
func TestHostCapacityWaitNeverStopsAnIdleMachine(t *testing.T) {
	machine := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), Status: domain.DevMachineStatusStopped, DesiredStatus: domain.DevMachineStatusRunning, Generation: 1, CPUMillis: 1000, MemoryMB: 4096}
	store := &deferringStoreFake{capacityStoreFake: &capacityStoreFake{
		managerStoreFake: &managerStoreFake{machine: machine},
		usage:            repository.CapacityUsage{OtherCPU: 1000, OtherMemory: 4096},
	}}
	runtime := &runtimeFake{host: HostResources{CPUMillis: 4000, MemoryMB: 8192}}
	manager := &Manager{store: store, runtime: runtime, operationSlots: make(chan struct{}, 1)}
	manager.SetCapacity(CapacityConfig{ReservedMemoryMB: 2048, CPUOvercommit: 1})
	manager.operationSlots <- struct{}{}
	manager.operations.Add(1)
	manager.processLeasedOperation(context.Background(), domain.DevMachineOperation{ID: uuid.New(), MachineID: machine.ID, WorkspaceID: machine.WorkspaceID, Action: domain.DevMachineOpStart, Generation: 1})
	require.Equal(t, []string{"host_capacity_wait"}, store.deferred)
	require.Empty(t, store.operations, "no machine is stopped for capacity")
	require.Empty(t, store.desired)
	require.Zero(t, runtime.started)
}

func TestCodexThreadIDIsCapturedOnlyForTaskAttempts(t *testing.T) {
	task := uuid.New()
	run := &domain.DevMachineAgentRun{ProviderID: "codex", TaskID: &task}
	started := agent.Event{Type: "thread.started", Payload: []byte(`{"type":"thread.started","thread_id":"0199a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"}`)}
	require.Equal(t, "0199a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b", harnessSessionID(run, started))
	require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: "codex"}, started), "manual runs are not resumed")
	require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: "claude-code", TaskID: &task}, started))
	require.Empty(t, harnessSessionID(run, agent.Event{Type: "thread.started", Payload: []byte(`{"thread_id":"--last"}`)}))
	require.Empty(t, harnessSessionID(run, agent.Event{Type: "item.completed", Payload: started.Payload}))
}

// OpenCode 2.3.2 puts its session ID on every event as the top-level
// sessionID (lines captured from a real run, see openCodeSessionStream).
func TestOpenCodeSessionIDIsCapturedOnlyForTaskAttempts(t *testing.T) {
	task := uuid.New()
	run := &domain.DevMachineAgentRun{ProviderID: "opencode", TaskID: &task}
	events := agent.NewOpenCodeProvider("").ParseEvents([]byte(openCodeSessionStream))
	require.Len(t, events, 3)
	for _, event := range events {
		require.Equal(t, "ses_df21986abffefn2FxDuH6uZGLA", harnessSessionID(run, event), event.Type)
	}
	require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: "opencode"}, events[0]), "manual runs are not resumed")
	require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: "codex", TaskID: &task}, events[0]))
	require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: "claude-code", TaskID: &task}, events[0]))
	require.Empty(t, harnessSessionID(run, agent.Event{Type: "text", Payload: []byte(`{"type":"text","sessionID":"--last"}`)}))
	require.Empty(t, harnessSessionID(run, agent.Event{Type: "text", Payload: []byte(`{"type":"text","part":{"sessionID":"ses_nested"}}`)}), "only the top-level ID names the run's session")
}

// openCodeSessionStream is the start of a real OpenCode 2.3.2 run
// (`opencode run --format json`), as P0.1 captured it.
const openCodeSessionStream = `{"type":"step_start","timestamp":1795529543169,"sessionID":"ses_df21986abffefn2FxDuH6uZGLA","part":{"id":"prt_20de68e01001Y7x81k5RWOXABv","sessionID":"ses_df21986abffefn2FxDuH6uZGLA","messageID":"msg_20de67d16001dDwrKhGGS2YDg9","type":"step-start"}}
{"type":"text","timestamp":1795529558098,"sessionID":"ses_df21986abffefn2FxDuH6uZGLA","part":{"id":"prt_20de6c8480019CYaJDvWLNZcw1","sessionID":"ses_df21986abffefn2FxDuH6uZGLA","messageID":"msg_20de68fc3001owH7lmaCOaOEk7","type":"text","text":"done","time":{"start":1795529558088,"end":1795529558098}}}
{"type":"step_finish","timestamp":1795529558100,"sessionID":"ses_df21986abffefn2FxDuH6uZGLA","part":{"id":"prt_20de6c854002r30vkERr7EUbjH","sessionID":"ses_df21986abffefn2FxDuH6uZGLA","messageID":"msg_20de68fc3001owH7lmaCOaOEk7","type":"step-finish","reason":"stop","cost":0,"tokens":{"input":4220,"output":3,"reasoning":0,"cache":{"read":1920,"write":0}}}}
`

// Qwen Code 0.28.4 names its session in the system init event that starts
// its stream-json output (and repeats it on every later event); a resumed
// run reports the session it continued. The other harnesses' IDs are not
// read from a Qwen-style line.
func TestQwenSessionIDIsCapturedFromItsInitEvent(t *testing.T) {
	task := uuid.New()
	run := &domain.DevMachineAgentRun{ProviderID: "qwen-code", TaskID: &task}
	events := agent.NewQwenCodeProvider("").ParseEvents([]byte(qwenSessionStream))
	require.Len(t, events, 4)
	require.Equal(t, "258fdb71-4e37-4a51-adb1-415e3ff0af9c", harnessSessionID(run, events[0]))
	require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: "qwen-code"}, events[0]), "manual runs are not resumed")
	for _, provider := range []string{"codex", "opencode", "claude-code", "kimi", "goose", "crush"} {
		require.Empty(t, harnessSessionID(&domain.DevMachineAgentRun{ProviderID: provider, TaskID: &task}, events[0]), provider)
	}
	require.Empty(t, harnessSessionID(run, agent.Event{Type: "system", Payload: []byte(`{"type":"system","subtype":"init","session_id":"--last"}`)}))
	require.Empty(t, harnessSessionID(run, agent.Event{Type: "system", Payload: []byte(`{"type":"system","subtype":"notice","session_id":"258fdb71-4e37-4a51-adb1-415e3ff0af9c"}`)}), "only the init event names the run's session")
}

// qwenSessionStream is a real Qwen Code 0.28.4 run (`qwen --yolo
// --output-format stream-json`, against a stand-in API), with the working
// directory and the tool, command and agent lists shortened.
const qwenSessionStream = `{"type":"system","subtype":"init","uuid":"258fdb71-4e37-4a51-adb1-415e3ff0af9c","session_id":"258fdb71-4e37-4a51-adb1-415e3ff0af9c","cwd":"/workspace/tasks/check","tools":["web_fetch","get_goal","update_goal"],"mcp_servers":[],"model":"fake-model","permission_mode":"yolo","slash_commands":["advisor","agent-delegation"],"qwen_code_version":"0.28.4","agents":["general-purpose"]}
{"type":"stream_event","uuid":"4ec5a3dd-4c08-4ab0-8f83-d95a4e89934e","session_id":"258fdb71-4e37-4a51-adb1-415e3ff0af9c","parent_tool_use_id":null,"event":{"type":"goal_state","goal_state":{"v":2,"goal":null,"activity":"idle"}}}
{"type":"assistant","uuid":"dbd1473b-b146-4a0d-8aed-3b85180f99fb","session_id":"258fdb71-4e37-4a51-adb1-415e3ff0af9c","parent_tool_use_id":null,"message":{"id":"dbd1473b-b146-4a0d-8aed-3b85180f99fb","type":"message","role":"assistant","model":"fake-model","content":[{"type":"text","text":"done"}],"stop_reason":null,"usage":{"input_tokens":100,"output_tokens":5,"cache_read_input_tokens":0,"total_tokens":105}}}
{"type":"result","subtype":"success","uuid":"109b3c6a-591a-4ec4-a977-09a9ca09d79b","session_id":"258fdb71-4e37-4a51-adb1-415e3ff0af9c","is_error":false,"duration_ms":279,"duration_api_ms":261,"num_turns":1,"result":"done","usage":{"input_tokens":100,"output_tokens":5,"cache_read_input_tokens":0,"total_tokens":105},"permission_denials":[]}
`

type purgeRuntimeFake struct {
	*runtimeFake
	purged []uuid.UUID
	image  string
}

func (f *purgeRuntimeFake) PurgeTaskSession(_ context.Context, _ *domain.DevMachine, image string, task uuid.UUID) error {
	f.purged, f.image = append(f.purged, task), image
	return nil
}

func TestPurgeTaskSessionRemovesOnlyTheTasksTranscripts(t *testing.T) {
	task, checkoutID := uuid.New(), uuid.New()
	volume := "workspace"
	machine := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), Status: domain.DevMachineStatusPaused, WorkspaceVolumeName: &volume}
	store := &managerStoreFake{machine: machine, checkout: &domain.DevMachineCheckout{ID: checkoutID, MachineID: machine.ID, ScopeKey: task.String()}, services: []domain.DevMachineService{{ServiceType: "terminal", ImageRef: "developer:fixture"}}}
	runtime := &purgeRuntimeFake{runtimeFake: &runtimeFake{}}
	manager := &Manager{store: store, runtime: runtime}
	require.NoError(t, manager.purgeTaskSession(context.Background(), machine, &domain.DevMachineOperation{CheckoutID: &checkoutID}))
	require.Equal(t, []uuid.UUID{task}, runtime.purged, "works while the machine is paused")
	require.Equal(t, "developer:fixture", runtime.image)
	store.checkout.ScopeKey = ""
	var terminal *terminalOperationError
	require.ErrorAs(t, manager.purgeTaskSession(context.Background(), machine, &domain.DevMachineOperation{CheckoutID: &checkoutID}), &terminal, "a manual checkout is never purged")
	require.Len(t, runtime.purged, 1)
}
