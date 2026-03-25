package main

import (
	"context"
	"meeting_room_reservations_service/internal/auth"
	"meeting_room_reservations_service/internal/db"
	"meeting_room_reservations_service/internal/router"
	"net/http"
	"os"
	"os/signal"

	"github.com/joho/godotenv"
	"github.com/rs/zerolog/log"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Warn().Msg("env wasnt readed")
	}
	ctxApp, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal().Msg("dsn is empty")
	}
	log.Info().
		Str("dsn_raw", dsn).
		Msg("dsn from env")

	pool, err := db.NewPostgresPool(ctxApp, dsn)
	if err != nil {
		log.Fatal().Err(err).Msg("problem with creating pool")
	}

	defer pool.Close()
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		log.Fatal().Msg("jwt secret is empty")
	}
	jwtManager := auth.NewJWTManager(jwtSecret)
	r := router.NewRouter(pool, jwtManager)
	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = ":8080"
	}
	log.Info().Str("port", port).Msg("The server started on port")
	err = http.ListenAndServe(port, r)
	if err != nil {
		log.Fatal().Err(err).Msg("server failed to start")
	}
}
