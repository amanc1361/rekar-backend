CREATE TABLE platform_support_sessions (
 id uuid PRIMARY KEY, admin_id uuid NOT NULL, user_id uuid NOT NULL,
 reason text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 expires_at timestamptz NOT NULL, ended_at timestamptz
);
CREATE INDEX ON platform_support_sessions(admin_id, created_at DESC);
CREATE TABLE platform_support_requests (
 id bigserial PRIMARY KEY, session_id uuid NOT NULL REFERENCES platform_support_sessions(id),
 method text NOT NULL, path text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
