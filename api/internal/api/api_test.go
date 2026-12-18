package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/jackc/pgx/v5/pgxpool"
)

const issuer = "https://test.cloudflareaccess.com"

type rig struct {
	t   *testing.T
	h   http.Handler
	key *rsa.PrivateKey
	db  *pgxpool.Pool
}

// setup wipes the test database, so never point TEST_DATABASE_URL at a real one.
func setup(t *testing.T, perMin int) *rig {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("set TEST_DATABASE_URL first")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	schema, err := os.ReadFile("../../migrations/001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`DROP SCHEMA public CASCADE; CREATE SCHEMA public`,
		string(schema),
		`INSERT INTO staff VALUES ('lim@clinic.test', 'doctor'), ('boss@clinic.test', 'admin')`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	auth := NewAuth(issuer, []string{"main-app", "staff-app"}, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{key.Public()}})
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return &rig{t: t, h: New(&Store{DB: db}, auth, log, perMin).Routes(), key: key, db: db}
}

// token signs a login token. Each bad-token test changes one thing.
func (g *rig) token(key *rsa.PrivateKey, iss, aud, email string, exp time.Time) string {
	g.t.Helper()
	sig, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		g.t.Fatal(err)
	}
	raw, err := jwt.Signed(sig).Claims(map[string]any{
		"iss": iss, "aud": []string{aud}, "email": email, "exp": exp.Unix(), "iat": time.Now().Unix(),
	}).Serialize()
	if err != nil {
		g.t.Fatal(err)
	}
	return raw
}

func (g *rig) send(method, path, token, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		r.Header.Set("Cf-Access-Jwt-Assertion", token)
	}
	w := httptest.NewRecorder()
	g.h.ServeHTTP(w, r)
	return w
}

// as sends a request from a logged-in user ("" = not logged in) and checks the status code.
func (g *rig) as(email, method, path, body string, want int) string {
	g.t.Helper()
	tok := ""
	if email != "" {
		tok = g.token(g.key, issuer, "main-app", email, time.Now().Add(time.Hour))
	}
	w := g.send(method, path, tok, body)
	if w.Code != want {
		g.t.Fatalf("%s %s as %q: got %d, want %d: %s", method, path, email, w.Code, want, w.Body)
	}
	return w.Body.String()
}

func booking() string {
	return `{"clinic":"Cyberjaya","scheduled_at":"` + time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339) + `"}`
}

// Rule 1: only /health and /notices are public.
func TestPublicAndPrivate(t *testing.T) {
	g := setup(t, 1000)
	g.as("", "GET", "/health", "", 200)
	if body := g.as("", "GET", "/notices", "", 200); !strings.Contains(body, "Flu vaccination") {
		t.Fatal(body)
	}
	for _, e := range []string{
		"GET /me", "GET /appointments", "POST /appointments", "POST /appointments/1/cancel", "GET /assistance",
		"POST /assistance", "GET /staff/appointments", "GET /staff/assistance", "POST /staff/assistance/1/resolve",
	} {
		method, path, _ := strings.Cut(e, " ")
		g.as("", method, path, "", 401)
	}
}

// Rule 2: a bad token never works.
func TestBadTokens(t *testing.T) {
	g := setup(t, 1000)
	attacker, _ := rsa.GenerateKey(rand.Reader, 2048)
	later, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	for name, tok := range map[string]string{
		"garbage":      "not.a.token",
		"forged":       g.token(attacker, issuer, "main-app", "ali@x.test", later),
		"expired":      g.token(g.key, issuer, "main-app", "ali@x.test", past),
		"wrong app":    g.token(g.key, issuer, "other-app", "ali@x.test", later),
		"wrong issuer": g.token(g.key, "https://evil.test", "main-app", "ali@x.test", later),
		"no email":     g.token(g.key, issuer, "main-app", "", later),
	} {
		if w := g.send("GET", "/me", tok, ""); w.Code != 401 {
			t.Errorf("%s: got %d, want 401", name, w.Code)
		}
	}
	w := g.send("GET", "/me", g.token(g.key, issuer, "staff-app", "ALI@x.test", later), "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ali@x.test"`) {
		t.Errorf("second app or lower-casing failed: %d %s", w.Code, w.Body)
	}
}

// Rules 3 and 5: Siti cannot see or cancel Ali's appointment, and neither can a doctor.
func TestAppointmentsBelongToOneUser(t *testing.T) {
	g := setup(t, 1000)
	g.as("ali@x.test", "POST", "/appointments", booking(), 201)
	if body := g.as("siti@x.test", "GET", "/appointments", "", 200); strings.TrimSpace(body) != "[]" {
		t.Fatalf("Siti sees %s", body)
	}
	g.as("siti@x.test", "POST", "/appointments/1/cancel", "", 404)
	g.as("lim@clinic.test", "POST", "/appointments/1/cancel", "", 404)
	g.as("ali@x.test", "POST", "/appointments/999/cancel", "", 404)
	g.as("ali@x.test", "POST", "/appointments/abc/cancel", "", 404)
	if body := g.as("ali@x.test", "GET", "/appointments", "", 200); !strings.Contains(body, "booked") {
		t.Fatalf("someone else cancelled it: %s", body)
	}
	if body := g.as("ali@x.test", "POST", "/appointments/1/cancel", "", 200); !strings.Contains(body, "cancelled") {
		t.Fatal(body)
	}
}

func TestBadInput(t *testing.T) {
	g := setup(t, 1000)
	ali := "ali@x.test"
	g.as(ali, "POST", "/appointments", `{"clinic":"Cyberjaya","scheduled_at":"2020-01-01T00:00:00Z"}`, 422)
	g.as(ali, "POST", "/appointments", strings.Replace(booking(), "Cyberjaya", "x", 1), 422)
	g.as(ali, "POST", "/appointments", `{`, 400)
	g.as(ali, "POST", "/appointments", strings.Replace(booking(), "{", `{"email":"siti@x.test",`, 1), 400)
	g.as(ali, "POST", "/assistance", `{"category":"x","details":"y"}`, 422)
	g.as(ali, "POST", "/assistance", `{"category":"`+strings.Repeat("a", 20<<10)+`"}`, 400)
}

// Rule 4: /staff needs a staff role. Resolve records who did it.
func TestStaff(t *testing.T) {
	g := setup(t, 1000)
	g.as("ali@x.test", "GET", "/me", "", 200)
	g.as("ali@x.test", "POST", "/appointments", booking(), 201)
	g.as("ali@x.test", "POST", "/assistance", `{"category":"transport","details":"Need a wheelchair"}`, 201)
	if body := g.as("ali@x.test", "GET", "/assistance", "", 200); !strings.Contains(body, "wheelchair") {
		t.Fatal(body)
	}

	g.as("ali@x.test", "GET", "/staff/appointments", "", 403)
	g.as("ali@x.test", "GET", "/staff/assistance", "", 403)
	g.as("ali@x.test", "POST", "/staff/assistance/1/resolve", "", 403)

	if body := g.as("lim@clinic.test", "GET", "/staff/appointments", "", 200); !strings.Contains(body, `"patient_name":"ali"`) {
		t.Fatal(body)
	}
	g.as("boss@clinic.test", "GET", "/staff/assistance", "", 200)
	g.as("lim@clinic.test", "POST", "/staff/assistance/1/resolve", "", 200)
	g.as("boss@clinic.test", "POST", "/staff/assistance/1/resolve", "", 200)
	g.as("lim@clinic.test", "POST", "/staff/assistance/999/resolve", "", 404)
	g.as("lim@clinic.test", "POST", "/staff/assistance/0/resolve", "", 404)

	var by string
	err := g.db.QueryRow(context.Background(), `SELECT resolved_by FROM assistance_requests WHERE id = 1`).Scan(&by)
	if err != nil || by != "lim@clinic.test" {
		t.Fatalf("resolved_by = %q, %v", by, err)
	}
}

func TestRateLimit(t *testing.T) {
	g := setup(t, 2)
	g.as("ali@x.test", "GET", "/me", "", 200)
	g.as("ali@x.test", "GET", "/me", "", 200)
	g.as("ali@x.test", "GET", "/me", "", 429)
	g.as("siti@x.test", "GET", "/me", "", 200)
}

// A database failure gives a plain 500 and leaks nothing.
func TestDatabaseDown(t *testing.T) {
	g := setup(t, 1000)
	g.db.Close()
	for _, body := range []string{g.as("", "GET", "/notices", "", 500), g.as("ali@x.test", "GET", "/me", "", 500)} {
		if strings.TrimSpace(body) != `{"error":"internal error"}` {
			t.Fatal(body)
		}
	}
}
