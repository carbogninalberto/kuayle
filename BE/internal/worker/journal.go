package worker

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/repository"
)

// Highest accepted grant survives reconnects. Command receipts contain metadata
// only. A repeat of an uncertain publication or approved command needs resolution.
func (j Journal) begin(h commandHeader) error {
	path := filepath.Join(j.Dir, h.Grant.Operation.String()+".grant")
	var previous repository.WorkerGrant
	b, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(b, &previous); err != nil {
			return err
		}
		if previous.Target != h.Grant.Target || previous.Machine != h.Grant.Machine || previous.Epoch > h.Grant.Epoch || previous.Version > h.Grant.Version || (previous.Epoch < h.Grant.Epoch && previous.Version == h.Grant.Version) {
			return repository.ErrWorkerFence
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if previous != h.Grant {
		b, err = json.Marshal(h.Grant)
		if err != nil {
			return err
		}
		if err = atomicFile(path, b); err != nil {
			return err
		}
	}
	return j.Accept(h.ID, "received")
}

type receipt struct {
	Operation uuid.UUID
	Method    string
	Succeeded bool
}

func (j Journal) finish(h commandHeader, succeeded bool) error {
	data, err := json.Marshal(receipt{h.Grant.Operation, h.Method, succeeded})
	if err != nil {
		return err
	}
	return atomicFile(filepath.Join(j.Dir, h.ID.String()+"-received"), data)
}

// Only a validated Git object ID or an exit code can be replayed. Output
// has already passed through the coordinator's observer acknowledgement.
func (j Journal) outcome(h commandHeader, result []json.RawMessage) error {
	if len(result) != 1 {
		return ErrAmbiguous
	}
	var summary []byte
	switch h.Method {
	case "PublishCheckout":
		var commit string
		if json.Unmarshal(result[0], &commit) != nil {
			return ErrAmbiguous
		}
		if commit != "" {
			if _, err := hex.DecodeString(commit); err != nil || (len(commit) != 40 && len(commit) != 64) {
				return ErrAmbiguous
			}
		}
		summary, _ = json.Marshal(commit)
	case "RunCommand":
		var exec *machine.AgentExecution
		if json.Unmarshal(result[0], &exec) != nil || exec == nil {
			return ErrAmbiguous
		}
		summary, _ = json.Marshal(machine.AgentExecution{ExitCode: exec.ExitCode})
	default:
		return nil
	}
	return atomicFile(filepath.Join(j.Dir, h.Grant.Operation.String()+"-"+h.Method), summary)
}
func (j Journal) replay(h commandHeader) ([]json.RawMessage, error) {
	data, err := os.ReadFile(filepath.Join(j.Dir, h.Grant.Operation.String()+"-"+h.Method))
	if err != nil || len(data) == 0 || !json.Valid(data) {
		return nil, ErrAmbiguous
	}
	return []json.RawMessage{data}, nil
}
func (j Journal) operation(id uuid.UUID) (Journal, error) {
	dir := filepath.Join(j.Dir, id.String())
	err := os.Mkdir(dir, 0700)
	if errors.Is(err, os.ErrExist) {
		err = nil
	} else if err == nil {
		err = syncDir(j.Dir)
	}
	return Journal{dir}, err
}

// Remove a marker only after a confirmed failure before execution, or a
// fresh Spawn which returned through Docker's ordinary cleanup.
func (j Journal) forget(h commandHeader) error {
	if err := os.Remove(filepath.Join(j.Dir, h.Grant.Operation.String()+"-"+h.Method)); err != nil {
		return err
	}
	return syncDir(j.Dir)
}
