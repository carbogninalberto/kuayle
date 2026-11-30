package machine

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/containerd/errdefs"
	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
	log "github.com/sirupsen/logrus"
)

// The live channel lets the task's owner (or the orchestrator acting for
// them) reach a running attempt. While the attempt runs, the manager writes
// each message as <seq>.json and collects the outbox. Machine execs use a
// directory in their main phase. Container-backed runs mount a read-only
// volume which the manager fills through a stopped writer container.

// liveChannelInterval is how often a running attempt's inbox and outbox are
// synchronized.
const liveChannelInterval = 5 * time.Second

const liveInboxService = "agent-inbox"

// errLiveInboxUnavailable reports an attempt without an inbox (yet).
var errLiveInboxUnavailable = errors.New("live inbox is unavailable")

// liveInboxRuntime is implemented by runtimes that give attempts an inbox.
type liveInboxRuntime interface {
	WriteLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, files []domain.AgentLiveInboxFile) error
	CloseLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun) error
}

// liveReplyGrace is how long before the harness exited an inbox message may
// have been written and still not been read: it is queued again instead.
const liveReplyGrace = 20 * time.Second

// liveReplyStore knows which of an attempt's messages still owe a reply.
type liveReplyStore interface {
	UnansweredLiveMessages(ctx context.Context, run uuid.UUID) ([]int64, error)
	SettleLiveMessages(ctx context.Context, run uuid.UUID, unread time.Time) ([]int64, error)
}

type liveInboxStore interface {
	PendingLiveMessages(ctx context.Context, run uuid.UUID) ([]domain.AgentLiveMessage, error)
	MarkLiveMessagesDelivered(ctx context.Context, run uuid.UUID, ids []uuid.UUID) (int, error)
}

// startLiveChannel synchronizes the run's inbox and the machine's outboxes
// until ctx ends or the returned stop is called; stop waits for the loop.
func (m *Manager) startLiveChannel(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun) func() {
	interval := m.liveInterval
	if interval <= 0 {
		interval = liveChannelInterval
	}
	loopCtx, cancel := context.WithCancel(ctx)
	var done sync.WaitGroup
	done.Add(1)
	go func() {
		defer done.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		// What the inbox last said the attempt still owes a reply to.
		owed := ""
		for {
			select {
			case <-loopCtx.Done():
				return
			case <-ticker.C:
			}
			tickCtx, cancelTick := context.WithTimeout(loopCtx, 15*time.Second)
			if services, err := m.store.ListServices(tickCtx, machine.WorkspaceID, machine.ID); err == nil {
				m.collectOutbox(tickCtx, machine, services)
			}
			if err := m.deliverLiveInbox(tickCtx, machine, run); err != nil && !errors.Is(err, errLiveInboxUnavailable) && tickCtx.Err() == nil {
				log.WithFields(log.Fields{"machine_id": machine.ID, "agent_run_id": run.ID, "event_type": "agent_live_messages.deliver"}).WithError(err).Warn("live messages could not be delivered")
			}
			if written, err := m.writeUnanswered(tickCtx, machine, run, owed); err == nil {
				owed = written
			} else if !errors.Is(err, errLiveInboxUnavailable) && tickCtx.Err() == nil {
				log.WithFields(log.Fields{"machine_id": machine.ID, "agent_run_id": run.ID, "event_type": "agent_live_messages.unanswered"}).WithError(err).Warn("unanswered live messages could not be listed")
			}
			cancelTick()
		}
	}()
	return func() {
		cancel()
		done.Wait()
	}
}

// Write the image bytes before the message that names them becomes visible.
// Copy one bounded object at a time, including when replaying a prompt batch.
func (m *Manager) writeLiveImage(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, image domain.ConversationAttachment) error {
	writer, ok := m.runtime.(liveInboxRuntime)
	if !ok || m.attachmentFiles == nil {
		return errLiveInboxUnavailable
	}
	if _, ok := domain.ConversationAttachmentTypes[image.ContentType]; !ok || image.ID == uuid.Nil {
		return fmt.Errorf("invalid live image")
	}
	data, err := m.readAttachment(ctx, image.StorageKey, image.Size)
	if err != nil {
		return err
	}
	return writer.WriteLiveInbox(ctx, machine, run, []domain.AgentLiveInboxFile{{Name: image.InboxName(), Data: data}})
}

// deliverLiveInbox writes the run's queued messages to its inbox, then marks
// them delivered. A failed mark leaves them queued; rewriting the same
// <seq>.json is harmless because the reader tracks sequence numbers.
func (m *Manager) deliverLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun) error {
	runtime, ok := m.runtime.(liveInboxRuntime)
	store, recording := m.store.(liveInboxStore)
	if !ok || !recording {
		return nil
	}
	messages, err := store.PendingLiveMessages(ctx, run.ID)
	if err != nil || len(messages) == 0 {
		return err
	}
	files := make([]domain.AgentLiveInboxFile, 0, len(messages))
	ids := make([]uuid.UUID, 0, len(messages))
	for _, message := range messages {
		var available []domain.ConversationAttachment
		for _, image := range message.Attachments {
			err := m.writeLiveImage(ctx, machine, run, image)
			if errors.Is(err, errStoredAttachmentUnavailable) {
				continue
			}
			if err != nil {
				return err
			}
			available = append(available, image)
		}
		if len(available) < len(message.Attachments) {
			message.Attachments = available
			message.Body = strings.TrimSpace(message.Body + "\n[One or more attached images are unavailable.]")
		}
		inbox := domain.AgentLiveInboxPath
		if run.Execution == "machine" {
			inbox = domain.MachineLiveInbox(run.ID)
		}
		file, err := message.InboxFileAt(inbox)
		if err != nil {
			return err
		}
		files = append(files, file)
		ids = append(ids, message.ID)
	}
	if err = runtime.WriteLiveInbox(ctx, machine, run, files); err != nil {
		return err
	}
	delivered, err := store.MarkLiveMessagesDelivered(ctx, run.ID, ids)
	if delivered > 0 {
		_ = m.createEvent(ctx, machine, &run.ID, "agent", "agent_live_messages.delivered", map[string]any{"count": delivered})
	}
	return err
}

// writeUnanswered keeps the inbox's list of the messages the attempt still
// owes a reply to (domain.AgentLiveUnansweredFile) current: Claude Code's
// Stop hook reads it and does not let the agent stop while it names one. The
// outbox was collected just before, so a reply written meanwhile counts. It
// returns what the file now says; last is what it said before.
func (m *Manager) writeUnanswered(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, last string) (string, error) {
	runtime, ok := m.runtime.(liveInboxRuntime)
	store, recording := m.store.(liveReplyStore)
	if !ok || !recording {
		return last, nil
	}
	seqs, err := store.UnansweredLiveMessages(ctx, run.ID)
	if err != nil {
		return last, err
	}
	if seqs == nil {
		seqs = []int64{}
	}
	data, err := json.Marshal(map[string][]int64{"unanswered": seqs})
	if err != nil {
		return last, err
	}
	// An attempt that never owed a reply gets no file.
	if string(data) == last || (last == "" && len(seqs) == 0) {
		return last, nil
	}
	if err = runtime.WriteLiveInbox(ctx, machine, run, []domain.AgentLiveInboxFile{{Name: domain.AgentLiveUnansweredFile, Data: data}}); err != nil {
		return last, err
	}
	return string(data), nil
}

// liveCollectFailedNote is what an attempt's result says when Kuayle could
// not read the agent's last messages: a reply may exist that nobody saw.
const liveCollectFailedNote = "Kuayle could not collect the agent's messages when the attempt ended, so a reply the agent wrote may be missing. This is a problem on Kuayle's side, not the agent's."

// liveReplySettlement is what is known about an ended attempt's replies.
type liveReplySettlement struct {
	// unanswered are the messages it received and never replied to.
	unanswered []int64
	// unknown: the agent's last messages could not be collected, so whether
	// it replied is not known and nothing is said to be unanswered.
	unknown bool
	// notes are for the attempt's result.
	notes []string
}

// settleReplies closes the ended attempt's side of the live channel, once
// its outbox was collected (collected says whether that worked; exited is
// when the harness exited). A message that reached the inbox just before the
// harness exited is queued again either way. Which messages the attempt
// received and never replied to is decided only when the collection worked:
// otherwise a reply may exist unseen, so nothing is concluded. What is
// unanswered here is asked for in the attempt's closing continuation
// (settleClosing), and looked at again after it (repliesAfterClosing).
func (m *Manager) settleReplies(ctx context.Context, run *domain.DevMachineAgentRun, exited time.Time, collected bool) liveReplySettlement {
	store, ok := m.store.(liveReplyStore)
	if !ok || run.Mode == "interactive" {
		return liveReplySettlement{}
	}
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	unanswered, err := store.SettleLiveMessages(settleCtx, run.ID, exited.Add(-liveReplyGrace))
	if err != nil {
		log.WithFields(log.Fields{"agent_run_id": run.ID, "event_type": "agent_live_messages.settle"}).WithError(err).Warn("live messages could not be settled")
		return liveReplySettlement{unknown: !collected}
	}
	if !collected {
		// Only an attempt that owes a reply has one that could be missing.
		return liveReplySettlement{unknown: len(unanswered) > 0}
	}
	return liveReplySettlement{unanswered: unanswered}
}

// repliesAfterClosing looks again once the closing continuation ran and its
// outbox was collected (collected): what is still unanswered, or unknown
// when that collection failed.
func (m *Manager) repliesAfterClosing(ctx context.Context, run *domain.DevMachineAgentRun, collected bool) liveReplySettlement {
	store, ok := m.store.(liveReplyStore)
	if !ok {
		return liveReplySettlement{}
	}
	if !collected {
		return liveReplySettlement{unknown: true}
	}
	againCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	unanswered, err := store.UnansweredLiveMessages(againCtx, run.ID)
	if err != nil {
		log.WithFields(log.Fields{"agent_run_id": run.ID, "event_type": "agent_live_messages.settle"}).WithError(err).Warn("live messages could not be settled")
		return liveReplySettlement{}
	}
	return liveReplySettlement{unanswered: unanswered}
}

// closeLiveInbox removes the run's inbox writer once the attempt ended.
func (m *Manager) closeLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun) {
	runtime, ok := m.runtime.(liveInboxRuntime)
	if !ok {
		return
	}
	if err := runtime.CloseLiveInbox(ctx, machine, run); err != nil && ctx.Err() == nil {
		log.WithFields(log.Fields{"machine_id": machine.ID, "agent_run_id": run.ID}).WithError(err).Warn("live inbox could not be closed")
	}
}

func liveInboxName(machine *domain.DevMachine, run *domain.DevMachineAgentRun) string {
	return "kuayle-" + machine.RoutingKey + "-inbox-" + run.ID.String()
}

func liveInboxLabels(machine *domain.DevMachine, run *domain.DevMachineAgentRun) map[string]string {
	labels := machineLabels(machine)
	labels["com.kuayle.service"] = liveInboxService
	labels["com.kuayle.agent-run-id"] = run.ID.String()
	return labels
}

func ownedLiveInbox(labels map[string]string, machine *domain.DevMachine, run *domain.DevMachineAgentRun) bool {
	return ownedByMachine(labels, machine.ID) && labels["com.kuayle.service"] == liveInboxService && labels["com.kuayle.agent-run-id"] == run.ID.String()
}

// liveInboxMount is the agent container's read-only view of its inbox.
func liveInboxMount(machine *domain.DevMachine, run *domain.DevMachineAgentRun) mount.Mount {
	return mount.Mount{
		Type: mount.TypeVolume, Source: liveInboxName(machine, run), Target: domain.AgentLiveInboxPath, ReadOnly: true,
		VolumeOptions: &mount.VolumeOptions{NoCopy: true},
	}
}

// prepareLiveInbox creates the run's inbox volume and its writer container
// (created, never started: Docker copies into a stopped container's
// volumes). An existing writer must belong to the run.
func (r *DockerRuntime) prepareLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, imageRef string) error {
	name, labels := liveInboxName(machine, run), liveInboxLabels(machine, run)
	created, err := r.client.VolumeCreate(ctx, client.VolumeCreateOptions{Name: name, Driver: "local", Labels: labels})
	if err != nil {
		return fmt.Errorf("create live inbox volume: %w", err)
	}
	if !ownedLiveInbox(created.Volume.Labels, machine, run) {
		return fmt.Errorf("live inbox volume %s ownership does not match the run", name)
	}
	if inspection, err := r.client.ContainerInspect(ctx, name, client.ContainerInspectOptions{}); err == nil {
		if !ownedLiveInbox(inspection.Container.Config.Labels, machine, run) {
			return fmt.Errorf("live inbox writer %s ownership does not match the run", name)
		}
		return nil
	} else if !errdefs.IsNotFound(err) {
		return err
	}
	_, err = r.client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config: &container.Config{Image: imageRef, Entrypoint: []string{"/bin/true"}, Labels: labels, NetworkDisabled: true},
		HostConfig: &container.HostConfig{
			NetworkMode: "none", ReadonlyRootfs: true, CapDrop: []string{"ALL"}, SecurityOpt: []string{"no-new-privileges=true"},
			LogConfig: boundedLogConfig(),
			Mounts:    []mount.Mount{{Type: mount.TypeVolume, Source: name, Target: "/inbox", VolumeOptions: &mount.VolumeOptions{NoCopy: true}}},
		},
		Name: name,
	})
	if err != nil {
		_, _ = r.client.VolumeRemove(context.WithoutCancel(ctx), name, client.VolumeRemoveOptions{})
		return fmt.Errorf("create live inbox writer: %w", err)
	}
	return nil
}

// WriteLiveInbox delivers each file into this attempt's inbox.
func (r *DockerRuntime) WriteLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, files []domain.AgentLiveInboxFile) error {
	if len(files) == 0 {
		return nil
	}
	if run.Execution == "machine" {
		for _, file := range files {
			if file.Name == "" || file.Name == "." || file.Name == ".." || strings.ContainsAny(file.Name, "/\\\x00") {
				return fmt.Errorf("invalid inbox filename")
			}
			cmd := []string{"/bin/sh", "-ec", `umask 077; cd "$1"; tmp=$(mktemp .delivery.XXXXXXXX); trap 'rm -f "$tmp"' EXIT; cat > "$tmp"; mv -f "$tmp" "$2"`, "write-inbox", domain.MachineLiveInbox(run.ID), file.Name}
			if err := r.execWithInput(ctx, "kuayle-"+machine.RoutingKey+"-terminal", cmd, string(file.Data)); err != nil {
				return err
			}
		}
		return nil
	}
	name := liveInboxName(machine, run)
	inspection, err := r.client.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if errdefs.IsNotFound(err) {
		return errLiveInboxUnavailable
	}
	if err != nil {
		return err
	}
	if !ownedLiveInbox(inspection.Container.Config.Labels, machine, run) {
		return fmt.Errorf("live inbox writer %s ownership does not match the run", name)
	}
	archive, err := liveInboxArchive(files, time.Now())
	if err != nil {
		return err
	}
	_, err = r.client.CopyToContainer(ctx, inspection.Container.ID, client.CopyToContainerOptions{DestinationPath: "/inbox", Content: bytes.NewReader(archive)})
	return err
}

func liveInboxArchive(files []domain.AgentLiveInboxFile, now time.Time) ([]byte, error) {
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	for _, file := range files {
		if err := writer.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: file.Name, Mode: 0o644, Size: int64(len(file.Data)), ModTime: now, Format: tar.FormatPAX}); err != nil {
			return nil, err
		}
		if _, err := writer.Write(file.Data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// CloseLiveInbox removes the run's writer and, once no container uses it,
// the inbox volume; an ended agent container keeps it until it is removed
// with the run (CancelAgent) or the machine (Teardown).
func (r *DockerRuntime) CloseLiveInbox(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun) error {
	if run.Execution == "machine" {
		return nil // Collected with the journal after settlement.
	}
	name := liveInboxName(machine, run)
	inspection, err := r.client.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err == nil {
		if !ownedLiveInbox(inspection.Container.Config.Labels, machine, run) {
			return fmt.Errorf("live inbox writer %s ownership does not match the run", name)
		}
		if _, err = r.client.ContainerRemove(ctx, inspection.Container.ID, client.ContainerRemoveOptions{Force: true}); err != nil && !errdefs.IsNotFound(err) {
			return err
		}
	} else if !errdefs.IsNotFound(err) {
		return err
	}
	if _, err = r.client.VolumeRemove(ctx, name, client.VolumeRemoveOptions{}); err != nil && !errdefs.IsNotFound(err) && !errdefs.IsConflict(err) {
		return err
	}
	return nil
}

// removeLiveInboxVolumes removes the inbox volumes matching filter, once the
// containers using them are gone. Only volumes of the machine are removed.
func (r *DockerRuntime) removeLiveInboxVolumes(ctx context.Context, filter string, machineID uuid.UUID) error {
	volumes, err := r.client.VolumeList(ctx, client.VolumeListOptions{Filters: make(client.Filters).Add("label", filter).Add("label", "com.kuayle.service="+liveInboxService)})
	if err != nil {
		return err
	}
	var failures []error
	for _, item := range volumes.Items {
		if !ownedByMachine(item.Labels, machineID) || item.Labels["com.kuayle.service"] != liveInboxService {
			failures = append(failures, fmt.Errorf("volume %s ownership does not match", item.Name))
			continue
		}
		if _, err := r.client.VolumeRemove(ctx, item.Name, client.VolumeRemoveOptions{Force: true}); err != nil && !errdefs.IsNotFound(err) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

var (
	_ liveInboxRuntime = (*DockerRuntime)(nil)
	_ liveInboxStore   = (*repository.DevMachineRepository)(nil)
	_ liveReplyStore   = (*repository.DevMachineRepository)(nil)
)
