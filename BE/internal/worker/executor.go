package worker

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

var ErrAmbiguous = machine.ErrWorkerAmbiguous

// A safe failure has removed the local marker. The coordinator can now
// release the matching acceptance while returning the original runtime error.
type retrySafeError struct{ error }

func (e *retrySafeError) Unwrap() error { return e.error }

type Journal struct{ Dir string }

// Record the irreversible boundary before dispatch, including an fsync on the
// parent directory. Never journal the command, credentials, or captured output.
func (j Journal) Accept(op uuid.UUID, method string) error {
	path := filepath.Join(j.Dir, op.String()+"-"+method)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return ErrAmbiguous
	}
	if err != nil {
		return err
	}
	err = f.Sync()
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return syncDir(j.Dir)
}
func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

type Executor struct {
	Configure      func(machine.WorkerPolicy) machine.WorkerRuntime
	CheckRoot      func(context.Context) error
	Runtime        machine.WorkerRuntime
	Key            *ecdsa.PrivateKey
	Target, Marker uuid.UUID
	Journal        Journal
	Health         func(context.Context) (Health, error)
}
type runningCommand struct {
	grant  repository.WorkerGrant
	cancel context.CancelFunc
	timer  *time.Timer
	ack    chan frame
}

func (e *Executor) serve(process context.Context, conn *websocket.Conn) error {
	ctx, cancel := context.WithCancel(process)
	defer cancel()
	defer conn.CloseNow()
	conn.SetReadLimit(maxFrame)
	if conn.Subprotocol() != protocol {
		return errors.New("incompatible worker protocol")
	}
	health, err := e.Health(ctx)
	if err != nil {
		return err
	}
	helloCtx, done := context.WithTimeout(ctx, 10*time.Second)
	if err = wsjson.Write(helloCtx, conn, Hello{e.Marker, health}); err != nil {
		done()
		return err
	}
	var welcome frame
	err = wsjson.Read(helloCtx, conn, &welcome)
	done()
	if err != nil {
		return err
	}
	if welcome.Type != "welcome" || welcome.Epoch <= 0 || welcome.Target != e.Target {
		return errIdentity
	}
	if e.Configure != nil {
		if welcome.Policy == nil {
			return errors.New("missing worker workload policy")
		}
		e.Runtime = e.Configure(*welcome.Policy)
	}
	l := &link{conn, e.Target, welcome.Epoch}
	var tasks sync.WaitGroup
	defer func() { cancel(); conn.CloseNow(); tasks.Wait() }()
	tasks.Add(1)
	go func() {
		defer tasks.Done()
		defer cancel()
		pull := time.NewTicker(time.Second)
		defer pull.Stop()
		heart := time.NewTicker(heartbeatPeriod)
		defer heart.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-pull.C:
				if l.write(ctx, frame{Type: "pull"}) != nil {
					return
				}
			case <-heart.C:
				h, err := e.Health(ctx)
				if err != nil {
					return
				}
				h.Relay = "unavailable"
				h.Images = map[string]string{}
				measure, done := context.WithTimeout(ctx, 5*time.Second)
				for _, ref := range welcome.Images {
					id, digest, err := e.Runtime.ImageIdentity(measure, ref)
					if err != nil {
						continue
					}
					if digest == "" {
						digest = id
					}
					h.Images[ref] = digest
				}
				done()
				if l.write(ctx, frame{Type: "heartbeat", Health: &h}) != nil {
					return
				}
			}
		}
	}()
	active := map[uuid.UUID]*runningCommand{}
	var mu sync.Mutex
	last := time.Now()
	for {
		read, stop := context.WithDeadline(ctx, last.Add(offlineAfter))
		msg, err := l.read(read)
		received := time.Now()
		stop()
		if err != nil {
			return err
		}
		if msg.Type == "alive" {
			last = time.Now()
			continue
		}
		if msg.Type == "settled" && msg.ID != uuid.Nil {
			// The coordinator has durably closed this operation. Its UUID names a
			// subdirectory of the identity directory, never a peer-supplied path.
			if err := os.RemoveAll(filepath.Join(e.Journal.Dir, msg.ID.String())); err != nil {
				return err
			}
			continue
		}
		if msg.Type == "command" {
			h := msg.Command
			if h == nil || h.ID == uuid.Nil || h.Grant.Target != e.Target || h.Grant.Epoch != l.epoch || h.Grant.Operation == uuid.Nil || h.Grant.Machine == uuid.Nil || h.Grant.Version < 1 || h.LeaseTTL <= 0 || h.RunTTL < 0 {
				return repository.ErrWorkerFence
			}
			if e.CheckRoot != nil {
				probe, done := context.WithTimeout(ctx, 5*time.Second)
				err := e.CheckRoot(probe)
				done()
				if err != nil {
					return err
				}
			}
			body, err := openCommand(e.Key, *h, msg.Ciphertext)
			if err != nil {
				return err
			}
			// An agent which already passed Started can finish under local
			// supervision. Its journal or Docker logs are authoritative until
			// the next lease replays them. Every new handoff still needs the link.
			parent := ctx
			if h.Method == "RunAgent" && h.Observe != nil && h.Observe.Started && h.Observe.Authorize {
				parent = process
			}
			var work context.Context
			var stopWork context.CancelFunc
			if h.RunTTL == 0 {
				work, stopWork = context.WithCancel(parent)
			} else {
				work, stopWork = context.WithDeadline(parent, received.Add(h.RunTTL))
			}
			c := &runningCommand{h.Grant, stopWork, time.AfterFunc(time.Until(received.Add(h.LeaseTTL)), stopWork), make(chan frame, 1)}
			mu.Lock()
			if active[h.ID] != nil || len(active) >= 32 {
				mu.Unlock()
				stopWork()
				c.timer.Stop()
				return errors.New("too many runtime commands")
			}
			operation := *e
			operation.Journal, err = e.Journal.operation(h.Grant.Operation)
			if err != nil {
				mu.Unlock()
				stopWork()
				c.timer.Stop()
				return err
			}
			if err := operation.Journal.begin(*h); err != nil {
				mu.Unlock()
				stopWork()
				c.timer.Stop()
				return err
			}
			for _, earlier := range active {
				if earlier.grant.Operation == h.Grant.Operation && earlier.grant.Version < h.Grant.Version {
					earlier.cancel()
				}
			}
			active[h.ID] = c
			mu.Unlock()
			tasks.Add(1)
			go func() {
				defer tasks.Done()
				defer stopWork()
				defer func() { mu.Lock(); delete(active, h.ID); c.timer.Stop(); mu.Unlock() }()
				if requiresAcceptance(h.Method) {
					if err := l.write(ctx, frame{Type: "accept", ID: h.ID}); err != nil {
						cancel()
						return
					}
					select {
					case <-ctx.Done():
						return
					case <-work.Done():
						// Only this command timed out or was cancelled. Other leases
						// on the session can continue.
						if err := l.write(ctx, frame{Type: "result", ID: h.ID, Code: errorCode(work.Err())}); err != nil {
							cancel()
						}
						return
					case ack := <-c.ack:
						if ack.Type != "accepted" {
							cancel()
							return
						}
						h.Recovery = ack.Recovery
					}
				}
				result, err := operation.execute(work, ctx, l, *h, body, c.ack)
				if journalErr := operation.Journal.finish(*h, err == nil); journalErr != nil {
					err = journalErr
				}
				_, retrySafe := errors.AsType[*retrySafeError](err)
				if err := l.write(ctx, frame{Type: "result", ID: h.ID, Result: result, Code: errorCode(err), RetrySafe: retrySafe}); err != nil {
					cancel()
				}
			}()
			continue
		}
		mu.Lock()
		c := active[msg.ID]
		if c != nil {
			switch msg.Type {
			case "accepted", "ack":
				select {
				case c.ack <- msg:
				default:
					mu.Unlock()
					return errors.New("duplicate pending acknowledgement")
				}
			case "extend":
				c.timer.Reset(time.Until(received.Add(msg.LeaseTTL)))
			case "cancel":
				c.cancel()
			default:
				mu.Unlock()
				return errors.New("unknown worker control frame")
			}
		}
		mu.Unlock()
	}
}
func (e *Executor) execute(ctx, sessionCtx context.Context, l *link, h commandHeader, body []byte, acks <-chan frame) ([]json.RawMessage, error) {
	var args []json.RawMessage
	if err := json.Unmarshal(body, &args); err != nil {
		return nil, err
	}
	if err := errors.Join(ctx.Err(), sessionCtx.Err()); err != nil {
		return nil, err
	}
	replayable := h.Method == "RunCommand" || h.Method == "PublishCheckout"
	if replayable {
		if h.Recovery {
			return e.Journal.replay(h)
		}
		if err := e.Journal.Accept(h.Grant.Operation, h.Method); errors.Is(err, ErrAmbiguous) {
			return e.Journal.replay(h)
		} else if err != nil {
			return nil, err
		}
	}
	freshSpawn := false
	if h.Method == "Spawn" || h.Method == "Start" {
		var m domain.DevMachine
		if len(args) < 1 || json.Unmarshal(args[0], &m) != nil || m.ID != h.Grant.Machine || m.ExecutionTargetID == nil || *m.ExecutionTargetID != h.Grant.Target {
			return nil, repository.ErrWorkerFence
		}
		if h.Method == "Spawn" {
			err := e.Journal.Accept(h.Grant.Operation, "Spawn")
			if err != nil && !errors.Is(err, ErrAmbiguous) {
				return nil, err
			}
			freshSpawn = !h.Recovery && err == nil
			if !freshSpawn {
				// A prior spawn may have provisioned real storage before losing its response.
				// Adopt only a verified volume on the same daemon, never an empty replacement.
				var services []domain.DevMachineService
				if len(args) < 2 || json.Unmarshal(args[1], &services) != nil {
					return nil, ErrAmbiguous
				}
				inspected, err := e.Runtime.Inspect(ctx, &m, services)
				if err != nil {
					return nil, err
				}
				if !inspected.VolumeExists {
					return nil, ErrAmbiguous
				}
			}
		}
	}
	var finishOutput func() error
	started := false
	var observer *machine.AgentObserver
	if o := h.Observe; o != nil {
		var seq uint64
		var mu sync.Mutex
		send := func(kind, stream string, data, stderr []byte) error {
			mu.Lock()
			defer mu.Unlock()
			// An acknowledged start leaves replayable output on the daemon.
			// Continue following that attempt on a broken link until its run
			// or lease deadline. Only the coordinator can acknowledge output.
			offline := func(err error) error {
				if started && h.Method == "RunAgent" && (kind == "output" || kind == "tail") {
					return ctx.Err()
				}
				return err
			}
			if err := sessionCtx.Err(); err != nil {
				return offline(err)
			}
			seq++
			if err := l.write(ctx, frame{Type: "observation", ID: h.ID, Sequence: seq, Event: kind, Stream: stream, Data: data, Stderr: stderr}); err != nil {
				return offline(err)
			}
			select {
			case <-sessionCtx.Done():
				return offline(sessionCtx.Err())
			case <-ctx.Done():
				return ctx.Err()
			case a := <-acks:
				if a.Type != "ack" || a.Sequence != seq || a.Code != "" {
					return errors.New("observer denied")
				}
				if kind == "started" {
					started = true
				}
				return nil
			}
		}
		event := func(kind, stream string, data []byte) error { return send(kind, stream, data, nil) }
		observer = &machine.AgentObserver{PlainOutput: o.Plain, ReattachOnly: o.Reattach}
		if o.Authorize {
			observer.Authorize = func() error { return event("authorize", "", nil) }
		}
		if o.Started {
			observer.Started = func(id string) error { return event("started", "", []byte(id)) }
		}
		if o.Output {
			output := &outputFrames{tail: make(map[string][]byte), send: func(stream string, data []byte) error { return event("output", stream, data) }}
			observer.Output = output.write
			finishOutput = func() error { return send("tail", "", output.tail["stdout"], output.tail["stderr"]) }
		}
		if o.Inbox {
			observer.PrepareInbox = func(context.Context) error { return event("inbox", "", nil) }
		}
		if o.Checkout {
			var prepErr error
			observer.PrepareCheckout = func() { prepErr = event("checkout", "", nil) }
			auth := observer.Authorize
			observer.Authorize = func() error {
				if prepErr != nil {
					return prepErr
				}
				if auth != nil {
					return auth()
				}
				return nil
			}
		}
	}
	if h.Method == "RunAgent" {
		var attempt struct {
			ID     uuid.UUID
			Suffix string
		}
		if len(args) < 2 || json.Unmarshal(args[1], &attempt) != nil || attempt.ID == uuid.Nil {
			return nil, errors.New("invalid agent attempt")
		}
		phase := "main"
		if attempt.Suffix != "" {
			phase = "closing"
		}
		err := e.Journal.Accept(attempt.ID, phase)
		if err != nil && !errors.Is(err, ErrAmbiguous) {
			return nil, err
		}
		if h.Recovery || errors.Is(err, ErrAmbiguous) {
			if observer == nil {
				observer = &machine.AgentObserver{}
			}
			observer.ReattachOnly = true
		}
	}
	values, err := machine.ExecuteWorkerCommand(ctx, e.Runtime, h.Method, args, observer)
	if err != nil {
		if started && h.Method == "RunCommand" {
			return nil, ErrAmbiguous
		}
		if (replayable || (freshSpawn && ctx.Err() == nil)) && !errors.Is(err, ErrAmbiguous) && !errors.Is(err, machine.ErrPublishedWorkRemains) {
			if clearErr := e.Journal.forget(h); clearErr != nil {
				return nil, clearErr
			}
			return nil, &retrySafeError{err}
		}
		return nil, err
	}
	if finishOutput != nil {
		if err := finishOutput(); err != nil {
			return nil, err
		}
	}
	var result []json.RawMessage
	for _, v := range values {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("encode result: %w", err)
		}
		result = append(result, raw)
	}
	if replayable {
		if err := e.Journal.outcome(h, result); err != nil {
			return nil, err
		}
	}
	return result, nil
}
