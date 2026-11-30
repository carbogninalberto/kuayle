package machine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

const machineAgent = "/usr/local/bin/kuayle-machine-agent"

var errRetryMachineLaunch = errors.New("retry machine agent launch")

func machineAgentPhase(run *domain.DevMachineAgentRun) string {
	phase := "main"
	if run.ContainerSuffix == closingSuffix {
		phase = "closing"
	}
	return domain.MachineAgentRunDir(run.ID) + "/" + phase
}

func (r *DockerRuntime) runMachineAgent(ctx context.Context, m *domain.DevMachine, run *domain.DevMachineAgentRun, checkout *domain.DevMachineCheckout, argv, env []string, secrets map[string]string, observer *AgentObserver) (result *AgentExecution, err error) {
	if m.ID != run.MachineID || m.WorkspaceID != run.WorkspaceID || m.CreatedByUserID == nil || run.RequestedByUserID == nil || *m.CreatedByUserID != *run.RequestedByUserID || !m.AgentTerminal || !m.SudoEnabled {
		return nil, fmt.Errorf("agent terminal ownership or configuration mismatch")
	}
	if run.ContainerSuffix != "" && run.ContainerSuffix != closingSuffix {
		return nil, fmt.Errorf("invalid execution phase")
	}
	cwd := "/workspace"
	if checkout != nil {
		cwd = checkout.WorkspacePath
		if checkout.WorkspaceID != m.WorkspaceID || checkout.MachineID != m.ID || cwd == "" || taskWorktree(cwd) != cwd ||
			(run.CheckoutID != nil && checkout.ID != *run.CheckoutID) || (run.TaskID != nil && checkout.ScopeKey != run.TaskID.String()) {
			return nil, fmt.Errorf("invalid agent checkout")
		}
	} else if run.TaskID != nil || run.CheckoutID != nil {
		return nil, fmt.Errorf("task checkout unavailable")
	}
	terminalName := "kuayle-" + m.RoutingKey + "-terminal"
	phase := machineAgentPhase(run)
	// Before following the process, Docker and database failures can be
	// retried from the journal, even if recording Started failed after launch.
	var terminal string
	following := false
	defer func() {
		if err == nil || errors.Is(err, ErrAgentDetached) || errors.Is(err, ErrAgentContainerGone) || errors.Is(err, errRetryMachineLaunch) {
			return
		}
		authorityLost := errors.Is(err, repository.ErrAgentTaskUnauthorized) || errors.Is(err, sql.ErrNoRows)
		if !following && !authorityLost && ctx.Err() != context.DeadlineExceeded {
			err = errors.Join(errRetryMachineLaunch, err)
			return
		}
		if terminal == "" {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, stopErr := r.execOutput(cleanup, terminal, []string{machineAgent, "stop", phase})
		err = errors.Join(err, stopErr)
	}()
	reattachOnly := observer != nil && observer.ReattachOnly
	inspected, err := r.client.ContainerInspect(ctx, terminalName, client.ContainerInspectOptions{})
	if err != nil {
		if errdefs.IsNotFound(err) && (run.StartedAt != nil || reattachOnly) {
			return nil, ErrAgentContainerGone
		}
		return nil, err
	}
	c := inspected.Container
	if c.Config == nil || !ownedByMachine(c.Config.Labels, m.ID) || c.Config.Labels["com.kuayle.workspace-id"] != m.WorkspaceID.String() || c.Config.Labels["com.kuayle.service"] != "terminal" || c.HostConfig == nil || c.HostConfig.ReadonlyRootfs {
		return nil, fmt.Errorf("agent terminal needs provisioning")
	}
	terminal = c.ID
	control := func(args ...string) (string, error) {
		return r.execOutput(ctx, terminal, append([]string{machineAgent, args[0], phase}, args[1:]...))
	}
	id, err := control("lookup")
	if err != nil {
		if (run.StartedAt != nil || reattachOnly) && r.terminalGone(ctx, terminal) {
			return nil, ErrAgentContainerGone
		}
		return nil, err
	}
	if id == "" && ((run.StartedAt != nil && run.ContainerSuffix == "") || reattachOnly) {
		return nil, ErrAgentContainerGone
	}
	authorize := func() error {
		if observer != nil && observer.Authorize != nil {
			return observer.Authorize()
		}
		return nil
	}
	if err := authorize(); err != nil {
		return nil, err
	}
	if id == "" && observer != nil && observer.PrepareCheckout != nil {
		observer.PrepareCheckout()
	}
	// A pending claim has an exec ID, but its wrapper has never admitted
	// user code. An ambiguous ExecStart response can leave either state.
	id, pending := strings.CutPrefix(id, "pending ")
	if pending && !reattachOnly {
		inspection, err := r.client.ExecInspect(ctx, id, client.ExecInspectOptions{})
		if err != nil && !errdefs.IsNotFound(err) {
			return nil, err
		}
		pending = !inspection.Running
	} else {
		pending = false
	}
	if id == "" || pending {
		environment := append(agentProxyEnvironment(m), env...)
		for k, v := range secrets {
			if !validSecretName(k) || strings.ContainsRune(v, 0) {
				return nil, fmt.Errorf("invalid agent secret")
			}
			environment = append(environment, k+"="+v)
		}
		// exec inherits the terminal image's environment, including a writable
		// workspace npm prefix. Use the pinned tools or compatible shared CLIs.
		path := "PATH=" + defaultImagePath
		for _, setting := range agentImageEnvironment(c.Config.Env) {
			if strings.HasPrefix(setting, "PATH=") {
				path = setting
				break
			}
		}
		environment = append(environment, path)
		if r.agentCLIs && r.agentCLIsFit.Load() {
			environment = withAgentCLIPath(environment)
		}
		environment = append(environment, runTmpEnvironment(phase)...)
		environment = append(environment, "KUAYLE_EXEC_SECRETS=environment", "KUAYLE_AGENT_RUN_ID="+run.ID.String(), "HOME="+phase+"/home", "GOPATH="+phase+"/home/go", "KUAYLE_LIVE_INBOX="+phase+"/inbox")
		if _, ok := secrets["KUAYLE_DOCKER_HOST"]; ok && checkout != nil && run.TaskID != nil && checkout.ScopeKey == run.TaskID.String() {
			environment = append(environment, "COMPOSE_PROJECT_NAME="+taskComposeProject(cwd))
		}
		token := uuid.NewString()
		environment = append(environment, "KUAYLE_LAUNCH_TOKEN="+token)
		created, err := r.client.ExecCreate(ctx, terminal, client.ExecCreateOptions{User: "1000:1000", WorkingDir: cwd, Env: environment, Cmd: append([]string{machineAgent, "run", phase, "/usr/bin/setsid", "/usr/local/bin/kuayle-agent-runner"}, argv...)})
		if err != nil {
			return nil, err
		}
		id, err = control("claim", created.ID, token, id)
		if err != nil {
			return nil, err
		}
		if id == created.ID {
			if err = r.writeProfileFilesInHome(ctx, terminal, run.ProfileFiles, phase+"/home"); err != nil {
				return nil, err
			}
			if agentHasLiveInbox(run) && observer != nil && observer.PrepareInbox != nil {
				if err = observer.PrepareInbox(ctx); err != nil {
					return nil, err
				}
			}
			if err = authorize(); err != nil {
				return nil, err
			}
			if _, err = r.client.ExecStart(ctx, id, client.ExecStartOptions{Detach: true}); err != nil {
				return nil, err
			}
		}
	}
	if observer != nil && observer.Started != nil {
		if err = observer.Started(terminal); err != nil {
			return nil, err
		}
	}
	following = true
	result, err = r.followMachineAgent(ctx, terminal, id, phase, observer)
	if result != nil {
		result.MemoryLimitBytes = c.HostConfig.Memory
		result.CPUMillis = c.HostConfig.NanoCPUs / 1_000_000
		if c.HostConfig.PidsLimit != nil {
			result.PidsLimit = *c.HostConfig.PidsLimit
		}
		result.MachineMemory = c.Config.Labels[resourceScopeLabel] == resourceScopeMachine
	}
	return result, err
}

func (r *DockerRuntime) terminalGone(ctx context.Context, terminal string) bool {
	inspection, err := r.client.ContainerInspect(ctx, terminal, client.ContainerInspectOptions{})
	return errdefs.IsNotFound(err) || (err == nil && inspection.Container.State != nil && !inspection.Container.State.Running)
}

type execLogStream struct {
	stream string
	offset int64
	output AgentOutput
	err    error
	buffer cappedBuffer
}

func (w *execLogStream) Write(b []byte) (int, error) {
	if w.output != nil {
		if w.err = w.output(w.stream, b); w.err != nil {
			return 0, w.err
		}
	} else {
		_, _ = w.buffer.Write(b)
	}
	w.offset += int64(len(b))
	return len(b), nil
}

func (r *DockerRuntime) readMachineLogs(ctx context.Context, terminal, phase string, out, stderr *execLogStream) error {
	created, err := r.client.ExecCreate(ctx, terminal, client.ExecCreateOptions{User: "1000:1000", AttachStdout: true, AttachStderr: true, Cmd: []string{machineAgent, "follow", phase, strconv.FormatInt(out.offset, 10), strconv.FormatInt(stderr.offset, 10)}})
	if err != nil {
		return err
	}
	attached, err := r.client.ExecAttach(ctx, created.ID, client.ExecAttachOptions{})
	if err != nil {
		return err
	}
	defer attached.Close()
	defer context.AfterFunc(ctx, attached.Close)()
	_, err = stdcopy.StdCopy(out, stderr, attached.Reader)
	return err
}

func (r *DockerRuntime) followMachineAgent(ctx context.Context, terminal, id, phase string, observer *AgentObserver) (*AgentExecution, error) {
	follow, cancel := context.WithCancel(ctx)
	defer cancel()
	var detach <-chan struct{}
	out, stderr := execLogStream{stream: "stdout", buffer: newCappedBuffer(maxCapturedLogBytes)}, execLogStream{stream: "stderr", buffer: newCappedBuffer(maxCapturedLogBytes)}
	if observer != nil {
		out.output, stderr.output = observer.Output, observer.Output
		detach = observer.Detach
	}
	if detach != nil {
		go func() {
			select {
			case <-detach:
				cancel()
			case <-follow.Done():
			}
		}()
	}
	for {
		_ = r.readMachineLogs(follow, terminal, phase, &out, &stderr)
		select {
		case <-detach:
			return nil, ErrAgentDetached
		default:
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if out.err != nil || stderr.err != nil {
			return nil, errors.Join(out.err, stderr.err)
		}
		status, statusErr := r.execOutput(follow, terminal, []string{machineAgent, "status", phase})
		if statusErr == nil && status != "" {
			var code int
			var nOut, nErr int64
			if _, err := fmt.Sscan(status, &code, &nOut, &nErr); err != nil || code < 0 || code > 255 || nOut < out.offset || nErr < stderr.offset {
				return nil, fmt.Errorf("invalid agent exit record")
			}
			if nOut == out.offset && nErr == stderr.offset {
				return &AgentExecution{ContainerID: terminal, ExitCode: code, Stdout: out.buffer.String(), Stderr: stderr.buffer.String()}, nil
			}
		} else if statusErr == nil {
			inspection, err := r.client.ExecInspect(follow, id, client.ExecInspectOptions{})
			if errdefs.IsNotFound(err) || (err == nil && !inspection.Running) {
				// The receipt may have appeared between reading status and inspect.
				last, err := r.execOutput(follow, terminal, []string{machineAgent, "status", phase})
				if err == nil && last == "" {
					// A delayed wrapper can exit after its pending claim was
					// replaced. The winning lease still owns this phase.
					claim, err := r.execOutput(follow, terminal, []string{machineAgent, "lookup", phase})
					if err != nil {
						return nil, errors.Join(errRetryMachineLaunch, err)
					}
					current, pending := strings.CutPrefix(claim, "pending ")
					if current != "" && (current != id || pending && (observer == nil || !observer.ReattachOnly)) {
						return nil, errRetryMachineLaunch
					}
					return nil, ErrAgentContainerGone
				}
			}
		} else if r.terminalGone(follow, terminal) {
			return nil, ErrAgentContainerGone
		}
		// A dropped reader cannot restart user code. Resume at the last bytes
		// accepted by the parser. A fresh manager starts with empty offsets.
		select {
		case <-time.After(250 * time.Millisecond):
		case <-follow.Done():
		}
	}
}

// A paused terminal retains its processes. Restore its paused state after
// signalling the two phases, just as closing an interactive tmux session does.
func (r *DockerRuntime) stopMachineAgentGroups(ctx context.Context, terminal container.Summary, run *domain.DevMachineAgentRun) (resultErr error) {
	switch terminal.State {
	case container.StatePaused:
		if _, err := r.client.ContainerUnpause(ctx, terminal.ID, client.ContainerUnpauseOptions{}); err != nil {
			return err
		}
		defer func() {
			restore, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			_, err := r.client.ContainerPause(restore, terminal.ID, client.ContainerPauseOptions{})
			resultErr = errors.Join(resultErr, err)
		}()
	case container.StateRunning:
	default:
		return nil
	}
	for _, suffix := range []string{"", closingSuffix} {
		phase := *run
		phase.ContainerSuffix = suffix
		_, err := r.execOutput(ctx, terminal.ID, []string{machineAgent, "stop", machineAgentPhase(&phase)})
		resultErr = errors.Join(resultErr, err)
	}
	return resultErr
}

// A stopped terminal cannot service exec. Its workspace journal is collected
// on the next start, after checking the persisted outcome of each run.
type machineJournalRuntime interface {
	MachineJournals(context.Context, string) ([]uuid.UUID, error)
	RemoveMachineJournal(context.Context, string, uuid.UUID) error
}

func (r *DockerRuntime) MachineJournals(ctx context.Context, terminal string) ([]uuid.UUID, error) {
	out, err := r.execOutput(ctx, terminal, []string{"/bin/sh", "-c", `for d in /workspace/.kuayle/tmp/agent-*; do [ ! -d "$d" ] || echo "${d##*/agent-}"; done`})
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, line := range strings.Fields(out) {
		if id, err := uuid.Parse(line); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (r *DockerRuntime) RemoveMachineJournal(ctx context.Context, terminal string, runID uuid.UUID) error {
	// sudo-installed files and read-only tool caches can require root for removal.
	_, err := r.execOutputAs(ctx, terminal, []string{"/bin/sh", "-ec", `[ ! -L /workspace/.kuayle ] && [ ! -L /workspace/.kuayle/tmp ] || exit 1
for phase in "$1/main" "$1/closing"; do
  if [ -f "$phase/group" ] && [ ! -f "$phase/exit" ]; then /usr/local/bin/kuayle-machine-agent stop "$phase"; fi
done
exec /bin/rm -rf --one-file-system -- "$1"`, "kuayle-remove-agent", domain.MachineAgentRunDir(runID)}, "0:0")
	if err != nil {
		state, inspectErr := r.client.ContainerInspect(ctx, terminal, client.ContainerInspectOptions{})
		if errdefs.IsNotFound(inspectErr) || (inspectErr == nil && state.Container.State != nil && (!state.Container.State.Running || state.Container.State.Paused)) {
			return nil
		}
	}
	return err
}
