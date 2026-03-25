package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"meeting_room_reservations_service/internal/auth"
	"meeting_room_reservations_service/internal/db"
	"meeting_room_reservations_service/internal/router"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/stretchr/testify/require"
)

func setupTestApp(t *testing.T) http.Handler {
	t.Helper()

	_ = godotenv.Load("../../.env")

	dsn := os.Getenv("DATABASE_URL_TEST")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_URL")
	}
	require.NotEmpty(t, dsn, "DATABASE_URL_TEST or DATABASE_URL must be set")

	ctx := context.Background()
	pool, err := db.NewPostgresPool(ctx, dsn)
	require.NoError(t, err)

	t.Cleanup(func() {
		pool.Close()
	})

	cleanTables(t, pool)

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "Avito_test_otbor"
	}
	jwtManager := auth.NewJWTManager(secret)

	return router.NewRouter(pool, jwtManager)
}

func cleanTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()

	queries := []string{
		`DELETE FROM bookings`,
		`DELETE FROM slots`,
		`DELETE FROM schedules`,
		`DELETE FROM rooms`,
		`DELETE FROM users`,
	}

	ctx := context.Background()
	for _, q := range queries {
		_, err := pool.Exec(ctx, q)
		require.NoError(t, err)
	}
}

func doRequest(t *testing.T, handler http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()

	var buf bytes.Buffer
	if body != nil {
		err := json.NewEncoder(&buf).Encode(body)
		require.NoError(t, err)
	}

	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func getToken(t *testing.T, handler http.Handler, role string) string {
	t.Helper()

	rr := doRequest(t, handler, http.MethodPost, "/dummyLogin", map[string]any{
		"role": role,
	}, "")
	require.Equal(t, http.StatusOK, rr.Code)

	var resp struct {
		Token string `json:"token"`
	}
	err := json.Unmarshal(rr.Body.Bytes(), &resp)
	require.NoError(t, err)
	require.NotEmpty(t, resp.Token)

	return resp.Token
}

func TestE2E_CreateRoomScheduleBooking(t *testing.T) {
	app := setupTestApp(t)

	adminToken := getToken(t, app, "admin")
	userToken := getToken(t, app, "user")
	roomResp := doRequest(t, app, http.MethodPost, "/rooms/create", map[string]any{
		"name":        "Room A",
		"description": "Main room",
		"capacity":    6,
	}, adminToken)
	require.Equal(t, http.StatusCreated, roomResp.Code)

	var createdRoom struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	err := json.Unmarshal(roomResp.Body.Bytes(), &createdRoom)
	require.NoError(t, err)
	require.NotEmpty(t, createdRoom.Room.ID)
	schedulePath := "/rooms/" + createdRoom.Room.ID + "/schedule/create"
	scheduleResp := doRequest(t, app, http.MethodPost, schedulePath, map[string]any{
		"daysOfWeek": []int{1, 2, 3, 4, 5, 6, 7},
		"startTime":  "09:00",
		"endTime":    "11:00",
	}, adminToken)
	require.Equal(t, http.StatusCreated, scheduleResp.Code)
	slotsPath := "/rooms/" + createdRoom.Room.ID + "/slots/list?date=2026-03-26"
	slotsResp := doRequest(t, app, http.MethodGet, slotsPath, nil, userToken)
	require.Equal(t, http.StatusOK, slotsResp.Code)

	var slotsData struct {
		Slots []struct {
			ID string `json:"id"`
		} `json:"slots"`
	}
	err = json.Unmarshal(slotsResp.Body.Bytes(), &slotsData)
	require.NoError(t, err)
	require.NotEmpty(t, slotsData.Slots)
	bookingResp := doRequest(t, app, http.MethodPost, "/bookings/create", map[string]any{
		"slotId": slotsData.Slots[0].ID,
	}, userToken)
	require.Equal(t, http.StatusCreated, bookingResp.Code)

	var bookingData struct {
		Booking struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"booking"`
	}
	err = json.Unmarshal(bookingResp.Body.Bytes(), &bookingData)
	require.NoError(t, err)
	require.NotEmpty(t, bookingData.Booking.ID)
	require.Equal(t, "active", bookingData.Booking.Status)
}

func TestE2E_CancelBookingIdempotent(t *testing.T) {
	app := setupTestApp(t)

	adminToken := getToken(t, app, "admin")
	userToken := getToken(t, app, "user")
	roomResp := doRequest(t, app, http.MethodPost, "/rooms/create", map[string]any{
		"name":        "Room B",
		"description": "Second room",
		"capacity":    4,
	}, adminToken)
	require.Equal(t, http.StatusCreated, roomResp.Code)

	var createdRoom struct {
		Room struct {
			ID string `json:"id"`
		} `json:"room"`
	}
	err := json.Unmarshal(roomResp.Body.Bytes(), &createdRoom)
	require.NoError(t, err)
	schedulePath := "/rooms/" + createdRoom.Room.ID + "/schedule/create"
	scheduleResp := doRequest(t, app, http.MethodPost, schedulePath, map[string]any{
		"daysOfWeek": []int{1, 2, 3, 4, 5, 6, 7},
		"startTime":  "09:00",
		"endTime":    "11:00",
	}, adminToken)
	require.Equal(t, http.StatusCreated, scheduleResp.Code)
	slotsPath := "/rooms/" + createdRoom.Room.ID + "/slots/list?date=2026-03-26"
	slotsResp := doRequest(t, app, http.MethodGet, slotsPath, nil, userToken)
	require.Equal(t, http.StatusOK, slotsResp.Code)

	var slotsData struct {
		Slots []struct {
			ID string `json:"id"`
		} `json:"slots"`
	}
	err = json.Unmarshal(slotsResp.Body.Bytes(), &slotsData)
	require.NoError(t, err)
	require.NotEmpty(t, slotsData.Slots)
	bookingResp := doRequest(t, app, http.MethodPost, "/bookings/create", map[string]any{
		"slotId": slotsData.Slots[0].ID,
	}, userToken)
	require.Equal(t, http.StatusCreated, bookingResp.Code)

	var bookingData struct {
		Booking struct {
			ID string `json:"id"`
		} `json:"booking"`
	}
	err = json.Unmarshal(bookingResp.Body.Bytes(), &bookingData)
	require.NoError(t, err)
	require.NotEmpty(t, bookingData.Booking.ID)

	cancelPath := "/bookings/" + bookingData.Booking.ID + "/cancel"
	cancelResp1 := doRequest(t, app, http.MethodPost, cancelPath, nil, userToken)
	require.Equal(t, http.StatusOK, cancelResp1.Code)

	var cancelData1 struct {
		Booking struct {
			Status string `json:"status"`
		} `json:"booking"`
	}
	err = json.Unmarshal(cancelResp1.Body.Bytes(), &cancelData1)
	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelData1.Booking.Status)
	cancelResp2 := doRequest(t, app, http.MethodPost, cancelPath, nil, userToken)
	require.Equal(t, http.StatusOK, cancelResp2.Code)

	var cancelData2 struct {
		Booking struct {
			Status string `json:"status"`
		} `json:"booking"`
	}
	err = json.Unmarshal(cancelResp2.Body.Bytes(), &cancelData2)
	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelData2.Booking.Status)
}
