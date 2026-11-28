CREATE TABLE wiki_users (
    username text PRIMARY KEY CHECK (btrim(username) <> ''),
    role text NOT NULL CHECK (role IN ('editor', 'moderator')),
    password_salt bytea NOT NULL CHECK (octet_length(password_salt) = 16),
    password_hash bytea NOT NULL CHECK (octet_length(password_hash) = 32)
);

CREATE TABLE wiki_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    username text NOT NULL REFERENCES wiki_users (username) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE INDEX wiki_sessions_expiry_idx ON wiki_sessions (expires_at);
