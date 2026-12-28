CREATE TABLE users (
    id                uuid PRIMARY KEY,
    email             text NOT NULL,
    password_hash     text NOT NULL,
    status            text NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended','deleted')),
    suspended_until   timestamptz,
    suspended_reason  text,
    email_verified_at timestamptz,
    created_at        timestamptz NOT NULL,
    deleted_at        timestamptz
);
CREATE UNIQUE INDEX users_email_key ON users (lower(email)) WHERE status <> 'deleted';

CREATE TABLE profiles (
    user_id             uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    username            text NOT NULL,
    -- Forme repliée (casse, séparateurs, chiffres ressemblants) : sert contre l'usurpation d'identité.
    username_canonical  text NOT NULL UNIQUE,
    bio                 text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 280),
    avatar_key          text NOT NULL DEFAULT 'ronin',
    country             char(2),
    language            text NOT NULL DEFAULT 'fr' CHECK (language IN ('fr','en')),
    timezone            text NOT NULL DEFAULT 'UTC',
    timezone_changed_at timestamptz,
    visibility          text NOT NULL DEFAULT 'public' CHECK (visibility IN ('public','friends','private')),
    favorite_genres     text[] NOT NULL DEFAULT '{}',
    created_at          timestamptz NOT NULL
);

CREATE TABLE sessions (
    id            uuid PRIMARY KEY,
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_name   text NOT NULL DEFAULT '',
    platform      text NOT NULL DEFAULT 'other',
    created_at    timestamptz NOT NULL,
    last_seen_at  timestamptz NOT NULL,
    revoked_at    timestamptz,
    revoke_reason text
);
CREATE INDEX sessions_user_idx ON sessions (user_id) WHERE revoked_at IS NULL;

-- Jetons opaques : seule leur empreinte SHA-256 est stockée.
CREATE TABLE access_tokens (
    hash       bytea PRIMARY KEY,
    session_id uuid NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);
CREATE INDEX access_tokens_expiry_idx ON access_tokens (expires_at);
CREATE INDEX access_tokens_session_idx ON access_tokens (session_id);
CREATE TABLE refresh_tokens (
    hash       bytea PRIMARY KEY,
    session_id uuid NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX refresh_tokens_session_idx ON refresh_tokens (session_id);

CREATE TABLE email_tokens (
    hash       bytea PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose    text NOT NULL CHECK (purpose IN ('verify_email','reset_password')),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX email_tokens_user_idx ON email_tokens (user_id, purpose);

CREATE TABLE user_roles (
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       text NOT NULL,
    granted_by uuid REFERENCES users(id),
    granted_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, role)
);

CREATE TABLE audit_logs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_id    uuid REFERENCES users(id),
    action      text NOT NULL,
    target_type text NOT NULL,
    target_id   text NOT NULL,
    data        jsonb NOT NULL DEFAULT '{}',
    ip          text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL
);
CREATE INDEX audit_logs_target_idx ON audit_logs (target_type, target_id, id DESC);

-- Réglages modifiables sans nouvelle version mobile (économie, ordre de l'accueil).
CREATE TABLE settings (
    key        text PRIMARY KEY,
    value      jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
