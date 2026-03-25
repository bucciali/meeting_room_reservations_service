package db

import (
	"context"
	"errors"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

type Room struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description,omitempty"`
	Capacity    *int      `json:"capacity,omitempty"`
	CreatedAt   time.Time `json:"createdAt,omitempty"`
}

type Schedule struct {
	ID         string    `json:"id"`
	RoomID     string    `json:"roomId"`
	StartTime  time.Time `json:"startTime"`
	EndTime    time.Time `json:"endTime"`
	DaysOfWeek []int     `json:"daysOfWeek"`
	CreatedAt  time.Time `json:"createdAt,omitempty"`
}

type Slot struct {
	ID        string    `json:"id"`
	RoomID    string    `json:"roomId"`
	Start     time.Time `json:"start"`
	End       time.Time `json:"end"`
	CreatedAt time.Time `json:"createdAt,omitempty"`
}

type Booking struct {
	ID             string    `json:"id"`
	SlotID         string    `json:"slotId"`
	UserID         string    `json:"userId"`
	Status         string    `json:"status"`
	ConferenceLink *string   `json:"conferenceLink"`
	CreatedAt      time.Time `json:"createdAt,omitempty"`
}

func GenerateConferenceLink() (*string, error) {
	if rand.Intn(2) == 0 {
		return nil, errors.New("failed to generate link")
	}

	link := "https://meet.local/" + uuid.New().String()
	return &link, nil
}

func EnsureUserExists(ctx context.Context, userID, email, role string, pool *pgxpool.Pool) error {
	query := `
		INSERT INTO users (user_id, email, password_hash, role, created_at)
		VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (user_id) DO NOTHING
	`

	_, err := pool.Exec(ctx, query, userID, email, "dummy_hash", role)
	return err
}

func CountBookings(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	query := `SELECT COUNT(*) FROM bookings`
	var count int
	err := pool.QueryRow(ctx, query).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil

}

func GetBookingsPaginated(ctx context.Context, limit, offset int, pool *pgxpool.Pool) ([]Booking, error) {
	query := `SELECT booking_id, slot_id, user_id, status, conference_link, created_at
	FROM bookings
	ORDER BY created_at DESC
	LIMIT $1 OFFSET $2
	`

	rows, err := pool.Query(ctx, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bookings []Booking
	for rows.Next() {
		var booking Booking
		err := rows.Scan(
			&booking.ID,
			&booking.SlotID,
			&booking.UserID,
			&booking.Status,
			&booking.ConferenceLink,
			&booking.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		bookings = append(bookings, booking)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil

}

func GetMyFutureBookings(ctx context.Context, userID string, now time.Time, pool *pgxpool.Pool) ([]Booking, error) {
	query := `SELECT b.booking_id, b.slot_id, b.user_id, b.status, b.conference_link, b.created_at
	FROM bookings b
	JOIN slots s ON s.slot_id = b.slot_id
	WHERE b.user_id = $1 AND s.start_time >= $2
	ORDER BY s.start_time;
	`
	rows, err := pool.Query(ctx, query, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bookings []Booking
	for rows.Next() {
		var booking Booking
		err := rows.Scan(
			&booking.ID,
			&booking.SlotID,
			&booking.UserID,
			&booking.Status,
			&booking.ConferenceLink,
			&booking.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		bookings = append(bookings, booking)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil
}

func CancelBooking(ctx context.Context, bookingID string, pool *pgxpool.Pool) (*Booking, error) {
	query := ` UPDATE bookings
	SET status = 'cancelled'
	WHERE booking_id = $1
	RETURNING booking_id, slot_id, user_id, status, conference_link, created_at
	`
	booking := &Booking{}
	err := pool.QueryRow(ctx, query, bookingID).Scan(
		&booking.ID,
		&booking.SlotID,
		&booking.UserID,
		&booking.Status,
		&booking.ConferenceLink,
		&booking.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return booking, nil
}

func GetBookingByID(ctx context.Context, bookingID string, pool *pgxpool.Pool) (*Booking, error) {
	query := `SELECT booking_id, slot_id, user_id, status, conference_link, created_at
		FROM bookings
		WHERE booking_id = $1
	`
	booking := &Booking{}
	err := pool.QueryRow(ctx, query, bookingID).Scan(
		&booking.ID,
		&booking.SlotID,
		&booking.UserID,
		&booking.Status,
		&booking.ConferenceLink,
		&booking.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return booking, nil

}

func CreateBooking(ctx context.Context, slotId string, createConferenceLink bool, userId string, pool *pgxpool.Pool) (*Booking, error) {

	var link *string
	if createConferenceLink {
		generatedLink, err := GenerateConferenceLink()
		if err != nil {
			log.Warn().Err(err).Msg("failed to generate conference link")
		} else {
			link = generatedLink
		}
	}

	query := `INSERT INTO bookings (slot_id, user_id, status, conference_link)
	VALUES ($1, $2, 'active', $3)
	RETURNING booking_id, slot_id, user_id, status, conference_link, created_at
	`
	booking := &Booking{
		SlotID: slotId,
		UserID: userId,
	}
	err := pool.QueryRow(ctx, query, booking.SlotID, booking.UserID, link).Scan(&booking.ID, &booking.SlotID,
		&booking.UserID, &booking.Status, &booking.ConferenceLink, &booking.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return booking, nil

}

func GetSlotByID(ctx context.Context, slotId string, pool *pgxpool.Pool) (*Slot, error) {
	query := `
	SELECT slot_id, room_id, start_time, end_time, created_at
	FROM slots
	WHERE slot_id = $1
	`
	slot := &Slot{}
	err := pool.QueryRow(ctx, query, slotId).Scan(&slot.ID, &slot.RoomID, &slot.Start, &slot.End, &slot.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return slot, nil
}

func GetAvailableSlotsByRoomAndDate(ctx context.Context, roomID string, date time.Time, pool *pgxpool.Pool) ([]Slot, error) {
	query := `
	SELECT s.slot_id, s.room_id, s.start_time, s.end_time, s.created_at
	FROM slots s
	LEFT JOIN bookings b
  		ON b.slot_id = s.slot_id AND b.status = 'active'
	WHERE s.room_id = $1 AND s.start_time::date = $2::date AND b.slot_id IS NULL
	ORDER BY s.start_time;
	`
	rows, err := pool.Query(ctx, query, roomID, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var slots []Slot
	for rows.Next() {
		var slot Slot
		err := rows.Scan(
			&slot.ID,
			&slot.RoomID,
			&slot.Start,
			&slot.End,
			&slot.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		slots = append(slots, slot)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return slots, nil

}

func CreateSlotsForDate(ctx context.Context, roomID string, date time.Time, schedule *Schedule, pool *pgxpool.Pool) error {
	weekday := MakeWeekDay(date)
	if !containsDay(schedule.DaysOfWeek, weekday) {
		return nil
	}
	windowStart := time.Date(
		date.Year(),
		date.Month(),
		date.Day(),
		schedule.StartTime.Hour(),
		schedule.StartTime.Minute(),
		0,
		0,
		time.UTC,
	)
	windowEnd := time.Date(
		date.Year(),
		date.Month(),
		date.Day(),
		schedule.EndTime.Hour(),
		schedule.EndTime.Minute(),
		0,
		0,
		time.UTC,
	)
	query := `
		INSERT INTO slots (room_id, start_time, end_time)
		VALUES ($1, $2, $3)
		ON CONFLICT (room_id, start_time) DO NOTHING
	`

	for slotStart := windowStart; slotStart.Before(windowEnd); slotStart = slotStart.Add(30 * time.Minute) {
		slotEnd := slotStart.Add(30 * time.Minute)

		_, err := pool.Exec(ctx, query, roomID, slotStart, slotEnd)
		if err != nil {
			return err
		}
	}
	return nil
}

func containsDay(days []int, target int) bool {
	for _, day := range days {
		if day == target {
			return true
		}
	}
	return false
}

func MakeWeekDay(date time.Time) int {
	wd := date.Weekday()
	if wd == time.Sunday {
		return 7
	}
	return int(wd)
}

func GetSlotsByRoomAndDate(ctx context.Context, roomId string, date time.Time, pool *pgxpool.Pool) ([]Slot, error) {
	query := `
		SELECT slot_id, room_id, start_time, end_time, created_at
		FROM slots
		WHERE room_id = $1 AND start_time::date = $2::date
		ORDER BY start_time
	`
	rows, err := pool.Query(ctx, query, roomId, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var slots []Slot
	for rows.Next() {
		var slot Slot
		err := rows.Scan(
			&slot.ID,
			&slot.RoomID,
			&slot.Start,
			&slot.End,
			&slot.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		slots = append(slots, slot)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return slots, nil

}

func GetScheduleByRoomId(ctx context.Context, roomId string, pool *pgxpool.Pool) (*Schedule, error) {
	schedule := &Schedule{}
	query := `
		SELECT schedule_id, room_id, start_time, end_time, days_of_week, created_at
		FROM schedules
		WHERE room_id = $1
	`
	err := pool.QueryRow(ctx, query, roomId).Scan(&schedule.ID,
		&schedule.RoomID, &schedule.StartTime, &schedule.EndTime, &schedule.DaysOfWeek, &schedule.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return schedule, nil
}

func ScheduleExists(ctx context.Context, roomId string, pool *pgxpool.Pool) (bool, error) {
	query := `SELECT 1 FROM schedules WHERE room_id = $1`

	var tmp int
	err := pool.QueryRow(ctx, query, roomId).Scan(&tmp)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

func CreateSchedule(ctx context.Context, daysOfWeek []int, startTime, endTime time.Time, roomId string, pool *pgxpool.Pool) (*Schedule, error) {
	schedule := &Schedule{
		RoomID:     roomId,
		StartTime:  startTime,
		EndTime:    endTime,
		DaysOfWeek: daysOfWeek,
	}
	query := `
		insert into schedules(room_id, start_time, end_time, days_of_week)
		values($1, $2, $3, $4)
		returning schedule_id, room_id, start_time, end_time, days_of_week, created_at
	
	
	`
	err := pool.QueryRow(ctx, query, schedule.RoomID, schedule.StartTime, schedule.EndTime, schedule.DaysOfWeek).Scan(
		&schedule.ID, &schedule.RoomID, &schedule.StartTime, &schedule.EndTime, &schedule.DaysOfWeek, &schedule.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return schedule, nil

}

func CreateRoom(ctx context.Context, name string, description *string, capacity *int, pgx *pgxpool.Pool) (*Room, error) {
	room := &Room{
		Name:        name,
		Description: description,
		Capacity:    capacity,
	}

	query := `
        INSERT INTO rooms (name, description, capacity)
        VALUES ($1, $2, $3)
        RETURNING room_id, name, description, capacity, created_at
    `
	err := pgx.QueryRow(ctx, query,
		room.Name,
		room.Description,
		room.Capacity,
	).Scan(
		&room.ID,
		&room.Name,
		&room.Description,
		&room.Capacity,
		&room.CreatedAt,
	)

	if err != nil {
		return nil, err
	}
	return room, nil

}
func GetRoomByID(ctx context.Context, roomId string, pool *pgxpool.Pool) (*Room, error) {
	query := `
		SELECT room_id, name, description, capacity, created_at
		FROM rooms
		WHERE room_id = $1
	`

	room := &Room{}
	err := pool.QueryRow(ctx, query, roomId).Scan(
		&room.ID,
		&room.Name,
		&room.Description,
		&room.Capacity,
		&room.CreatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	return room, nil
}

func GetRooms(ctx context.Context, pool *pgxpool.Pool) ([]Room, error) {
	query := `SELECT room_id, name, description, capacity, created_at
		FROM rooms
		ORDER BY created_at DESC;
	`
	rows, err := pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var rooms []Room
	for rows.Next() {
		var room Room
		err := rows.Scan(
			&room.ID,
			&room.Name,
			&room.Description,
			&room.Capacity,
			&room.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		rooms = append(rooms, room)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return rooms, nil

}

func NewPostgresPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {

		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
