package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

const heartbeatPeriod = 15 * time.Second
const offlineAfter = 45 * time.Second
const maxFrame = 32 << 20

type Hello struct {
	Marker uuid.UUID
	Health Health
}
type Health struct {
	DockerReady                       bool
	Architecture                      string
	QuotaMode                         string
	DiskMinFreeGB, DiskMinFreePercent int
	Resources                         machine.HostResources
	Disk                              machine.HostDiskUsage
	Capabilities                      []string
	Relay                             string
	Images                            map[string]string
}
type commandHeader struct {
	Recovery   bool `json:"-"` // Set locally from the committed acceptance acknowledgement.
	ID         uuid.UUID
	Grant      repository.WorkerGrant
	Method     string
	Generation int64
	Action     string
	LeaseTTL   time.Duration
	RunTTL     time.Duration
	Observe    *observerOptions
}
type observerOptions struct{ Authorize, Started, Output, Checkout, Inbox, Plain, Reattach bool }
type frame struct {
	Policy     *machine.WorkerPolicy `json:",omitempty"`
	Type       string
	ID         uuid.UUID         `json:",omitzero"`
	Target     uuid.UUID         `json:",omitzero"`
	Epoch      int64             `json:",omitempty"`
	Command    *commandHeader    `json:",omitempty"`
	Ciphertext []byte            `json:",omitempty"`
	Sequence   uint64            `json:",omitempty"`
	Event      string            `json:",omitempty"`
	Stream     string            `json:",omitempty"`
	Stderr     []byte            `json:",omitempty"`
	Data       []byte            `json:",omitempty"`
	Result     []json.RawMessage `json:",omitempty"`
	Code       string            `json:",omitempty"`
	Images     []string          `json:",omitempty"`
	Health     *Health           `json:",omitempty"`
	LeaseTTL   time.Duration     `json:",omitempty"`
	Recovery   bool              `json:",omitempty"`
	RetrySafe  bool              `json:",omitempty"`
}

func requiresAcceptance(method string) bool {
	switch method {
	case "Spawn", "RunAgent", "RunCommand", "PublishCheckout":
		return true
	}
	return false
}

type observationSequence uint64

func (s *observationSequence) apply(n uint64, f func() error) error {
	if n == 0 || n > uint64(*s)+1 {
		return errors.New("invalid observation sequence")
	}
	if n <= uint64(*s) {
		return nil
	}
	if err := f(); err != nil {
		return err
	}
	*s = observationSequence(n)
	return nil
}

type link struct {
	conn   *websocket.Conn
	target uuid.UUID
	epoch  int64
}

func (l *link) write(ctx context.Context, f frame) error {
	f.Target = l.target
	f.Epoch = l.epoch
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return wsjson.Write(ctx, l.conn, f)
}
func (l *link) read(ctx context.Context) (frame, error) {
	var f frame
	err := wsjson.Read(ctx, l.conn, &f)
	if err == nil && (f.Epoch != l.epoch || f.Target != l.target) {
		err = repository.ErrWorkerFence
	}
	return f, err
}

type pendingCall struct {
	grant    repository.WorkerGrant
	messages chan frame
}
type session struct {
	link
	ctx      context.Context
	store    *repository.WorkerRepository
	identity identity
	mu       sync.Mutex
	calls    map[uuid.UUID]*pendingCall
}

func (s *session) active() map[uuid.UUID]*pendingCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := make(map[uuid.UUID]*pendingCall, len(s.calls))
	for id, c := range s.calls {
		copy[id] = c
	}
	return copy
}
func (s *session) remote(grant repository.WorkerGrant, action string, generation int64) *machine.RemoteRuntime {
	return &machine.RemoteRuntime{Call: func(ctx context.Context, method string, args, results []any, obs *machine.AgentObserver) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-s.ctx.Done():
			return machine.ErrWorkerDisconnected
		default:
		}
		if obs != nil && obs.Authorize != nil {
			if err := obs.Authorize(); err != nil {
				return err
			}
		}
		raw, err := machine.WorkerArguments(args)
		if err != nil {
			return err
		}
		if len(raw) > maxFrame/2 {
			return errors.New("runtime command exceeds frame size")
		}
		header := commandHeader{ID: uuid.New(), Grant: grant, Method: method, Action: action, Generation: generation}
		step := method
		if method == "RunAgent" {
			if len(args) < 2 {
				return errors.New("missing worker run")
			}
			run, ok := args[1].(*domain.DevMachineAgentRun)
			if !ok || run == nil {
				return errors.New("missing worker run")
			}
			if run.ContainerSuffix != "" {
				step += "/closing"
			}
		}
		if obs != nil {
			header.Observe = &observerOptions{obs.Authorize != nil, obs.Started != nil, obs.Output != nil, obs.PrepareCheckout != nil, obs.PrepareInbox != nil, obs.PlainOutput, obs.ReattachOnly}
		}
		call := &pendingCall{grant, make(chan frame, 2)}
		s.mu.Lock()
		s.calls[header.ID] = call
		s.mu.Unlock()
		defer func() { s.mu.Lock(); delete(s.calls, header.ID); s.mu.Unlock() }()
		err = s.store.WithHandoff(ctx, grant, method, func(until time.Time) error {
			header.LeaseTTL = time.Until(until)
			if header.LeaseTTL <= 0 {
				return repository.ErrWorkerFence
			}
			if deadline, ok := ctx.Deadline(); method == "RunAgent" && ok {
				header.RunTTL = time.Until(deadline)
				if header.RunTTL <= 0 {
					return context.DeadlineExceeded
				}
			}
			if !time.Now().Before(s.identity.expires) {
				return errIdentity
			}
			cipher, err := seal(s.identity.public, header, raw)
			if err != nil {
				return err
			}
			return s.write(ctx, frame{Type: "command", Command: &header, Ciphertext: cipher})
		})
		if err != nil {
			return err
		}
		defer s.write(s.ctx, frame{Type: "cancel", ID: header.ID})
		var sequence observationSequence
		accepted := false
		authorized := false
		started := false
		outputEnded := false
		var observationErr error
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-s.ctx.Done():
				return machine.ErrWorkerDisconnected
			case msg := <-call.messages:
				if msg.Type == "accept" {
					if accepted || !requiresAcceptance(method) {
						return errors.New("unexpected worker acceptance")
					}
					recovery, err := s.store.AcceptCommand(ctx, grant, step, header.ID)
					if err != nil {
						return err
					}
					if err := s.write(ctx, frame{Type: "accepted", ID: header.ID, Recovery: recovery}); err != nil {
						return err
					}
					accepted = true
					continue
				}
				if requiresAcceptance(method) && !accepted {
					return errors.New("worker command was not accepted")
				}
				if err := s.store.WithGrant(ctx, grant, func(time.Time) error { return nil }); err != nil {
					return err
				}
				switch msg.Type {
				case "result":
					if msg.Code != "" {
						if msg.RetrySafe {
							if !accepted {
								return errors.New("unexpected retry receipt")
							}
							if err := s.store.ReleaseCommand(ctx, grant, step, header.ID); err != nil {
								return err
							}
						}
						if observationErr != nil && msg.RetrySafe {
							return observationErr
						}
						return executionError(msg.Code)
					}
					if observationErr != nil {
						return observationErr
					}
					if method == "RunAgent" && obs != nil && ((obs.Started != nil && !started) || (obs.Output != nil && !outputEnded)) {
						return errors.New("incomplete agent observations")
					}
					if len(results) != len(msg.Result) {
						return errors.New("invalid result arity")
					}
					for i, v := range results {
						if bytes.Equal(msg.Result[i], []byte("null")) {
							switch v.(type) {
							case **machine.AgentExecution, **domain.WorktreeScanResult:
								return errors.New("missing runtime result")
							}
						}
						if err := json.Unmarshal(msg.Result[i], v); err != nil {
							return err
						}
					}
					return nil
				case "observation":
					if observationErr != nil {
						return observationErr
					}
					err := sequence.apply(msg.Sequence, func() error {
						if msg.Event == "started" && obs != nil && obs.Authorize != nil && !authorized {
							return errors.New("worker start without authorization")
						}
						if outputEnded && (msg.Event == "output" || msg.Event == "tail") {
							return errors.New("output stream already closed")
						}
						if obs != nil && obs.Started != nil && (((msg.Event == "output" || msg.Event == "tail") && !started) || (msg.Event == "started" && started)) {
							return errors.New("invalid worker start sequence")
						}
						if err := observe(ctx, obs, msg); err != nil {
							return err
						}
						if msg.Event == "authorize" {
							authorized = true
						}
						if msg.Event == "started" {
							started = true
						}
						if msg.Event == "tail" {
							outputEnded = true
						}
						return nil
					})
					ack := frame{Type: "ack", ID: header.ID, Sequence: msg.Sequence}
					if err != nil {
						ack.Code = "denied"
					}
					if writeErr := s.write(ctx, ack); writeErr != nil {
						return writeErr
					}
					if err != nil {
						// A denied preflight can still return a safe-to-retry receipt.
						// Keep this call open until Docker reports its boundary.
						if method != "RunCommand" {
							return err
						}
						observationErr = err
					}
				default:
					return errors.New("invalid runtime response")
				}
			}
		}
	}}
}
func observe(ctx context.Context, o *machine.AgentObserver, f frame) error {
	if o != nil {
		switch f.Event {
		case "authorize":
			if o.Authorize != nil {
				return o.Authorize()
			}
		case "started":
			if o.Started != nil && len(f.Data) > 0 && len(f.Data) <= 256 {
				return o.Started(string(f.Data))
			}
		case "output":
			if o.Output != nil && (f.Stream == "stdout" || f.Stream == "stderr") && bytes.HasSuffix(f.Data, []byte{'\n'}) {
				if err := o.Output(f.Stream, f.Data); err != nil {
					return err
				}
				if o.FlushOutput != nil {
					return o.FlushOutput(false)
				}
				return nil
			}
		case "tail":
			if o.Output != nil {
				if len(f.Data) > 0 {
					if err := o.Output("stdout", f.Data); err != nil {
						return err
					}
				}
				if len(f.Stderr) > 0 {
					if err := o.Output("stderr", f.Stderr); err != nil {
						return err
					}
				}
				if o.FlushOutput != nil {
					return o.FlushOutput(true)
				}
				return nil
			}
		case "checkout":
			if o.PrepareCheckout != nil {
				o.PrepareCheckout()
				return nil
			}
		case "inbox":
			if o.PrepareInbox != nil {
				return o.PrepareInbox(ctx)
			}
		}
	}
	return errors.New("unexpected worker observation")
}

var errorCodes = map[string]error{"volume_missing": machine.ErrWorkerVolumeMissing, "retry_launch": machine.ErrRetryMachineLaunch, "interrupted": machine.ErrWorkerAmbiguous, "detached": machine.ErrAgentDetached, "gone": machine.ErrAgentContainerGone, "incomplete": machine.ErrRuntimeIncomplete, "unpublished": machine.ErrPublishedWorkRemains, "disk_unknown": machine.ErrHostDiskUnknown}

func executionError(code string) error {
	if err, ok := errorCodes[code]; ok {
		return err
	}
	return errors.New("worker runtime command failed")
}
func errorCode(err error) string {
	if err == nil {
		return ""
	}
	for code, e := range errorCodes {
		if errors.Is(err, e) {
			return code
		}
	}
	return "runtime_failed"
}
