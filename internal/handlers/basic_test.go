package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"meeting_room_reservations_service/internal/auth"

	"github.com/stretchr/testify/require"
)

func TestGetInfo(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/_info", nil)
	rr := httptest.NewRecorder()

	GetInfo(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Contains(t, rr.Body.String(), `"status":"ok"`)
}

func TestDummyLogin_InvalidRole(t *testing.T) {
	jm := auth.NewJWTManager("test-secret")

	req := httptest.NewRequest(http.MethodPost, "/dummyLogin", strings.NewReader(`{"role":"superman"}`))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()

	handler := DummyLoginHandler(jm, nil)
	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusBadRequest, rr.Code)
	require.Contains(t, rr.Body.String(), "invalid role")
}

func TestDummyLogin_InvalidBody(t *testing.T) {
	jm := auth.NewJWTManager("test-secret")

	req := httptest.NewRequest(http.MethodPost, "/dummyLogin", strings.NewReader(`{invalid json`))
	req.Header.Set("Content-Type", "application/json")

	rr := httptest.NewRecorder()

	handler := DummyLoginHandler(jm, nil)
	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusBadRequest, rr.Code)
	require.Contains(t, rr.Body.String(), "invalid request body")
}

func TestAuthMiddleware_MissingHeader(t *testing.T) {
	jm := auth.NewJWTManager("test-secret")

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := auth.AuthMiddleware(jm)(next)

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusUnauthorized, rr.Code)
	require.Contains(t, rr.Body.String(), "missing authorization header")
}
