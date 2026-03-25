package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"meeting_room_reservations_service/internal/response"

	"github.com/stretchr/testify/require"
)

func TestJWTManager_GenerateAndParseToken(t *testing.T) {
	jm := NewJWTManager("test-secret")

	token, err := jm.GenerateToken("22222222-2222-2222-2222-222222222222", "user")
	require.NoError(t, err)
	require.NotEmpty(t, token)

	claims, err := jm.ParseToken(token)
	require.NoError(t, err)
	require.Equal(t, "22222222-2222-2222-2222-222222222222", claims.UserID)
	require.Equal(t, "user", claims.Role)
}

func TestJWTManager_ParseToken_InvalidToken(t *testing.T) {
	jm := NewJWTManager("test-secret")

	claims, err := jm.ParseToken("abc.def.ghi")
	require.Error(t, err)
	require.Nil(t, claims)
}

func TestContextHelpers(t *testing.T) {
	ctx := WithUserRole(t.Context(), "user-id", "admin")

	userID, ok := GetUserFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, "user-id", userID)

	role, ok := GetRoleFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, "admin", role)
}

func TestRequireRole_Forbidden(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	handler := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(WithUserRole(req.Context(), "user-id", "user"))

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	require.Equal(t, http.StatusForbidden, rr.Code)
	require.Contains(t, rr.Body.String(), response.ErrForbidden)
}
