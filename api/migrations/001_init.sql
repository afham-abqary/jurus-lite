CREATE TABLE IF NOT EXISTS patients (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email      TEXT NOT NULL UNIQUE,
  full_name  TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS staff (
  email TEXT PRIMARY KEY CHECK (email = lower(email)),
  role  TEXT NOT NULL CHECK (role IN ('doctor', 'admin'))
);

CREATE TABLE IF NOT EXISTS appointments (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email        TEXT NOT NULL,
  clinic       TEXT NOT NULL,
  scheduled_at TIMESTAMPTZ NOT NULL,
  status       TEXT NOT NULL DEFAULT 'booked' CHECK (status IN ('booked', 'cancelled')),
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS appointments_email ON appointments (email, scheduled_at);

CREATE TABLE IF NOT EXISTS assistance_requests (
  id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  email       TEXT NOT NULL,
  category    TEXT NOT NULL,
  details     TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
  resolved_by TEXT,
  resolved_at TIMESTAMPTZ,
  created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS assistance_email ON assistance_requests (email, created_at);

CREATE TABLE IF NOT EXISTS notices (
  id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  title        TEXT NOT NULL UNIQUE,
  body         TEXT NOT NULL,
  published_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO notices (title, body) VALUES
  ('Flu vaccination', 'Synthetic notice: walk-in flu vaccination every weekday morning.'),
  ('Holiday hours', 'Synthetic notice: the clinic closes at 1 pm on public holidays.')
ON CONFLICT (title) DO NOTHING;