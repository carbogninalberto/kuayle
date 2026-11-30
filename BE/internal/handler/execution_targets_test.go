package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

func TestExecutionTargetErrorStatuses(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("requires PostgreSQL")
	}
	db, err := repository.Open(dsn)
	require.NoError(t, err)
	defer db.Close()
	h := NewExecutionTargetHandler(repository.NewWorkerRepository(db), func(uuid.UUID) bool { return true })
	for _, tc := range []struct {
		method    string
		cancelled bool
		status    int
	}{
		{"POST", false, 409}, {"DELETE", false, 404}, {"POST", true, 500}, {"DELETE", true, 500},
	} {
		t.Run(tc.method+"/"+http.StatusText(tc.status), func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/", strings.NewReader(`{"name":"local"}`))
			req.Header.Set("Content-Type", "application/json")
			if tc.cancelled {
				ctx, cancel := context.WithCancel(req.Context())
				cancel()
				req = req.WithContext(ctx)
			}
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(req, rec)
			c.SetPathValues(echo.PathValues{{Name: "id", Value: uuid.NewString()}})
			if tc.method == "POST" {
				require.NoError(t, h.Create(c))
			} else {
				require.NoError(t, h.Revoke(c))
			}
			require.Equal(t, tc.status, rec.Code)
		})
	}
}
