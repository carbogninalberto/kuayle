package worker

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/domain"
	"github.com/kuayle/kuayle-backend/internal/machine"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/stretchr/testify/require"
)

func TestInterruptedCommandAfterRestart(t *testing.T) {
	for _, method := range []string{"RunCommand", "PublishCheckout"} {
		t.Run(method, func(t *testing.T) {
			journal := Journal{Dir: t.TempDir()}
			op := uuid.New()
			require.NoError(t, journal.Accept(op, method))
			restarted := Journal{Dir: journal.Dir}
			require.ErrorIs(t, restarted.Accept(op, method), ErrAmbiguous)
		})
	}
}
func TestDuplicateObserverOutput(t *testing.T) {
	var seq observationSequence
	writes := 0
	persist := func() error { writes++; return nil }
	require.NoError(t, seq.apply(1, persist))
	require.NoError(t, seq.apply(1, persist))
	require.Error(t, seq.apply(3, persist))
	require.Equal(t, 1, writes)
}

func TestWorkerRejectsStaleLeaseAndDuplicateCommandBeforeExecution(t *testing.T) {
	j := Journal{Dir: t.TempDir()}
	op := uuid.New()
	h := commandHeader{ID: uuid.New(), Method: "Inspect", Grant: repository.WorkerGrant{Operation: op, Target: uuid.New(), Machine: uuid.New(), Epoch: 2, Version: 2}}
	require.NoError(t, j.begin(h))
	require.Error(t, j.begin(h))
	h.ID = uuid.New()
	h.Grant.Version = 1
	require.ErrorIs(t, j.begin(h), repository.ErrWorkerFence)
	h.Grant.Version = 2
	h.Grant.Epoch = 3
	require.ErrorIs(t, j.begin(h), repository.ErrWorkerFence)
	h.Grant.Version = 3
	h.Grant.Epoch = 1
	require.ErrorIs(t, j.begin(h), repository.ErrWorkerFence)
}

type uncertainRuntime struct {
	machine.WorkerRuntime
	calls int
}

func (r *uncertainRuntime) RunCommand(context.Context, *domain.DevMachine, *domain.CommandRun, string, string, *machine.AgentObserver) (*machine.AgentExecution, error) {
	r.calls++
	return nil, errors.New("lost Docker response")
}
func (r *uncertainRuntime) PublishCheckout(context.Context, *domain.DevMachine, []domain.DevMachineService, *domain.DevMachineCheckout, machine.PublishRequest) (string, error) {
	r.calls++
	return "", errors.New("lost push response")
}
func TestExecutorNeverRepeatsUncertainSideEffect(t *testing.T) {
	for _, method := range []string{"RunCommand", "PublishCheckout"} {
		t.Run(method, func(t *testing.T) {
			rt := &uncertainRuntime{}
			e := Executor{Runtime: rt, Journal: Journal{t.TempDir()}}
			h := commandHeader{ID: uuid.New(), Grant: repository.WorkerGrant{Target: uuid.New(), Operation: uuid.New(), Machine: uuid.New(), Version: 1, Epoch: 1}, Method: method}
			var args []any
			if method == "RunCommand" {
				args = []any{&domain.DevMachine{}, &domain.CommandRun{}, "image", "private-value"}
			} else {
				args = []any{&domain.DevMachine{}, []domain.DevMachineService{}, &domain.DevMachineCheckout{}, machine.PublishRequest{Token: "private-value"}}
			}
			payload, err := machine.WorkerArguments(args)
			require.NoError(t, err)
			_, err = e.execute(context.Background(), context.Background(), nil, h, payload, nil)
			require.ErrorIs(t, err, ErrAmbiguous)
			h.ID = uuid.New()
			h.Grant.Epoch++
			h.Grant.Version++
			_, err = e.execute(context.Background(), context.Background(), nil, h, payload, nil)
			require.ErrorIs(t, err, ErrAmbiguous)
			require.Equal(t, 1, rt.calls)
			// A restored identity directory may lack the prior grant's receipts.
			// PostgreSQL still knows this operation may have reached the daemon.
			e.Journal = Journal{Dir: t.TempDir()}
			h.Recovery = true
			_, err = e.execute(context.Background(), context.Background(), nil, h, payload, nil)
			require.ErrorIs(t, err, ErrAmbiguous)
			require.Equal(t, 1, rt.calls)
		})
	}
}

func TestSealedHandoffBindsWorkerAndGrant(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	h := commandHeader{ID: uuid.New(), Grant: repository.WorkerGrant{Target: uuid.New(), Epoch: 1, Version: 2, Operation: uuid.New(), Machine: uuid.New()}, Method: "RunAgent", Expires: time.Now().UTC()}
	cipher, err := seal(&key.PublicKey, h, []byte("run credential"))
	require.NoError(t, err)
	data, err := openCommand(key, h, cipher)
	require.NoError(t, err)
	require.Equal(t, "run credential", string(data))
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	_, err = openCommand(other, h, cipher)
	require.Error(t, err)
	h.Grant.Version++
	_, err = openCommand(key, h, cipher)
	require.Error(t, err)
}

func TestOutputFramesRetainPartialSecretsUntilRecordIsComplete(t *testing.T) {
	var chunks []string
	f := outputFrames{tail: map[string][]byte{}, send: func(_ string, p []byte) error { chunks = append(chunks, string(p)); return nil }}
	require.NoError(t, f.write("stdout", []byte("secret-")))
	require.Empty(t, chunks)
	require.NoError(t, f.write("stdout", []byte("value\nlast")))
	require.Equal(t, []string{"secret-value\n"}, chunks)
	require.Equal(t, []byte("last"), f.tail["stdout"])
}

func TestOversizedWorkerOutputKeepsFollowingRecords(t *testing.T) {
	var output []byte
	f := &outputFrames{tail: map[string][]byte{}, send: func(_ string, p []byte) error { output = append(output, p...); return nil }}
	require.NoError(t, f.write("stdout", []byte("2026-01-01T01:00:00Z secret-prefix")))
	require.NoError(t, f.write("stdout", make([]byte, maxFrame/4)))
	require.NoError(t, f.write("stdout", []byte("secret-suffix\nnext record\n")))
	require.NotContains(t, string(output), "secret")
	require.True(t, strings.HasPrefix(string(output), "2026-01-01T01:00:00Z "))
	require.True(t, strings.HasSuffix(string(output), "\nnext record\n"))
}
