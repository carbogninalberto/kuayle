package machine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
	"github.com/stretchr/testify/require"
)

type machineExecFake struct {
	machine *domain.DevMachine
	logExecClient
	launches    []client.ExecCreateOptions
	commands    [][]string
	claimed     map[string]string
	exit        string
	splitStream bool
}

func (f *machineExecFake) ContainerInspect(ctx context.Context, id string, opt client.ContainerInspectOptions) (client.ContainerInspectResult, error) {
	labels := machineLabels(f.machine)
	labels["com.kuayle.service"] = "terminal"
	return client.ContainerInspectResult{Container: container.InspectResponse{ID: "terminal", HostConfig: &container.HostConfig{}, Config: &container.Config{Labels: labels}, State: &container.State{Running: true}}}, nil
}
func (f *machineExecFake) ExecCreate(ctx context.Context, id string, opt client.ExecCreateOptions) (client.ExecCreateResult, error) {
	f.commands = append(f.commands, opt.Cmd)
	f.stdout = ""
	switch opt.Cmd[1] {
	case "lookup":
		f.stdout = f.claimed[opt.Cmd[2]]
	case "claim":
		f.claimed[opt.Cmd[2]] = opt.Cmd[3]
		f.stdout = opt.Cmd[3]
	case "run":
		f.launches = append(f.launches, opt)
		return client.ExecCreateResult{ID: fmt.Sprint(len(f.launches))}, nil
	case "follow":
		f.stdout = "line\n"
		f.stderr = "warning\n"
		if f.splitStream {
			if opt.Cmd[3] == "0" {
				f.stdout, f.stderr = "li", ""
			} else {
				f.stdout = "ne\n"
			}
		}
	case "status":
		if f.exit != "" {
			f.stdout = f.exit + " 5 8"
		}
		f.stderr = ""
	}
	return f.logExecClient.ExecCreate(ctx, id, opt)
}
func (f *machineExecFake) ExecStart(context.Context, string, client.ExecStartOptions) (client.ExecStartResult, error) {
	return client.ExecStartResult{}, nil
}

func TestMachineAgentExecAndReplay(t *testing.T) {
	m := &domain.DevMachine{ID: uuid.New(), WorkspaceID: uuid.New(), RoutingKey: "0123456789abcdef0123", AgentTerminal: true}
	p := &domain.DevMachineAgentProvider{ProviderID: "codex"}
	u := uuid.New()
	m.CreatedByUserID = &u
	task := uuid.New()
	run := &domain.DevMachineAgentRun{ID: uuid.New(), MachineID: m.ID, WorkspaceID: m.WorkspaceID, RequestedByUserID: &u, TaskID: &task, Mode: "autonomous", Execution: "machine", CommandArgv: json.RawMessage(`["codex","a prompt"]`), CommandEnvironment: json.RawMessage(`{"CI":"true"}`)}
	checkout := &domain.DevMachineCheckout{MachineID: m.ID, WorkspaceID: m.WorkspaceID, WorkspacePath: "/workspace/tasks/test-1", ScopeKey: task.String()}
	fake := &machineExecFake{machine: m, claimed: map[string]string{}, exit: "0"}
	rt := &DockerRuntime{client: fake}
	var lines []string
	observer := &AgentObserver{Output: func(s string, b []byte) error { lines = append(lines, s+" "+string(b)); return nil }}
	for _, phase := range []string{"", closingSuffix} {
		run.ContainerSuffix = phase
		exec, err := rt.RunAgent(context.Background(), m, run, p, checkout, map[string]string{"TOKEN": "only-this-run"}, observer)
		require.NoError(t, err)
		require.Zero(t, exec.ExitCode)
		opt := fake.launches[len(fake.launches)-1]
		require.Equal(t, "1000:1000", opt.User)
		require.Equal(t, checkout.WorkspacePath, opt.WorkingDir)
		require.Contains(t, opt.Env, "TOKEN=only-this-run")
		require.Contains(t, opt.Env, "CI=true")
		require.Contains(t, opt.Cmd, "/usr/bin/setsid")
		require.Contains(t, opt.Cmd, "/usr/local/bin/kuayle-agent-runner")
		require.NotContains(t, strings.Join(opt.Cmd, " "), "only-this-run")
		require.True(t, slices.ContainsFunc(opt.Env, func(v string) bool {
			return strings.HasPrefix(v, "HOME=/workspace/.kuayle/tmp/agent-"+run.ID.String()+"/")
		}))
	}
	require.NotEqual(t, fake.launches[0].Cmd[2], fake.launches[1].Cmd[2])
	run.ContainerSuffix = ""
	now := time.Now()
	run.StartedAt = &now
	fake.exit = "137"
	lines = nil
	exec, err := (&DockerRuntime{client: fake}).RunAgent(context.Background(), m, run, p, checkout, nil, observer)
	require.NoError(t, err)
	require.Equal(t, 137, exec.ExitCode)
	require.Equal(t, []string{"stdout line\n", "stderr warning\n"}, lines)
	require.Len(t, fake.launches, 2)
	fake.splitStream = true
	var records []string
	parser := newAgentOutputBuffer(map[string]string{"secret": "line"}, func(stream string, seq int64, key, content string, cut bool) error {
		records = append(records, content)
		return nil
	})
	_, err = rt.RunAgent(context.Background(), m, run, p, checkout, nil, &AgentObserver{Output: parser.Write})
	require.NoError(t, err)
	require.NoError(t, parser.Finish())
	require.Contains(t, records, "[REDACTED]\n")
	require.Contains(t, fake.commands, []string{machineAgent, "follow", machineAgentPhase(run), "2", "0"})
	require.Len(t, fake.launches, 2)
	// Docker lost the exec on restart, but its claim survived on the volume.
	fake.exit, fake.splitStream = "", false
	_, err = rt.RunAgent(context.Background(), m, run, p, checkout, nil, observer)
	require.ErrorIs(t, err, ErrAgentContainerGone)
	require.Len(t, fake.launches, 2)
	fake.claimed = map[string]string{}
	_, err = rt.RunAgent(context.Background(), m, run, p, checkout, nil, observer)
	require.ErrorIs(t, err, ErrAgentContainerGone)
	run.ContainerSuffix = closingSuffix
	_, err = rt.RunAgent(context.Background(), m, run, p, checkout, nil, &AgentObserver{ReattachOnly: true})
	require.ErrorIs(t, err, ErrAgentContainerGone)
	require.Len(t, fake.launches, 2)
	for _, cmd := range fake.commands {
		require.NotContains(t, strings.Join(cmd, " "), "/run/kuayle-secrets")
	}
}
func TestAgentTerminalResources(t *testing.T) {
	m := &domain.DevMachine{AgentTerminal: true, PidsLimit: 4096, MemoryMB: 4096}
	for docker, share := range map[bool]int64{false: 90, true: 55} {
		t.Run(strconv.FormatBool(docker), func(t *testing.T) {
			host := (&DockerRuntime{}).secureHostConfig(m, "terminal", "net", "vol", docker)
			require.False(t, host.ReadonlyRootfs)
			require.NotContains(t, host.SecurityOpt, "no-new-privileges=true")
			require.Equal(t, share, containerSharePercent(m, "terminal", docker))
			require.GreaterOrEqual(t, *host.PidsLimit, int64(4096))
		})
	}
}

func (f *machineExecFake) NetworkList(context.Context, client.NetworkListOptions) (client.NetworkListResult, error) {
	return client.NetworkListResult{}, nil
}
func (f *machineExecFake) VolumeList(context.Context, client.VolumeListOptions) (client.VolumeListResult, error) {
	return client.VolumeListResult{}, nil
}
func TestCancelMachineAgentStopsOnlyItsGroups(t *testing.T) {
	run := domain.DevMachineAgentRun{Execution: "machine", ID: uuid.New(), WorkspaceID: uuid.New(), MachineID: uuid.New()}
	labels := machineLabels(&domain.DevMachine{ID: run.MachineID, WorkspaceID: run.WorkspaceID})
	labels["com.kuayle.service"] = "terminal"
	fake := &machineExecFake{}
	fake.dockerClientFake = &dockerClientFake{containers: []container.Summary{{ID: "terminal", State: container.StateRunning, Labels: labels}}}
	require.NoError(t, (&DockerRuntime{client: fake}).CancelAgent(context.Background(), &run))
	main := machineAgentPhase(&run)
	run.ContainerSuffix = closingSuffix
	require.Equal(t, [][]string{{machineAgent, "stop", main}, {machineAgent, "stop", machineAgentPhase(&run)}}, fake.commands)
	require.Equal(t, "terminal", fake.target)
}
