// Routes, middleware and handlers for the 11 endpoints
package api

// Rollback practice: version 2

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/time/rate"
)

type Server struct {
	store   *Store
	auth    *Auth
	log     *slog.Logger
	perMin  int
	mu      sync.Mutex
	buckets map[string]*rate.Limiter
}

type user struct{ Email, Role string }

// userHandler is a handler that already knows who is calling.
type userHandler func(w http.ResponseWriter, r *http.Request, u user)

func New(store *Store, auth *Auth, log *slog.Logger, perMin int) *Server {
	return &Server{store: store, auth: auth, log: log, perMin: perMin, buckets: map[string]*rate.Limiter{}}
}

// Routes is the whole access table from requirements in one place
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	// Anyone
	mux.HandleFunc("GET /health", s.health)
	mux.HandleFunc("GET /notices", s.notices)

	// Any logged-in user, own rows only
	mux.HandleFunc("GET /me", s.login(s.me))
	mux.HandleFunc("GET /appointments", s.login(s.myAppointments))
	mux.HandleFunc("POST /appointments", s.login(s.book))
	mux.HandleFunc("POST /appointments/{id}/cancel", s.login(s.cancel))
	mux.HandleFunc("GET /assistance", s.login(s.myAssistance))
	mux.HandleFunc("POST /assistance", s.login(s.ask))

	// Doctor and admin only
	mux.HandleFunc("GET /staff/appointments", s.staff(s.allAppointments))
	mux.HandleFunc("GET /staff/assistance", s.staff(s.allAssistance))
	mux.HandleFunc("POST /staff/assistance/{id}/resolve", s.staff(s.resolve))

	return s.logged(mux)
}

// recorder remembers the status code and the caller for the log line
type recorder struct {
	http.ResponseWriter
	status int
	actor  string
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// logged writes one JSON line per request. No token, email or body ever goes in.
func (s *Server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start, id := time.Now(), rand.Text()
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		rec.Header().Set("X-Request-ID", id)
		rec.Header().Set("Cache-Control", "no-store")
		rec.Header().Set("X-Content-Type-Options", "nosniff")
		r.Body = http.MaxBytesReader(rec, r.Body, 16<<10)
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		next.ServeHTTP(rec, r.WithContext(ctx))
		s.log.Info("request", "request_id", id, "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "ms", time.Since(start).Milliseconds(), "actor", rec.actor)
	})
}

// login proves who is calling, then runs the handler
func (s *Server) login(next userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		email, err := s.auth.Email(r.Context(), r.Header.Get("Cf-Access-Jwt-Assertion"))
		if err != nil {
			fail(w, http.StatusUnauthorized, "login required")
			return
		}
		if rec, ok := w.(*recorder); ok {
			rec.actor = hash(email)
		}
		if !s.allow(email) {
			w.Header().Set("Retry-After", "60")
			fail(w, http.StatusTooManyRequests, "too many requests")
			return
		}
		role, err := s.store.Role(r.Context(), email)
		if err != nil {
			s.broken(w, err)
			return
		}
		next(w, r, user{Email: email, Role: role})
	}
}

// staff is login plus a role check
func (s *Server) staff(next userHandler) http.HandlerFunc {
	return s.login(func(w http.ResponseWriter, r *http.Request, u user) {
		if u.Role != "doctor" && u.Role != "admin" {
			fail(w, http.StatusForbidden, "staff only")
			return
		}
		next(w, r, u)
	})
}

// allow is the per-user rate limit
func (s *Server) allow(email string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buckets[email]
	if !ok {
		b = rate.NewLimiter(rate.Limit(float64(s.perMin)/60), s.perMin)
		s.buckets[email] = b
	}
	return b.Allow()
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	send(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) notices(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.Notices(r.Context())
	s.reply(w, http.StatusOK, v, err)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u user) {
	local, _, _ := strings.Cut(u.Email, "@")
	name, err := s.store.EnsurePatient(r.Context(), u.Email, local)
	s.reply(w, http.StatusOK, map[string]string{"email": u.Email, "full_name": name, "role": u.Role}, err)
}

func (s *Server) myAppointments(w http.ResponseWriter, r *http.Request, u user) {
	v, err := s.store.MyAppointments(r.Context(), u.Email)
	s.reply(w, http.StatusOK, v, err)
}

func (s *Server) book(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		Clinic      string    `json:"clinic"`
		ScheduledAt time.Time `json:"scheduled_at"`
	}
	if !read(w, r, &in) {
		return
	}
	if !between(in.Clinic, 2, 120) {
		fail(w, http.StatusUnprocessableEntity, "clinic must be 2 to 120 characters")
		return
	}
	if !in.ScheduledAt.After(time.Now()) {
		fail(w, http.StatusUnprocessableEntity, "cannot book in the past")
		return
	}
	v, err := s.store.Book(r.Context(), u.Email, in.Clinic, in.ScheduledAt)
	s.reply(w, http.StatusCreated, v, err)
}

func (s *Server) cancel(w http.ResponseWriter, r *http.Request, u user) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := s.store.Cancel(r.Context(), u.Email, id)
	s.reply(w, http.StatusOK, v, err)
}

func (s *Server) myAssistance(w http.ResponseWriter, r *http.Request, u user) {
	v, err := s.store.MyAssistance(r.Context(), u.Email)
	s.reply(w, http.StatusOK, v, err)
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		Category string `json:"category"`
		Details  string `json:"details"`
	}
	if !read(w, r, &in) {
		return
	}
	if !between(in.Category, 2, 80) || !between(in.Details, 2, 2000) {
		fail(w, http.StatusUnprocessableEntity, "category must be 2 to 80 characters, details 2 to 2000")
		return
	}
	v, err := s.store.Ask(r.Context(), u.Email, in.Category, in.Details)
	s.reply(w, http.StatusCreated, v, err)
}

func (s *Server) allAppointments(w http.ResponseWriter, r *http.Request, _ user) {
	v, err := s.store.AllAppointments(r.Context())
	s.reply(w, http.StatusOK, v, err)
}

func (s *Server) allAssistance(w http.ResponseWriter, r *http.Request, _ user) {
	v, err := s.store.AllAssistance(r.Context())
	s.reply(w, http.StatusOK, v, err)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request, u user) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := s.store.Resolve(r.Context(), u.Email, id)
	s.reply(w, http.StatusOK, v, err)
}

// reply sends v, or the right error: 404 for ErrNotFound, 500 for everything else
func (s *Server) reply(w http.ResponseWriter, code int, v any, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		fail(w, http.StatusNotFound, "not found")
	case err != nil:
		s.broken(w, err)
	default:
		send(w, code, v)
	}
}

// broken logs the real error for us and tells the caller nothing useful.
func (s *Server) broken(w http.ResponseWriter, err error) {
	s.log.Error("request failed", "request_id", w.Header().Get("X-Request-ID"), "error", err.Error())
	fail(w, http.StatusInternalServerError, "internal error")
}

func send(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	send(w, code, map[string]string{"error": msg})
}

// read parses the JSON body. Unknown fields are refused, so nobody can send an "email".
func read(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

// pathID reads {id}. A bad id is a 404, the same as a missing row.
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		fail(w, http.StatusNotFound, "not found")
		return 0, false
	}
	return id, true
}

func between(s string, lo, hi int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= lo && n <= hi
}

// hash lets us follow one user through the logs without storing the email.
func hash(email string) string {
	sum := sha256.Sum256([]byte(email))
	return hex.EncodeToString(sum[:6])
}
