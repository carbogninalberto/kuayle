// Package worker implements the outbound worker control protocol.
package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"nhooyr.io/websocket"
	"nhooyr.io/websocket/wsjson"
)

type Server struct {
	store     *repository.WorkerRepository
	images    []string
	policy    machine.WorkerPolicy
	authority *Authority
	manager   *machine.Manager
	mu        sync.Mutex
	sessions  map[uuid.UUID]*session
}

func NewServer(store *repository.WorkerRepository, authority *Authority, manager *machine.Manager, policy machine.WorkerPolicy, images ...string) *Server {
	return &Server{store: store, images: images, policy: policy, authority: authority, manager: manager, sessions: map[uuid.UUID]*session{}}
}
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /worker/v1/enroll", s.enroll)
	mux.HandleFunc("POST /worker/v1/renew", s.renew)
	mux.HandleFunc("GET /worker/v1/session", s.connect)
	return mux
}
func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	id, err := peer(r)
	if err != nil || r.Header.Get("Origin") != "" {
		http.Error(w, "worker certificate required", 403)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{protocol}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	if conn.Subprotocol() != protocol {
		return
	}
	conn.SetReadLimit(maxFrame)
	initCtx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	var hello Hello
	err = wsjson.Read(initCtx, conn, &hello)
	cancel()
	if err != nil || hello.Marker == uuid.Nil {
		return
	}
	// Serialize the local socket swap with the DB epoch increment. Other manager
	// processes observe the same epoch through every lease/command fence.
	s.mu.Lock()
	epoch, err := s.store.Connect(r.Context(), id.target, id.fingerprint, hello.Marker, 1)
	if err != nil {
		s.mu.Unlock()
		return
	}
	ctx, stop := context.WithDeadline(r.Context(), id.expires)
	link := &session{link: link{conn, id.target, epoch}, identity: id, ctx: ctx, handoff: s.store.WithHandoff, check: s.store.WithGrant, calls: map[uuid.UUID]*pendingCall{}}
	old := s.sessions[id.target]
	s.sessions[id.target] = link
	s.mu.Unlock()
	if old != nil {
		old.conn.CloseNow()
	}
	defer func() {
		stop()
		s.mu.Lock()
		if s.sessions[id.target] == link {
			delete(s.sessions, id.target)
		}
		s.mu.Unlock()
	}()
	if err = link.write(ctx, frame{Type: "welcome", Images: s.images, Policy: &s.policy}); err != nil {
		return
	}
	var tasks sync.WaitGroup
	defer func() {
		stop()
		conn.CloseNow()
		fence, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		s.store.Disconnect(fence, id.target, epoch)
		tasks.Wait()
	}()
	slots := make(chan struct{}, 4)
	health := hello.Health
	heartbeat := func() bool {
		raw, err := json.Marshal(health)
		return err == nil && len(raw) <= 16<<10 && s.store.Heartbeat(ctx, id.target, epoch, raw) == nil
	}
	if !heartbeat() {
		return
	}
	last := time.Now()
	for {
		readCtx, done := context.WithDeadline(ctx, last.Add(offlineAfter))
		msg, err := link.read(readCtx)
		done()
		if err != nil {
			return
		}
		switch msg.Type {
		case "heartbeat":
			if msg.Health == nil {
				return
			}
			health = *msg.Health
			if !heartbeat() {
				return
			}
			last = time.Now()
			if err = link.write(ctx, frame{Type: "alive"}); err != nil {
				return
			}
			if s.manager != nil && health.DockerReady {
				if err = s.store.QueueReconcile(ctx, id.target, epoch); err != nil {
					return
				}
			}
			for cmd, c := range link.active() {
				err := s.store.WithGrant(ctx, c.grant, func(until time.Time) error {
					return link.write(ctx, frame{Type: "extend", ID: cmd, Deadline: until.UTC()})
				})
				if err != nil {
					link.write(ctx, frame{Type: "cancel", ID: cmd})
				}
			}
		case "pull":
			if s.manager == nil || !health.DockerReady || len(slots) == cap(slots) {
				continue
			}
			ops, err := s.store.Lease(ctx, id.target, epoch, cap(slots)-len(slots))
			if err != nil {
				return
			}
			quota := machine.DiskQuotaConfig{Mode: health.QuotaMode, HostMinFreeGB: health.DiskMinFreeGB, HostMinFreePercent: health.DiskMinFreePercent}
			for _, op := range ops {
				slots <- struct{}{}
				tasks.Add(1)
				go func(op domain.DevMachineOperation) {
					defer tasks.Done()
					defer func() { <-slots }()
					grant := repository.WorkerGrant{Target: id.target, Epoch: epoch, Operation: op.ID, Machine: op.MachineID, Version: op.LeaseVersion}
					store, closeStore, err := s.store.OperationStore(ctx, grant)
					if err != nil {
						return
					}
					defer closeStore()
					s.manager.ExecuteRemoteLease(ctx, op, store, link.remote(grant, string(op.Action), op.Generation, op.Attempts > 1), quota)
					if s.store.Settled(ctx, grant) {
						link.write(ctx, frame{Type: "settled", ID: op.ID})
					}
				}(op)
			}
		case "observation", "result":
			link.mu.Lock()
			call := link.calls[msg.ID]
			link.mu.Unlock()
			if call != nil {
				select {
				case call.messages <- msg:
				default:
					return
				}
			}
		default:
			return
		}
	}
}
