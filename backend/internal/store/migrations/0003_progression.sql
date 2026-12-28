CREATE TABLE player_progress (
    user_id         uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    xp              bigint NOT NULL DEFAULT 0,
    level           int NOT NULL DEFAULT 1,
    streak_current  int NOT NULL DEFAULT 0,
    streak_longest  int NOT NULL DEFAULT 0,
    streak_last_day date
);
-- Journal append-only : la contrainte unique rend chaque gain idempotent.
CREATE TABLE xp_events (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    source     text NOT NULL,
    source_id  text NOT NULL,
    amount     int NOT NULL CHECK (amount >= 0),
    created_at timestamptz NOT NULL,
    UNIQUE (user_id, source, source_id)
);
CREATE INDEX xp_events_user_day_idx ON xp_events (user_id, created_at);
CREATE TABLE user_counters (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    metric  text NOT NULL,
    value   bigint NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, metric)
);
CREATE TABLE achievements (
    code        text PRIMARY KEY,
    name        jsonb NOT NULL,
    description jsonb NOT NULL,
    metric      text NOT NULL,
    threshold   bigint NOT NULL,
    xp_reward   int NOT NULL DEFAULT 0,
    rarity      text NOT NULL DEFAULT 'common' CHECK (rarity IN ('common','rare','epic','legendary')),
    icon        text NOT NULL DEFAULT 'star',
    position    int NOT NULL DEFAULT 0,
    active      boolean NOT NULL DEFAULT true
);
CREATE INDEX achievements_metric_idx ON achievements (metric, threshold) WHERE active;
CREATE TABLE user_achievements (
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code        text NOT NULL REFERENCES achievements(code),
    unlocked_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, code)
);
-- Agrégat de lecture, écrit dans la même transaction que le gain qui l'alimente.
CREATE TABLE leaderboard_entries (
    board      text NOT NULL,   -- xp, quiz, category:<id>
    period     text NOT NULL,   -- all, 2026-W53, 2026-12
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    score      bigint NOT NULL,
    updated_at timestamptz NOT NULL,
    PRIMARY KEY (board, period, user_id)
);
CREATE INDEX leaderboard_rank_idx ON leaderboard_entries (board, period, score DESC, updated_at, user_id);

CREATE TABLE notifications (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type       text NOT NULL,
    data       jsonb NOT NULL DEFAULT '{}',
    dedupe_key text NOT NULL,
    created_at timestamptz NOT NULL,
    read_at    timestamptz,
    UNIQUE (user_id, dedupe_key)
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);
