package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/kuayle/kuayle-backend/internal/middleware"
	"github.com/kuayle/kuayle-backend/internal/repository"
	"github.com/kuayle/kuayle-backend/pkg/response"
	"github.com/labstack/echo/v5"
)

type ExecutionTargetHandler struct {
	store    *repository.WorkerRepository
	sysadmin func(uuid.UUID) bool
}

func NewExecutionTargetHandler(store *repository.WorkerRepository, admin func(uuid.UUID) bool) *ExecutionTargetHandler {
	return &ExecutionTargetHandler{store, admin}
}
func (h *ExecutionTargetHandler) allowed(c *echo.Context) bool {
	c.Response().Header().Set("Cache-Control", "private, no-store")
	return h != nil && h.sysadmin != nil && h.sysadmin(middleware.GetUserID(c))
}
func (h *ExecutionTargetHandler) Create(c *echo.Context) error {
	if !h.allowed(c) {
		return response.Forbidden(c)
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := c.Bind(&in); err != nil || strings.TrimSpace(in.Name) == "" || len(in.Name) > 100 {
		return response.Error(c, 400, "INVALID_TARGET", "Invalid target name")
	}
	b := make([]byte, 32)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	hash := sha256.Sum256([]byte(token))
	id, err := h.store.Create(c.Request().Context(), strings.TrimSpace(in.Name), hash[:], middleware.GetUserID(c))
	if err != nil {
		var conflict *pgconn.PgError
		if errors.As(err, &conflict) && conflict.Code == "23505" {
			return response.Error(c, http.StatusConflict, "TARGET_CREATE_FAILED", "Could not create target")
		}
		return response.InternalError(c)
	}
	return c.JSON(http.StatusCreated, map[string]any{"target_id": id, "enrollment_token": token, "expires_in": 600})
}
func (h *ExecutionTargetHandler) List(c *echo.Context) error {
	if !h.allowed(c) {
		return response.Forbidden(c)
	}
	rows, err := h.store.List(c.Request().Context())
	if err != nil {
		return response.InternalError(c)
	}
	return c.JSON(200, rows)
}
func (h *ExecutionTargetHandler) Revoke(c *echo.Context) error {
	if !h.allowed(c) {
		return response.Forbidden(c)
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return response.Error(c, 400, "INVALID_TARGET", "Invalid target ID")
	}
	if err = h.store.Revoke(c.Request().Context(), id, middleware.GetUserID(c)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return response.NotFound(c, "Execution target")
		}
		return response.InternalError(c)
	}
	return c.NoContent(204)
}
