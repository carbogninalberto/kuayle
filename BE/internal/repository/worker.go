package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/kuayle/kuayle-backend/internal/domain"
)

type WorkerRepository struct{ db *sqlx.DB }

func NewWorkerRepository(db *sqlx.DB) *WorkerRepository { return &WorkerRepository{db} }

type WorkerGrant struct {
	Target    uuid.UUID
	Epoch     int64
	Operation uuid.UUID
	Machine   uuid.UUID
	Version   int64
}

func (r *WorkerRepository) Create(ctx context.Context, name string, hash []byte, admin uuid.UUID) (uuid.UUID, error) {
	var target uuid.UUID
	err := r.db.QueryRowContext(ctx, `WITH target AS (INSERT INTO execution_targets(kind,name) VALUES('remote',$1) RETURNING id)
 INSERT INTO execution_target_enrollments(target_id,token_hash,expires_at,created_by)
 SELECT id,$2,clock_timestamp()+interval '10 minutes',$3 FROM target RETURNING target_id`, name, hash, admin).Scan(&target)
	return target, err
}

func (r *WorkerRepository) Enroll(ctx context.Context, token, key []byte, marker uuid.UUID, until time.Time) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRowContext(ctx, `WITH consumed AS (
 UPDATE execution_target_enrollments e SET consumed_at=clock_timestamp() FROM execution_targets t
 WHERE e.target_id=t.id AND t.kind='remote' AND t.administrative_state IN ('active','draining')
 AND e.token_hash=$1 AND e.consumed_at IS NULL AND e.expires_at>clock_timestamp() RETURNING e.target_id)
 INSERT INTO execution_target_workers(target_id,key_hash,data_root_marker,credential_expires_at)
 SELECT target_id,$2,$3,$4 FROM consumed RETURNING target_id`, token, key, marker, until).Scan(&id)
	return id, err
}

const enabledWorker = ` w.target_id=t.id AND t.kind='remote' AND t.administrative_state IN ('active','draining')
 AND w.revoked_at IS NULL AND w.credential_expires_at>clock_timestamp() `
const liveSession = enabledWorker + ` AND w.target_id=$1 AND w.session_epoch=$2 AND w.last_heartbeat>clock_timestamp()-interval '45 seconds' `

func (r *WorkerRepository) Connect(ctx context.Context, id uuid.UUID, key []byte, marker uuid.UUID, protocol int) (int64, error) {
	var epoch int64
	err := r.db.QueryRowContext(ctx, `UPDATE execution_target_workers w SET session_epoch=session_epoch+1,last_heartbeat=clock_timestamp(),health=NULL,protocol=$4 FROM execution_targets t
 WHERE `+enabledWorker+` AND w.target_id=$1 AND w.key_hash=$2 AND w.data_root_marker=$3 RETURNING session_epoch`, id, key, marker, protocol).Scan(&epoch)
	return epoch, err
}
func (r *WorkerRepository) Renew(ctx context.Context, id uuid.UUID, key []byte, until time.Time) error {
	var ok bool
	return r.db.QueryRowContext(ctx, `UPDATE execution_target_workers w SET credential_expires_at=$3 FROM execution_targets t WHERE `+enabledWorker+` AND w.target_id=$1 AND w.key_hash=$2 RETURNING true`, id, key, until).Scan(&ok)
}
func (r *WorkerRepository) Revoke(ctx context.Context, id, admin uuid.UUID) error {
	var ok bool
	return r.db.QueryRowContext(ctx, `WITH disabled AS (UPDATE execution_targets SET administrative_state='disabled' WHERE id=$1 AND kind='remote' RETURNING id),
 fence AS (UPDATE execution_target_workers SET revoked_at=clock_timestamp(),revoked_by=$2,session_epoch=session_epoch+1 FROM disabled WHERE target_id=disabled.id)
 SELECT true FROM disabled`, id, admin).Scan(&ok)
}

type WorkerStatus struct {
	ID             uuid.UUID       `db:"id" json:"id"`
	Name           string          `db:"name" json:"name"`
	State          string          `db:"administrative_state" json:"administrative_state"`
	KeyFingerprint *string         `db:"fingerprint" json:"key_fingerprint"`
	Marker         *uuid.UUID      `db:"data_root_marker" json:"data_root_marker"`
	Epoch          *int64          `db:"session_epoch" json:"session_epoch"`
	Protocol       *int            `db:"protocol" json:"protocol"`
	Expires        *time.Time      `db:"credential_expires_at" json:"credential_expires_at"`
	Revoked        *time.Time      `db:"revoked_at" json:"revoked_at"`
	LastHeartbeat  *time.Time      `db:"last_heartbeat" json:"last_heartbeat"`
	Online         bool            `db:"online" json:"online"`
	Health         json.RawMessage `db:"health" json:"health"`
}

func (r *WorkerRepository) List(ctx context.Context) ([]WorkerStatus, error) {
	rows := []WorkerStatus{}
	err := r.db.SelectContext(ctx, &rows, `SELECT t.id,t.name,t.administrative_state,encode(w.key_hash,'hex') fingerprint,w.data_root_marker,w.session_epoch,w.protocol,w.credential_expires_at,w.revoked_at,w.last_heartbeat,coalesce((`+enabledWorker+`) AND w.last_heartbeat>clock_timestamp()-interval '45 seconds',false) online,coalesce(w.health,'null'::jsonb) health
 FROM execution_targets t LEFT JOIN execution_target_workers w ON w.target_id=t.id WHERE t.kind='remote' ORDER BY t.name`)
	return rows, err
}
func (r *WorkerRepository) Heartbeat(ctx context.Context, id uuid.UUID, epoch int64, health json.RawMessage) error {
	var ok bool
	return r.db.QueryRowContext(ctx, `UPDATE execution_target_workers w SET last_heartbeat=clock_timestamp(),health=$3 FROM execution_targets t
 WHERE `+liveSession+` RETURNING true`, id, epoch, health).Scan(&ok)
}
func WorkerLeaseOwner(target uuid.UUID, epoch int64) string {
	return fmt.Sprintf("worker/%s/%d", target, epoch)
}
func (r *WorkerRepository) Lease(ctx context.Context, id uuid.UUID, epoch int64, limit int) ([]domain.DevMachineOperation, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var ok bool
	if err = tx.QueryRowContext(ctx, `SELECT true FROM execution_target_workers w,execution_targets t WHERE `+liveSession+` FOR SHARE OF w,t`, id, epoch).Scan(&ok); err != nil {
		return nil, err
	}
	ops, err := leaseTargetOperations(ctx, tx, id, epoch, WorkerLeaseOwner(id, epoch), limit, 2*time.Minute)
	if err != nil {
		return nil, err
	}
	return ops, tx.Commit()
}

// Serialize each authorized effect with session replacement, disabling, generation changes and lease transfer.
const workerLeaseSQL = `SELECT o.lease_expires_at FROM execution_target_workers w, execution_targets t,
 dev_machine_operations o JOIN dev_machines m ON m.id=o.machine_id
 WHERE ` + liveSession + ` AND m.execution_target_id=w.target_id AND o.id=$3 AND m.id=$4 AND o.lease_version=$5 AND o.session_epoch=$2
 AND o.status='leased' AND o.lease_expires_at>clock_timestamp()
`
const allowedGeneration = ` (o.generation=m.generation OR (o.generation<m.generation AND o.action IN ('teardown','cancel_agent','terminate_terminal','purge_task_session','cleanup_task','stop_preview','validate_agent','resize')))
`
const workerLocks = ` FOR SHARE OF w,t FOR NO KEY UPDATE OF o,m`
const workerFenceSQL = workerLeaseSQL + " AND " + allowedGeneration + workerLocks
const workerStoreFenceSQL = workerLeaseSQL + " AND (" + allowedGeneration + " OR m.generation=$6)" + workerLocks

func (g WorkerGrant) args() []any { return []any{g.Target, g.Epoch, g.Operation, g.Machine, g.Version} }

var ErrWorkerFence = errors.New("worker lease or session is no longer current")

func workerFenceError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkerFence
	}
	return err
}

func (r *WorkerRepository) WithGrant(ctx context.Context, g WorkerGrant, effect func(time.Time) error) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var until time.Time
	if err = tx.QueryRowContext(ctx, workerFenceSQL, g.args()...).Scan(&until); err != nil {
		return workerFenceError(err)
	}
	if err = effect(until); err != nil {
		return err
	}
	return tx.Commit()
}

// Queue one reusable, low-priority reconcile operation per idle remote machine.
// It goes through exactly the same lease and executor as user-initiated work.
func (r *WorkerRepository) QueueReconcile(ctx context.Context, target uuid.UUID, epoch int64) error {
	// Physical teardown has already been confirmed. Finish pending permanent
	// deletes centrally even if the worker disconnected before its final ack.
	_, err := r.db.ExecContext(ctx, `DELETE FROM dev_machines WHERE id IN (
		SELECT m.id FROM dev_machines m JOIN execution_target_workers w ON w.target_id=m.execution_target_id
		JOIN execution_targets t ON t.id=w.target_id WHERE `+liveSession+`
		AND m.delete_requested_at IS NOT NULL AND `+machineSettled+` AND NOT `+machineHasActiveOperation+`
		AND NOT `+machineHasAgentTaskHistory+` ORDER BY m.delete_requested_at LIMIT 64 FOR UPDATE OF m SKIP LOCKED)`, target, epoch)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `WITH queued AS (INSERT INTO dev_machine_operations(machine_id,workspace_id,action,generation,idempotency_key)
 SELECT m.id,m.workspace_id,'reconcile',m.generation,'worker-reconcile' FROM dev_machines m
 JOIN execution_target_workers w ON w.target_id=m.execution_target_id JOIN execution_targets t ON t.id=w.target_id
 WHERE `+liveSession+` AND (m.status IN ('running','spawning','stopping','tearing_down','paused','failed') OR m.desired_status<>m.status OR m.reserved_cpu_millis>0)
 AND NOT EXISTS(SELECT FROM dev_machine_operations o WHERE o.machine_id=m.id AND (o.status IN ('pending','leased') OR (o.idempotency_key='worker-reconcile' AND o.updated_at>now()-interval '30 seconds')))
 ORDER BY m.updated_at,m.id LIMIT 64
 ON CONFLICT(machine_id,idempotency_key) DO UPDATE SET status='pending',generation=excluded.generation,attempts=0,completed_at=NULL,available_at=now(),error_code=NULL,error_message=NULL
 WHERE dev_machine_operations.status IN ('completed','failed','cancelled') RETURNING id)
 DELETE FROM worker_command_acceptances WHERE operation_id IN (SELECT id FROM queued)`, target, epoch)
	return err
}

// WithHandoff keeps the existing action authorization and the lease fence
// locked until the encrypted command has been written to the worker.
func (r *WorkerRepository) WithHandoff(ctx context.Context, g WorkerGrant, method string, effect func(time.Time) error) error {
	switch method {
	case "Spawn", "Start", "SyncAgentSignIns", "PrepareCheckout", "RunAgent", "SyncCheckout", "PublishCheckout", "RunCommand", "RunTool", "RunManualCheck", "StartPreview", "StageAttachments", "WriteLiveInbox":
	default:
		return r.WithGrant(ctx, g, effect)
	}
	var op domain.DevMachineOperation
	if err := r.db.GetContext(ctx, &op, "SELECT * FROM dev_machine_operations WHERE id=$1 AND machine_id=$2", g.Operation, g.Machine); err != nil {
		return workerFenceError(err)
	}
	repo := NewDevMachineRepository(r.db)
	var tx *sqlx.Tx
	var err error
	switch {
	case op.Action == domain.DevMachineOpPublishAgent:
		tx, _, _, err = repo.publicationTransaction(ctx, op)
	case method == "RunCommand":
		tx, _, err = repo.commandRunTransaction(ctx, op)
	case method == "RunTool":
		tx, _, err = repo.toolRunTransaction(ctx, op)
	case method == "RunManualCheck":
		tx, _, _, err = repo.manualCheckTransaction(ctx, op)
	case op.Action == domain.DevMachineOpRunAgent && op.AgentRunID != nil:
		tx, err = beginAuthorizedAgentRun(ctx, r.db, *op.AgentRunID)
	default:
		tx, err = r.db.BeginTxx(ctx, nil)
	}
	if err != nil {
		return workerFenceError(err)
	}
	defer tx.Rollback()
	var ok bool
	if err = tx.QueryRowContext(ctx, `SELECT true FROM dev_machines m JOIN workspace_members wm ON wm.workspace_id=m.workspace_id AND wm.user_id=m.created_by_user_id
 JOIN dev_machine_workspace_policies p ON p.workspace_id=m.workspace_id
 WHERE m.id=$1 AND p.enabled AND wm.role<>'guest'
 AND NOT EXISTS(SELECT 1 FROM workspace_privacy WHERE workspace_id=m.workspace_id)
 AND ($2 NOT IN ('Spawn','Start') OR ((NOT m.sudo_enabled OR p.allow_sudo)
 AND (p.allow_docker OR NOT EXISTS(SELECT 1 FROM dev_machine_services s WHERE s.machine_id=m.id AND s.service_type='docker'))))
 FOR SHARE OF wm,p`, g.Machine, method).Scan(&ok); err != nil {
		return workerFenceError(err)
	}
	if method == "RunAgent" {
		if op.AgentRunID == nil {
			return ErrWorkerFence
		}
		if err = tx.QueryRowContext(ctx, `SELECT true FROM dev_machine_agent_runs a
 JOIN dev_machine_agent_providers provider ON provider.machine_id=a.machine_id AND provider.provider_id=a.provider_id
 JOIN dev_machine_workspace_policies p ON p.workspace_id=a.workspace_id
 JOIN workspace_members requester ON requester.workspace_id=a.workspace_id AND requester.user_id=a.requested_by_user_id
 WHERE a.id=$1 AND a.machine_id=$2 AND a.status IN ('queued','starting','running','waiting_input')
 AND requester.role<>'guest' AND provider.enabled AND ((provider.is_custom AND p.allow_custom_providers)
 OR (NOT provider.is_custom AND p.allowed_providers ? a.provider_id)) FOR SHARE OF a,provider,p,requester`, op.AgentRunID, g.Machine).Scan(&ok); err != nil {
			return workerFenceError(err)
		}
	}
	var until time.Time
	if err = tx.QueryRowContext(ctx, workerFenceSQL, g.args()...).Scan(&until); err != nil {
		return workerFenceError(err)
	}
	if err = effect(until); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *WorkerRepository) Settled(ctx context.Context, g WorkerGrant) bool {
	var closed bool
	err := r.db.GetContext(ctx, &closed, `SELECT o.status IN ('completed','failed','cancelled') FROM dev_machine_operations o
 JOIN dev_machines m ON m.id=o.machine_id JOIN execution_targets t ON t.id=m.execution_target_id JOIN execution_target_workers w ON w.target_id=t.id
 WHERE `+liveSession+` AND o.id=$3 AND m.id=$4 AND o.lease_version=$5 AND o.session_epoch=$2`, g.args()...)
	return err == nil && closed
}
func (r *WorkerRepository) Disconnect(ctx context.Context, id uuid.UUID, epoch int64) error {
	_, err := r.db.ExecContext(ctx, "UPDATE execution_target_workers SET session_epoch=session_epoch+1 WHERE target_id=$1 AND session_epoch=$2", id, epoch)
	return err
}

// Local finalizers run after FailOperation. The operation-bound manager must
// finish dependent rows while its own lease still authorizes the transaction.
func (r *DevMachineRepository) finalizingOperationState(id uuid.UUID) string {
	if r.workerMachine != nil && id == r.workerOperation {
		return "'leased'"
	}
	return "'failed'"
}

// AcceptCommand commits the receipt before the worker can cross the Docker
// boundary. A previous receipt for the same step requires recovery even when
// the worker has lost its local journal.
func (r *WorkerRepository) AcceptCommand(ctx context.Context, g WorkerGrant, step string, command uuid.UUID) (recovery bool, err error) {
	err = r.db.GetContext(ctx, &recovery, `WITH authorized AS (`+workerFenceSQL+`),
		inserted AS (INSERT INTO worker_command_acceptances(operation_id,step,command_id)
			SELECT $3,$6,$7 FROM authorized ON CONFLICT DO NOTHING RETURNING 1)
		SELECT NOT EXISTS (SELECT FROM inserted) FROM authorized`, append(g.args(), step, command)...)
	return recovery, workerFenceError(err)
}

func (r *WorkerRepository) ReleaseCommand(ctx context.Context, g WorkerGrant, step string, command uuid.UUID) error {
	var released bool
	err := r.db.GetContext(ctx, &released, `WITH authorized AS (`+workerFenceSQL+`)
		DELETE FROM worker_command_acceptances USING authorized
		WHERE operation_id=$3 AND step=$6 AND command_id=$7 RETURNING true`, append(g.args(), step, command)...)
	return workerFenceError(err)
}
