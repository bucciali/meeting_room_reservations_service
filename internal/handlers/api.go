package handlers

import (
	"encoding/json"
	"errors"
	"meeting_room_reservations_service/internal/auth"
	"meeting_room_reservations_service/internal/db"
	"meeting_room_reservations_service/internal/response"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

type CreateRoomRequest struct {
	Name        string  `json:"name"`
	Description *string `json:"description"`
	Capacity    *int    `json:"capacity"`
}

type CreateScheduleRequest struct {
	DaysOfWeek []int  `json:"daysOfWeek"`
	StartTime  string `json:"startTime"`
	EndTime    string `json:"endTime"`
}

type DummyLoginRequest struct {
	Role string `json:"role"`
}

type TokenResponse struct {
	Token string `json:"token"`
}

type CreateBookingRequest struct {
	SlotID               string `json:"slotId"`
	CreateConferenceLink bool   `json:"createConferenceLink"`
}

type PaginationResponse struct {
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
	Total    int `json:"total"`
}

func GetBookingsListHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page := 1
		pageSize := 20

		pageStr := r.URL.Query().Get("page")
		if pageStr != "" {
			parsedPage, err := strconv.Atoi(pageStr)
			if err != nil || parsedPage < 1 {
				response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid page")
				return
			}
			page = parsedPage
		}

		pageSizeStr := r.URL.Query().Get("pageSize")
		if pageSizeStr != "" {
			parsedPageSize, err := strconv.Atoi(pageSizeStr)
			if err != nil || parsedPageSize < 1 || parsedPageSize > 100 {
				response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid pageSize")
				return
			}
			pageSize = parsedPageSize
		}

		offset := (page - 1) * pageSize

		bookings, err := db.GetBookingsPaginated(r.Context(), pageSize, offset, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get bookings")
			return
		}

		total, err := db.CountBookings(r.Context(), pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to count bookings")
			return
		}

		response.WriteJSON(w, http.StatusOK, map[string]any{
			"bookings": bookings,
			"pagination": PaginationResponse{
				Page:     page,
				PageSize: pageSize,
				Total:    total,
			},
		})
	}
}

func GetMyBookingsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			response.WriteError(w, http.StatusUnauthorized, response.ErrUnauthorized, "user is not authorized")
			return
		}

		bookings, err := db.GetMyFutureBookings(
			r.Context(),
			userID,
			time.Now().UTC(),
			pool,
		)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get bookings")
			return
		}

		response.WriteJSON(w, http.StatusOK, map[string]any{
			"bookings": bookings,
		})
	}
}

func CancelBookingHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		bookingId := chi.URLParam(r, "bookingId")
		if bookingId == "" {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "bookingId is required")
			return
		}
		if _, err := uuid.Parse(bookingId); err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid bookingId")
			return
		}
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			response.WriteError(w, http.StatusUnauthorized, response.ErrUnauthorized, "user is not authorized")
			return
		}

		booking, err := db.GetBookingByID(r.Context(), bookingId, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get booking")
			return
		}

		if booking == nil {
			response.WriteError(w, http.StatusNotFound, response.ErrBookingNotFound, "booking not found")
			return
		}
		if booking.Status == "cancelled" {
			response.WriteJSON(w, http.StatusOK, map[string]any{
				"booking": booking,
			})
			return
		}

		if booking.UserID != userID {
			response.WriteError(w, http.StatusForbidden, response.ErrForbidden, "cannot cancel another user's booking")
			return
		}

		updatedBooking, err := db.CancelBooking(r.Context(), bookingId, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to cancel booking")
			return
		}

		response.WriteJSON(w, http.StatusOK, map[string]any{
			"booking": updatedBooking,
		})

	}

}

func CreateBookingHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var cb CreateBookingRequest
		err := json.NewDecoder(r.Body).Decode(&cb)
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid request body")
			return
		}
		if cb.SlotID == "" {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "slotId is required")
			return
		}
		if _, err := uuid.Parse(cb.SlotID); err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid slotId")
			return
		}
		userID, ok := auth.GetUserFromContext(r.Context())
		if !ok {
			response.WriteError(w, http.StatusUnauthorized, response.ErrUnauthorized, "user is not authorized")
			return
		}
		slot, err := db.GetSlotByID(r.Context(), cb.SlotID, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get slot")
			return
		}
		if slot == nil {
			response.WriteError(w, http.StatusNotFound, response.ErrSlotNotFound, "slot not found")
			return
		}

		if slot.Start.Before(time.Now().UTC()) {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "cannot book a slot in the past")
			return
		}
		booking, err := db.CreateBooking(r.Context(), cb.SlotID, cb.CreateConferenceLink, userID, pool)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				response.WriteError(w, http.StatusConflict, response.ErrSlotAlreadyBooked, "slot is already booked")
				return
			}

			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to create booking")
			return
		}

		response.WriteJSON(w, http.StatusCreated, map[string]any{
			"booking": booking,
		})

	}
}

func GetSlotsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomIDStr := chi.URLParam(r, "roomId")
		if roomIDStr == "" {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "roomId is required")
			return
		}
		if _, err := uuid.Parse(roomIDStr); err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid roomId")
			return
		}
		dateStr := r.URL.Query().Get("date")
		if dateStr == "" {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "date is required")
			return
		}
		date, err := time.Parse("2006-01-02", dateStr)
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid date format, use YYYY-MM-DD")
			return
		}
		room, err := db.GetRoomByID(r.Context(), roomIDStr, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get room")
			return
		}
		if room == nil {
			response.WriteError(w, http.StatusNotFound, response.ErrRoomNotFound, "room not found")
			return
		}

		schedule, err := db.GetScheduleByRoomId(r.Context(), roomIDStr, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get schedule")
			return
		}
		if schedule == nil {
			response.WriteJSON(w, http.StatusOK, map[string]any{
				"slots": []db.Slot{},
			})
			return
		}

		err = db.CreateSlotsForDate(r.Context(), roomIDStr, date, schedule, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to create slots")
			return
		}

		slots, err := db.GetAvailableSlotsByRoomAndDate(r.Context(), roomIDStr, date, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get slots")
			return
		}

		response.WriteJSON(w, http.StatusOK, map[string]any{
			"slots": slots,
		})

	}
}

func CreateScheduleHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomId := chi.URLParam(r, "roomId")
		var csh CreateScheduleRequest
		err := json.NewDecoder(r.Body).Decode(&csh)
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid request body")
			return
		}
		defer r.Body.Close()
		if roomId == "" {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "roomId is required")
			return
		}
		if _, err := uuid.Parse(roomId); err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid roomId")
			return
		}
		if len(csh.DaysOfWeek) == 0 {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "days of week are required")
			return
		}
		for _, day := range csh.DaysOfWeek {
			if day < 1 || day > 7 {
				response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "daysOfWeek must contain values from 1 to 7")
				return
			}
		}
		startTime, err := time.Parse("15:04", csh.StartTime)
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid startTime")
			return
		}
		endTime, err := time.Parse("15:04", csh.EndTime)
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid endTime")
			return
		}
		if !startTime.Before(endTime) {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "startTime must be before endTime")
			return
		}

		if startTime.Minute()%30 != 0 || endTime.Minute()%30 != 0 {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "time must be in 30-minute increments")
			return
		}
		room, err := db.GetRoomByID(r.Context(), roomId, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get room")
			return
		}
		if room == nil {
			response.WriteError(w, http.StatusNotFound, response.ErrRoomNotFound, "room not found")
			return
		}

		exists, err := db.ScheduleExists(r.Context(), roomId, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to check schedule")
			return
		}
		if exists {
			response.WriteError(w, http.StatusConflict, response.ErrScheduleExists, "schedule already exists")
			return
		}
		schedule, err := db.CreateSchedule(r.Context(), csh.DaysOfWeek, startTime, endTime, roomId, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to create schedule")
			return
		}
		response.WriteJSON(w, http.StatusCreated, map[string]any{
			"schedule": schedule,
		})

	}
}

func GetRoomsHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rooms, err := db.GetRooms(r.Context(), pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to get rooms")
			return
		}
		response.WriteJSON(w, http.StatusOK, map[string]any{
			"rooms": rooms,
		})
	}
}

func CreateRoomHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var cr CreateRoomRequest
		err := json.NewDecoder(r.Body).Decode(&cr)
		defer r.Body.Close()
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid request body")
			return
		}

		if strings.TrimSpace(cr.Name) == "" {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "name is required")
			return
		}

		if cr.Capacity != nil && *cr.Capacity <= 0 {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "capacity must be greater than 0")
			return
		}
		room, err := db.CreateRoom(r.Context(), cr.Name, cr.Description, cr.Capacity, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to create room")
			return
		}
		response.WriteJSON(w, http.StatusCreated, map[string]any{
			"room": room,
		})

	}
}

func PingDbHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := pool.Ping(r.Context())
		if err != nil {
			log.Error().Err(err).Msg("problems with pinging")
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "database ping failed")
			return
		}
		response.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}

}

func GetInfo(w http.ResponseWriter, r *http.Request) {
	response.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func DummyLoginHandler(jwtManager *auth.JWTManager, pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req DummyLoginRequest
		err := json.NewDecoder(r.Body).Decode(&req)
		if err != nil {
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid request body")
			return
		}

		var userID string
		var email string

		switch req.Role {
		case "admin":
			userID = "11111111-1111-1111-1111-111111111111"
			email = "admin@dummy.local"
		case "user":
			userID = "22222222-2222-2222-2222-222222222222"
			email = "user@dummy.local"
		default:
			response.WriteError(w, http.StatusBadRequest, response.ErrInvalidRequest, "invalid role")
			return
		}

		err = db.EnsureUserExists(r.Context(), userID, email, req.Role, pool)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to ensure dummy user")
			return
		}

		token, err := jwtManager.GenerateToken(userID, req.Role)
		if err != nil {
			response.WriteError(w, http.StatusInternalServerError, response.ErrInternalError, "failed to generate token")
			return
		}

		response.WriteJSON(w, http.StatusOK, TokenResponse{
			Token: token,
		})
	}
}
