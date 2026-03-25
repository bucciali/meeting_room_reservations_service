package response

import (
	"encoding/json"
	"net/http"
)

const (
	ErrInvalidRequest    = "INVALID_REQUEST"
	ErrUnauthorized      = "UNAUTHORIZED"
	ErrNotFound          = "NOT_FOUND"
	ErrRoomNotFound      = "ROOM_NOT_FOUND"
	ErrSlotNotFound      = "SLOT_NOT_FOUND"
	ErrSlotAlreadyBooked = "SLOT_ALREADY_BOOKED"
	ErrBookingNotFound   = "BOOKING_NOT_FOUND"
	ErrForbidden         = "FORBIDDEN"
	ErrScheduleExists    = "SCHEDULE_EXISTS"
	ErrInternalError     = "INTERNAL_ERROR"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	err := json.NewEncoder(w).Encode(v)
	if err != nil {
		http.Error(w, "failed to encode response", http.StatusInternalServerError)
	}
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	resp := ErrorResponse{
		Error: ErrorBody{
			Code:    code,
			Message: message,
		},
	}
	WriteJSON(w, status, resp)
}
