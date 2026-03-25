package router

import (
	"meeting_room_reservations_service/internal/auth"
	"meeting_room_reservations_service/internal/handlers"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewRouter(pool *pgxpool.Pool, jwtManager *auth.JWTManager) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/_info", handlers.GetInfo)
	r.Post("/dummyLogin", handlers.DummyLoginHandler(jwtManager, pool))

	r.Group(func(authenticated chi.Router) {
		authenticated.Use(auth.AuthMiddleware(jwtManager))

		authenticated.Get("/rooms/list", handlers.GetRoomsHandler(pool))
		authenticated.Get("/rooms/{roomId}/slots/list", handlers.GetSlotsHandler(pool))
	})

	r.Group(func(admin chi.Router) {
		admin.Use(auth.AuthMiddleware(jwtManager))
		admin.Use(auth.RequireRole("admin"))

		admin.Get("/db/ping", handlers.PingDbHandler(pool))
		admin.Post("/rooms/create", handlers.CreateRoomHandler(pool))
		admin.Post("/rooms/{roomId}/schedule/create", handlers.CreateScheduleHandler(pool))
		admin.Get("/bookings/list", handlers.GetBookingsListHandler(pool))
	})

	r.Group(func(user chi.Router) {
		user.Use(auth.AuthMiddleware(jwtManager))
		user.Use(auth.RequireRole("user"))

		user.Post("/bookings/create", handlers.CreateBookingHandler(pool))
		user.Post("/bookings/{bookingId}/cancel", handlers.CancelBookingHandler(pool))
		user.Get("/bookings/my", handlers.GetMyBookingsHandler(pool))
	})

	return r
}
