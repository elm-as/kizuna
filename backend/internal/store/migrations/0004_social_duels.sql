CREATE TABLE friendships (
    user_low     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    user_high    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    requested_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status       text NOT NULL CHECK (status IN ('pending','accepted')),
    created_at   timestamptz NOT NULL,
    responded_at timestamptz,
    PRIMARY KEY (user_low, user_high),
    CHECK (user_low < user_high)
);
CREATE INDEX friendships_high_idx ON friendships (user_high);
CREATE TABLE blocks (
    blocker_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    blocked_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (blocker_id, blocked_id),
    CHECK (blocker_id <> blocked_id)
);
CREATE INDEX blocks_blocked_idx ON blocks (blocked_id);
CREATE TABLE reports (
    id          uuid PRIMARY KEY,
    reporter_id uuid REFERENCES users(id) ON DELETE SET NULL,
    target_type text NOT NULL CHECK (target_type IN ('user','question')),
    target_id   text NOT NULL,
    reason      text NOT NULL,
    note        text NOT NULL DEFAULT '',
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','resolved','dismissed')),
    handled_by  uuid REFERENCES users(id),
    handled_at  timestamptz,
    resolution  text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL
);
CREATE UNIQUE INDEX reports_open_once ON reports (reporter_id, target_type, target_id) WHERE status = 'open';
CREATE INDEX reports_queue_idx ON reports (status, created_at);

CREATE TABLE player_ratings (
    user_id         uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    rating          int NOT NULL DEFAULT 1200,
    peak            int NOT NULL DEFAULT 1200,
    games           int NOT NULL DEFAULT 0,
    wins            int NOT NULL DEFAULT 0,
    losses          int NOT NULL DEFAULT 0,
    draws           int NOT NULL DEFAULT 0,
    win_streak      int NOT NULL DEFAULT 0,
    best_win_streak int NOT NULL DEFAULT 0
);
CREATE INDEX player_ratings_rank_idx ON player_ratings (rating DESC, user_id) WHERE games > 0;
CREATE TABLE divisions (
    code       text PRIMARY KEY,
    name       jsonb NOT NULL,
    min_rating int NOT NULL UNIQUE
);

CREATE TABLE duels (
    id            uuid PRIMARY KEY,
    kind          text NOT NULL CHECK (kind IN ('ranked','casual','friend')),
    category_id   text REFERENCES categories(id),
    state         text NOT NULL CHECK (state IN ('WAITING','READY','IN_PROGRESS','ROUND_COMPLETED','FINISHED','CANCELLED','EXPIRED','ABANDONED','DISPUTED')),
    round         int NOT NULL DEFAULT 0,
    total_rounds  int NOT NULL,
    round_ms      int NOT NULL,
    seq           bigint NOT NULL DEFAULT 1,
    -- Prochaine échéance : n'importe quelle instance peut reprendre un duel dont l'heure est passée.
    next_at       timestamptz,
    invite_code   text UNIQUE,
    invited_id    uuid REFERENCES users(id),
    created_by    uuid REFERENCES users(id),
    rematch_of    uuid UNIQUE REFERENCES duels(id),
    winner_id     uuid REFERENCES users(id),
    end_reason    text,
    created_at    timestamptz NOT NULL,
    started_at    timestamptz,
    finished_at   timestamptz
);
CREATE INDEX duels_due_idx ON duels (next_at) WHERE next_at IS NOT NULL;
CREATE TABLE duel_participants (
    duel_id       uuid NOT NULL REFERENCES duels(id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users(id),
    slot          smallint NOT NULL CHECK (slot IN (1,2)),
    language      text NOT NULL,
    score         int NOT NULL DEFAULT 0,
    correct       int NOT NULL DEFAULT 0,
    total_ms      int NOT NULL DEFAULT 0,
    missed_in_row int NOT NULL DEFAULT 0,
    rating_before int,
    rating_delta  int,
    xp            int NOT NULL DEFAULT 0,
    PRIMARY KEY (duel_id, user_id),
    UNIQUE (duel_id, slot)
);
CREATE INDEX duel_participants_user_idx ON duel_participants (user_id, duel_id);
CREATE TABLE duel_rounds (
    duel_id      uuid NOT NULL REFERENCES duels(id) ON DELETE CASCADE,
    idx          int NOT NULL,
    question_id  uuid NOT NULL REFERENCES questions(id),
    presentation jsonb NOT NULL,
    opened_at    timestamptz,
    closes_at    timestamptz,
    PRIMARY KEY (duel_id, idx)
);
CREATE TABLE duel_answers (
    duel_id     uuid NOT NULL,
    idx         int NOT NULL,
    user_id     uuid NOT NULL REFERENCES users(id),
    choice      text NOT NULL,
    correct     boolean NOT NULL,
    points      int NOT NULL,
    elapsed_ms  int NOT NULL,
    received_at timestamptz NOT NULL,
    PRIMARY KEY (duel_id, idx, user_id),
    FOREIGN KEY (duel_id, idx) REFERENCES duel_rounds(duel_id, idx) ON DELETE CASCADE
);
CREATE TABLE matchmaking_tickets (
    user_id     uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('ranked','casual')),
    category_id text REFERENCES categories(id),
    language    text NOT NULL,
    rating      int NOT NULL,
    enqueued_at timestamptz NOT NULL,
    expires_at  timestamptz NOT NULL
);
CREATE INDEX matchmaking_queue_idx ON matchmaking_tickets (kind, rating);

-- Signaux faibles : consultés par un humain, jamais de sanction automatique.
CREATE TABLE security_signals (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       text NOT NULL,
    data       jsonb NOT NULL DEFAULT '{}',
    created_at timestamptz NOT NULL
);
CREATE INDEX security_signals_user_idx ON security_signals (user_id, id DESC);
