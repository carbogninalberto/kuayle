package machine

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/agent"
	"github.com/kuayle/kuayle-backend/internal/domain"
	cryptoutil "github.com/kuayle/kuayle-backend/pkg/crypto"
	log "github.com/sirupsen/logrus"
)

// The closing continuation asks an attempt that concluded with something
// still missing for exactly those things, in its own session, once.
//
//	asked, reply, err := m.askToClose(ctx, attempt, []domain.ClosingAsk{...})
//
// It is one place on purpose: every reason to ask an agent for something
// before its step closes (a notebook update, a reply to a message from the
// task's owner, a plan too long to hand on whole) adds a domain.ClosingAsk to
// the list instead of a continuation of its own, so an attempt is continued
// at most once whatever is missing. settleClosing builds that list when a run
// ends: it decides what is missing before the call, and looks again after it;
// the continuation never decides the attempt's outcome. The plan ask is the
// only one whose reply Kuayle reads: when the agent answers with a shorter
// plan that fits, that plan is the one the attempt hands on.
//
// What it guarantees:
//   - same session: the attempt's own harness session is continued (Claude
//     Code with --resume, Codex with "exec resume", OpenCode, Qwen Code,
//     Kimi and Goose by their own flags), from the command line stored when
//     the run was created. A harness without one (Crush) is not asked;
//   - once: closing_asked_at is taken before the container starts, so a
//     manager that restarts does not ask again;
//   - bounded: closingTimeout, never past closingMargin before the
//     attempt's own time limit (the run is still recorded as running, and a
//     run past its limit is killed and marked as timed out), skipped when
//     less than closingMinimum would be left; one short prompt
//     (domain.ClosingPrompt);
//   - contained: it is a second exec phase or dedicated container under
//     the same run and
//     authorization, without the live inbox. Its output is not the
//     attempt's: summary and logs stay those of the work, except for a
//     rewritten plan that fits. What its harness reported it spent is
//     added to the run's usage;
//   - recovery: a claimed exec replays its closing journal. A legacy closing
//     container is removed by its exact name. Neither path repeats the ask;
//   - handed over: a stopping manager starts no continuation; it hands the
//     operation over before taking the mark, so the next manager asks.

// closingTimeout bounds the closing continuation. It also ends
// closingMargin before the attempt's own time limit, which leaves room to
// collect the outbox and record the result, and it is not started with less
// than closingMinimum left: it must never turn an attempt that ended well
// into one that timed out.
const (
	closingTimeout = 5 * time.Minute
	closingMargin  = time.Minute
	closingMinimum = 30 * time.Second
)

// closingSuffix names the continuation's container after the run's own.
const closingSuffix = "-closing"

// closingAttempt is the finished attempt a closing continuation continues.
type closingAttempt struct {
	machine  *domain.DevMachine
	run      *domain.DevMachineAgentRun
	provider *domain.DevMachineAgentProvider
	checkout *domain.DevMachineCheckout
	secrets  *domain.AgentRunSecretSnapshot
	// deadline is the attempt's own time limit; without one nothing is asked.
	deadline time.Time
}

// closingEnd is when a continuation started now must end, and whether there
// is enough time left to start one.
func closingEnd(deadline time.Time) (time.Time, bool) {
	end := deadline.Add(-closingMargin)
	if latest := time.Now().Add(closingTimeout); latest.Before(end) {
		end = latest
	}
	return end, !deadline.IsZero() && time.Until(end) >= closingMinimum
}

// closingDeadline is the attempt's time limit for its closing continuation:
// the earlier of the limit the manager is running it under (limit) and the
// one counted from when the attempt started, which is what the timeout sweep
// uses. They differ after a manager restart, when limit starts over.
func closingDeadline(run *domain.DevMachineAgentRun, limit time.Time) time.Time {
	if run.StartedAt == nil || run.MaxRuntimeSeconds <= 0 {
		return limit
	}
	recorded := run.StartedAt.Add(time.Duration(run.MaxRuntimeSeconds) * time.Second)
	if limit.IsZero() || recorded.Before(limit) {
		return recorded
	}
	return limit
}

// removeClosingContainer removes the continuation's container of the run by
// its exact name, never the attempt's own.
func (m *Manager) removeClosingContainer(ctx context.Context, attempt closingAttempt) {
	runtime, ok := m.runtime.(closingRuntime)
	if !ok {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := runtime.RemoveClosingContainer(cleanupCtx, attempt.machine, attempt.run, closingSuffix); err != nil {
		log.WithFields(log.Fields{"machine_id": attempt.machine.ID, "agent_run_id": attempt.run.ID}).WithError(err).Warn("the closing continuation's container could not be removed")
	}
}

// closingState is what the end of a run knows when it settles what is
// missing: the machine's services and how collecting the outbox went, when
// the harness exited, how the attempt ended (concluded: it did not fail;
// succeeded: it ended well), whether it left the worktree unchanged, whether
// it is a planning step whose plan was too long to hand on (planTooLong), and
// how to parse the reply of the shortened plan (parseReply).
type closingState struct {
	services     []domain.DevMachineService
	collectErr   error
	exited       time.Time
	concluded    bool
	succeeded    bool
	unchangedRun func() bool
	planTooLong  bool
	parseReply   func(stdout, stderr string) agent.RunResult
	// summary is the attempt's final message, which may carry a verdict.
	summary string
}

// closingSettlement is what was still missing when the attempt closed. plan
// is the shortened plan to use instead of a truncated one, empty when none;
// usage is what the continuation's harness reported it spent.
type closingSettlement struct {
	replies              liveReplySettlement
	notebookNotCollected bool
	plan                 string
	usage                agent.Usage
}

// closingReply is what the continuation wrote, kept only when an ask is
// answered with its final message. complete is false when the stream did not
// reach the result parser whole (a line was too long to keep, or was still
// open when the continuation ended). usage is what its harness reported it
// spent, read whatever was asked.
type closingReply struct {
	stdout, stderr string
	complete       bool
	usage          agent.Usage
}

// settleClosing is the one place that decides what an ended attempt is
// asked for. After the outbox was collected it lists what is missing (a
// reply to each delivered message of the task's owner, for an attempt that
// ended well; a notebook update, for one that concluded; a shorter plan, for
// a planning step whose plan was too long; a verdict, for a pipeline member's
// turn asked for one), asks for all of it in one closing
// continuation, collects the outbox again and looks again. The plan ask is
// the only one whose reply Kuayle reads: when it comes back whole and fits,
// it is the plan the attempt hands on. Nothing is asked for what Kuayle
// itself failed to collect, and the attempt's outcome is never changed here:
// what is still missing is reported, for notes on the run. A stopping manager
// asks nothing and returns errManagerShutdown.
func (m *Manager) settleClosing(ctx context.Context, attempt closingAttempt, state closingState) (closingSettlement, error) {
	run := attempt.run
	// Replies are judged only on an outbox that was really read.
	collected := state.collectErr == nil && developerRunning(state.services)
	settled := closingSettlement{replies: m.settleReplies(ctx, run, state.exited, collected)}
	var asks []domain.ClosingAsk
	replyAsked := state.succeeded && len(settled.replies.unanswered) > 0
	if replyAsked {
		asks = append(asks, domain.ReplyClosingAsk(settled.replies.unanswered))
	}
	notebook, notCollected := m.notebookAsk(ctx, run, state.collectErr, state.concluded, state.unchangedRun)
	settled.notebookNotCollected = notCollected
	if notebook != nil {
		asks = append(asks, *notebook)
	}
	planAsked := state.planTooLong && state.concluded
	if planAsked {
		asks = append(asks, domain.PlanClosingAsk())
	}
	if verdict := m.verdictAsk(ctx, run, collected, state); verdict != nil {
		asks = append(asks, *verdict)
	}
	resume := run.Execution == "machine" && run.ClosingAskedAt != nil
	if len(asks) == 0 && run.ClosingAskedAt != nil && !resume {
		// Asked before a crash, and by now nothing is missing: what the
		// crash left is removed here, since nothing will be asked.
		m.removeClosingContainer(ctx, attempt)
	}
	if len(asks) > 0 || resume {
		ran, reply, err := m.askToClose(ctx, attempt, asks)
		if err != nil {
			return settled, err
		}
		if planAsked && ran && reply.complete && state.parseReply != nil {
			if parsed := state.parseReply(reply.stdout, reply.stderr); parsed.FinalMessage && !parsed.SummaryTruncated && strings.TrimSpace(parsed.Summary) != "" {
				settled.plan = parsed.Summary
			}
		}
		if ran {
			settled.usage = reply.usage
			collectCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
			err := m.collectOutbox(collectCtx, attempt.machine, state.services)
			cancel()
			if notebook != nil {
				settled.notebookNotCollected = err != nil
			}
			// Replies are judged only on an outbox that was really read: without
			// the developer container the collection reads nothing and reports
			// no error.
			if read := err == nil && developerRunning(state.services); read || !settled.replies.unknown {
				settled.replies = m.repliesAfterClosing(ctx, run, read)
			}
		}
	}
	switch {
	case settled.replies.unknown:
		settled.replies.notes = []string{liveCollectFailedNote}
		_ = m.createEvent(ctx, attempt.machine, &run.ID, "agent", "agent_live_messages.collect_failed", map[string]any{})
	case state.succeeded && len(settled.replies.unanswered) > 0:
		settled.replies.notes = []string{domain.UnansweredMessageNote(settled.replies.unanswered)}
	}
	return settled, nil
}

// verdictStore says which commit a pipeline member's turn was asked to
// review and has not given a verdict for yet ("" when it owes none).
type verdictStore interface {
	MissingVerdict(ctx context.Context, runID uuid.UUID) (string, error)
}

// verdictAsk asks a member's turn that ended well, was asked for a verdict
// and gave none, to post it in the room. A final message that carries a
// verdict (the Verdict: line) is one: Kuayle records it when the turn ends.
// It is judged only on an outbox that was really read.
func (m *Manager) verdictAsk(ctx context.Context, run *domain.DevMachineAgentRun, collected bool, state closingState) *domain.ClosingAsk {
	store, ok := m.store.(verdictStore)
	if !ok || run.TaskID == nil || !state.succeeded || !collected {
		return nil
	}
	if verdict, _ := domain.ParseAgentReview(state.summary); verdict != domain.AgentReviewVerdictUnknown {
		return nil
	}
	commit, err := store.MissingVerdict(ctx, run.ID)
	if err != nil {
		log.WithField("agent_run_id", run.ID).WithError(err).Warn("whether the turn owes a verdict could not be read")
		return nil
	}
	if commit == "" {
		return nil
	}
	ask := domain.VerdictClosingAsk(commit)
	return &ask
}

// closingStore keeps the continuation to once per attempt and records it.
type closingStore interface {
	MarkClosingAsked(ctx context.Context, runID uuid.UUID, snapshot string) (bool, error)
	RecordClosingSeconds(ctx context.Context, runID uuid.UUID, seconds int) error
}

// closingRuntime removes the continuation's container by its exact name.
type closingRuntime interface {
	RemoveClosingContainer(ctx context.Context, machine *domain.DevMachine, run *domain.DevMachineAgentRun, suffix string) error
}

// askToClose continues the attempt's own session once to ask for asks, and
// reports whether the continuation ran and what it replied when an ask is
// answered with the final message. It returns false, having asked nothing,
// when there is nothing to ask, the harness cannot continue a session, the
// session is unknown, or the attempt was already asked. A stopping manager
// returns errManagerShutdown before taking the mark, so the next manager asks.
// Without a Reply ask only the usage its harness reported is read from the
// output.
func (m *Manager) askToClose(ctx context.Context, attempt closingAttempt, asks []domain.ClosingAsk) (bool, closingReply, error) {
	run := attempt.run
	store, ok := m.store.(closingStore)
	prompt := domain.ClosingPrompt(asks)
	if !ok || (prompt == "" && run.ClosingAskedAt == nil) || run.Mode == "interactive" || len(run.ClosingContinuation) == 0 || attempt.secrets == nil {
		return false, closingReply{}, nil
	}
	current, err := m.store.GetAgentRunInternal(ctx, run.ID)
	if err != nil || current == nil || current.NativeSessionID == nil || !agent.ValidSessionID(*current.NativeSessionID) || current.Status == domain.DevMachineAgentRunStatusCancelled {
		return false, closingReply{}, nil
	}
	var argv []string
	if json.Unmarshal(run.ClosingContinuation, &argv) != nil {
		return false, closingReply{}, nil
	}
	session, prompted := false, false
	for i, argument := range argv {
		switch argument {
		case domain.ClosingSessionPlaceholder:
			argv[i], session = *current.NativeSessionID, true
		case domain.ClosingPromptPlaceholder:
			argv[i], prompted = prompt, true
		}
	}
	command, err := json.Marshal(argv)
	if err != nil || !session || !prompted {
		return false, closingReply{}, nil
	}
	// A machine phase that has already been marked may only replay its journal.
	marked := current.ClosingAskedAt
	if marked == nil {
		marked = run.ClosingAskedAt
	}
	resume := marked != nil && run.Execution == "machine"
	if marked != nil && !resume {
		m.removeClosingContainer(ctx, attempt)
		return false, closingReply{}, nil
	}
	end, enough := closingEnd(attempt.deadline)
	if resume {
		if original := marked.Add(closingTimeout); original.Before(end) {
			end = original
		}
		if !end.After(time.Now()) {
			// Enforce the original deadline even when no manager was online.
			// Once stopped, the phase still has to drain both logs or report
			// its missing receipt. ReattachOnly can never launch the command.
			m.removeClosingContainer(ctx, attempt)
			end = time.Now().Add(30 * time.Second)
		}
		enough = true
	}
	if !enough {
		return false, closingReply{}, nil
	}
	if m.shuttingDown() {
		return false, closingReply{}, errManagerShutdown
	}

	environment := maps.Clone(attempt.secrets.Environment)
	redactions := maps.Clone(attempt.secrets.Redactions)
	// The same values must be redacted if the manager replays a closing
	// reply after a sign-in rotated again. Keep the main phase's original
	// environment and redactions unchanged in its sealed snapshot.
	refreshed := attempt.secrets.ClosingCredentials
	var sealed string
	if !resume && environment[signInSecretNames[run.ProviderID]] != "" {
		refreshed = map[string]string{}
		if err := m.agentSignInSecrets(ctx, run, environment, refreshed); err != nil {
			return false, closingReply{}, nil
		}
		if run.Execution == "machine" {
			snapshot := *attempt.secrets
			snapshot.ClosingCredentials = refreshed
			raw, err := json.Marshal(snapshot)
			if err != nil {
				return false, closingReply{}, err
			}
			sealed, err = cryptoutil.Encrypt(string(raw), m.encryptionKey)
			if err != nil {
				return false, closingReply{}, err
			}
		}
	}
	for name, value := range refreshed {
		environment[name] = value
		redactions["closing:"+name] = value
	}
	used := environment[signInSecretNames[run.ProviderID]]
	if !resume {
		first, err := store.MarkClosingAsked(ctx, run.ID, sealed)
		if err != nil {
			return false, closingReply{}, err
		}
		if !first {
			return false, closingReply{}, nil
		}
	}
	if run.Execution != "machine" {
		defer m.removeClosingContainer(ctx, attempt)
	}
	continuation := *run
	continuation.CommandArgv, continuation.ContainerSuffix = command, closingSuffix
	askCtx, cancel := context.WithDeadline(ctx, end)
	// The output is read exactly like the attempt's own, so the plan Kuayle
	// hands on is redacted the same way: a secret that reached the
	// continuation must not reach the next agent's prompt. Nothing is
	// persisted: the continuation's output is not the attempt's log.
	buffer := newAgentOutputBuffer(redactions, func(string, int64, string, string, bool) error { return nil })
	answered := slices.ContainsFunc(asks, func(ask domain.ClosingAsk) bool { return ask.Reply })
	reply := closingReply{}
	observer := &AgentObserver{
		Authorize: func() error { return m.store.AuthorizeAgentRun(askCtx, run.ID) },
		Output:    buffer.WriteDocker,
	}
	observer.FlushOutput = func(final bool) error {
		if final {
			return buffer.Finish()
		}
		return nil
	}
	if run.Execution == "machine" {
		observer.Output, observer.Detach, observer.ReattachOnly = buffer.Write, m.detach, resume
	}
	started := time.Now()
	_, runErr := m.runtime.RunAgent(askCtx, attempt.machine, &continuation, attempt.provider, attempt.checkout, environment, observer)
	if errors.Is(runErr, ErrAgentDetached) {
		cancel()
		return false, closingReply{}, errManagerShutdown
	}
	if errors.Is(runErr, ErrRetryMachineLaunch) {
		cancel()
		return false, closingReply{}, runErr
	}
	if errors.Is(runErr, ErrAgentContainerGone) {
		cancel()
		// The main phase has already finished. A missing closing receipt
		// leaves its asks unanswered and its main result intact.
		return false, closingReply{}, nil
	}
	finishErr := buffer.Finish()
	reply.usage = agent.ParseUsage(run.ProviderID, buffer.ResultText("stdout"))
	if answered {
		reply.stdout, reply.stderr = buffer.ResultText("stdout"), buffer.ResultText("stderr")
		reply.complete = finishErr == nil && !buffer.Incomplete("stdout")
	}
	if resume {
		started = *marked
	}
	seconds := int(time.Since(started).Round(time.Second) / time.Second)
	timedOut := errors.Is(askCtx.Err(), context.DeadlineExceeded)
	cancel()
	if runErr != nil {
		log.WithFields(log.Fields{"machine_id": attempt.machine.ID, "agent_run_id": run.ID, "timed_out": timedOut}).WithError(runErr).Warn("the closing continuation did not finish")
	}
	if used != "" {
		returnCtx, cancelReturn := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		if err := m.returnSignIn(returnCtx, attempt.machine, run, used); err != nil {
			log.WithField("agent_run_id", run.ID).WithError(err).Warn("refreshed agent sign-in could not be kept")
		}
		cancelReturn()
	}
	// That it ran, for how long and how it ended stay on the run and in the
	// machine's events; its token usage is added to the run's.
	if err := store.RecordClosingSeconds(context.WithoutCancel(ctx), run.ID, seconds); err != nil {
		log.WithField("agent_run_id", run.ID).WithError(err).Warn("the closing continuation's duration could not be recorded")
	}
	_ = m.createEvent(ctx, attempt.machine, &run.ID, "agent", "agent_run.closing_continuation", map[string]any{
		"provider_id": run.ProviderID, "asks": len(asks), "seconds": seconds, "finished": runErr == nil, "timed_out": timedOut})
	return true, reply, nil
}
