// Database access. Every query is filtered by the caller's email
package api

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound means "no such row, or it is not yours". Callers must not say which.
var ErrNotFound = errors.New("not found")

type Store struct{ DB *pgxpool.Pool }

type Appointment struct {
	ID          int64     `json:"id" db:"id"`
	Clinic      string    `json:"clinic" db:"clinic"`
	ScheduledAt time.Time `json:"scheduled_at" db:"scheduled_at"`
	Status      string    `json:"status" db:"status"`
}

type StaffAppointment struct {
	Appointment
	PatientName string `json:"patient_name" db:"patient_name"`
}

type Assistance struct {
	ID       int64  `json:"id" db:"id"`
	Category string `json:"category" db:"category"`
	Details  string `json:"details" db:"details"`
	Status   string `json:"status" db:"status"`
}

type Notice struct {
	ID          int64     `json:"id" db:"id"`
	Title       string    `json:"title" db:"title"`
	Body        string    `json:"body" db:"body"`
	PublishedAt time.Time `json:"published_at" db:"published_at"`
}

// list runs a query and turns every row into a T
func list[T any](ctx context.Context, s *Store, sql string, args ...any) ([]T, error) {
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

// one list for exactly one row. No row becomes ErrNotFound.
func one[T any](ctx context.Context, s *Store, sql string, args ...any) (T, error) {
	var zero T
	rows, err := s.DB.Query(ctx, sql, args...)
	if err != nil {
		return zero, err
	}
	v, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[T])
	if errors.Is(err, pgx.ErrNoRows) {
		return zero, ErrNotFound
	}
	return v, err
}

// Role returns "doctor", "admin", or "patient" when the email is not in the staff table
func (s *Store) Role(ctx context.Context, email string) (string, error) {
	var role string
	err := s.DB.QueryRow(ctx, `SELECT role FROM staff WHERE email = $1`, email).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "patient", nil
	}
	return role, err
}

// EnsurePatient creates the patient row on first login and returns the stored name
func (s *Store) EnsurePatient(ctx context.Context, email, name string) (string, error) {
	if _, err := s.DB.Exec(ctx,
		`INSERT INTO patients (email, full_name) VALUES ($1, $2) ON CONFLICT (email) DO NOTHING`, email, name); err != nil {
		return "", err
	}
	var stored string
	err := s.DB.QueryRow(ctx, `SELECT full_name FROM patients WHERE email = $1`, email).Scan(&stored)
	return stored, err
}

func (s *Store) Notices(ctx context.Context) ([]Notice, error) {
	return list[Notice](ctx, s, `SELECT id, title, body, published_at FROM notices ORDER BY published_at DESC LIMIT 100`)
}

func (s *Store) MyAppointments(ctx context.Context, email string) ([]Appointment, error) {
	return list[Appointment](ctx, s,
		`SELECT id, clinic, scheduled_at, status FROM appointments WHERE email = $1 ORDER BY scheduled_at LIMIT 200`, email)
}

func (s *Store) Book(ctx context.Context, email, clinic string, at time.Time) (Appointment, error) {
	return one[Appointment](ctx, s,
		`INSERT INTO appointments (email, clinic, scheduled_at) VALUES ($1, $2, $3)
	RETURNING id, clinic, scheduled_at, status`, email, clinic, at)
}

// Cancel only matches a row with the id AND the owner
func (s *Store) Cancel(ctx context.Context, email string, id int64) (Appointment, error) {
	return one[Appointment](ctx, s,
		`UPDATE appointments SET status = 'cancelled' WHERE id = $1 AND email = $2
	RETURNING id, clinic, scheduled_at, status`, id, email)
}

func (s *Store) MyAssistance(ctx context.Context, email string) ([]Assistance, error) {
	return list[Assistance](ctx, s,
		`SELECT id, category, details, status FROM assistance_requests WHERE email = $1 ORDER BY created_at DESC LIMIT 200`, email)
}

func (s *Store) Ask(ctx context.Context, email, category, details string) (Assistance, error) {
	return one[Assistance](ctx, s,
		`INSERT INTO assistance_requests (email, category, details) VALUES ($1, $2, $3)
	RETURNING id, category, details, status`, email, category, details)
}

func (s *Store) AllAppointments(ctx context.Context) ([]StaffAppointment, error) {
	return list[StaffAppointment](ctx, s,
		`SELECt a.id, a.clinic, a.scheduled_at, a.status, COALESCE(p.full_name, 'Unknown patient') AS patient_name
	FROM appointments a LEFT JOIN patients p ON p.email = a.email ORDER BY a.scheduled_at LIMIT 200`)
}

func (s *Store) AllAssistance(ctx context.Context) ([]Assistance, error) {
	return list[Assistance](ctx, s,
		`SELECT id, category, details, status FROM assistance_requests ORDER BY created_at DESC LIMIT 200`)
}

// Resolve records who did it. A second resolve keeps the first person's name
func (s *Store) Resolve(ctx context.Context, staffEmail string, id int64) (Assistance, error) {
	return one[Assistance](ctx, s,
		`UPDATE assistance_requests
	SET status = 'resolved', resolved_by = COALESCE(resolved_by, $2), resolved_at = COALESCE(resolved_at, now())
	WHERE id = $1 RETURNING id, category, details, status`, id, staffEmail)
}
