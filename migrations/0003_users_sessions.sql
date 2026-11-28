-- Sign-in. godough's 0002, numbered after the snippets migration here.
-- Only the hash of a session token is stored, so a database read cannot be
-- replayed as a cookie.
CREATE TABLE users (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subject text NOT NULL UNIQUE,
    email   text NOT NULL,
    created timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created    timestamptz NOT NULL DEFAULT now(),
    expires    timestamptz NOT NULL
);

CREATE INDEX idx_sessions_user ON sessions (user_id);
