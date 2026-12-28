CREATE TABLE categories (
    id       text PRIMARY KEY,
    name     jsonb NOT NULL,
    icon     text NOT NULL DEFAULT 'book',
    position int NOT NULL DEFAULT 0,
    active   boolean NOT NULL DEFAULT true
);
CREATE TABLE works (
    id          uuid PRIMARY KEY,
    slug        text NOT NULL UNIQUE,
    kind        text NOT NULL CHECK (kind IN ('manga','manhwa','manhua','webtoon','anime')),
    title       text NOT NULL,
    alt_titles  text[] NOT NULL DEFAULT '{}',
    authors     text[] NOT NULL DEFAULT '{}',
    genres      text[] NOT NULL DEFAULT '{}',
    start_year  int,
    -- Origine de la donnée : editorial (équipe), licensed, external, user.
    provenance  text NOT NULL DEFAULT 'editorial' CHECK (provenance IN ('editorial','licensed','external','user')),
    created_at  timestamptz NOT NULL
);
CREATE TABLE questions (
    id            uuid PRIMARY KEY,
    format        text NOT NULL,
    interaction   text NOT NULL,
    difficulty    smallint NOT NULL CHECK (difficulty BETWEEN 1 AND 5),
    category_id   text NOT NULL REFERENCES categories(id),
    work_id       uuid REFERENCES works(id),
    status        text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','review','approved','published','archived')),
    solution      jsonb NOT NULL,
    media         jsonb NOT NULL DEFAULT '[]',
    tags          text[] NOT NULL DEFAULT '{}',
    author_id     uuid REFERENCES users(id),
    fingerprint   text NOT NULL,
    served_count  bigint NOT NULL DEFAULT 0,
    correct_count bigint NOT NULL DEFAULT 0,
    version       int NOT NULL DEFAULT 1,
    created_at    timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL,
    published_at  timestamptz
);
CREATE UNIQUE INDEX questions_fingerprint_key ON questions (fingerprint) WHERE status <> 'archived';
CREATE INDEX questions_pick_idx ON questions (category_id, difficulty) WHERE status = 'published';
CREATE INDEX questions_status_idx ON questions (status, updated_at DESC);

CREATE TABLE question_translations (
    question_id uuid NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    lang        text NOT NULL,
    prompt      text NOT NULL,
    explanation text NOT NULL DEFAULT '',
    labels      jsonb NOT NULL DEFAULT '{}',
    hints       text[] NOT NULL DEFAULT '{}',
    accepted    text[] NOT NULL DEFAULT '{}',
    PRIMARY KEY (question_id, lang)
);
CREATE TABLE question_reviews (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    question_id uuid NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    from_status text NOT NULL,
    to_status   text NOT NULL,
    actor_id    uuid REFERENCES users(id),
    note        text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL
);
CREATE INDEX question_reviews_question_idx ON question_reviews (question_id, id);

CREATE TABLE quiz_modes (
    code        text PRIMARY KEY,
    name        jsonb NOT NULL,
    description jsonb NOT NULL,
    config      jsonb NOT NULL,
    position    int NOT NULL DEFAULT 0,
    active      boolean NOT NULL DEFAULT true
);
CREATE TABLE challenges (
    key          text PRIMARY KEY,          -- daily:2026-12-28, weekly:2026-W53
    question_ids uuid[] NOT NULL,
    created_at   timestamptz NOT NULL
);
CREATE TABLE quiz_sessions (
    id             uuid PRIMARY KEY,
    user_id        uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mode           text NOT NULL REFERENCES quiz_modes(code),
    language       text NOT NULL,
    category_id    text REFERENCES categories(id),
    difficulty     smallint,
    status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active','completed','abandoned','expired')),
    -- Copie figée des règles : modifier un mode n'affecte pas une partie en cours.
    config         jsonb NOT NULL,
    challenge_key  text REFERENCES challenges(key),
    lives_left     int,
    score          int NOT NULL DEFAULT 0,
    correct_count  int NOT NULL DEFAULT 0,
    answered_count int NOT NULL DEFAULT 0,
    combo          int NOT NULL DEFAULT 0,
    best_combo     int NOT NULL DEFAULT 0,
    result         jsonb,
    started_at     timestamptz NOT NULL,
    ends_at        timestamptz,
    last_active_at timestamptz NOT NULL,
    completed_at   timestamptz
);
CREATE UNIQUE INDEX quiz_sessions_challenge_once ON quiz_sessions (user_id, challenge_key) WHERE challenge_key IS NOT NULL;
CREATE INDEX quiz_sessions_user_idx ON quiz_sessions (user_id, started_at DESC);
CREATE INDEX quiz_sessions_stale_idx ON quiz_sessions (last_active_at) WHERE status = 'active';

CREATE TABLE quiz_session_questions (
    session_id   uuid NOT NULL REFERENCES quiz_sessions(id) ON DELETE CASCADE,
    idx          int NOT NULL,
    question_id  uuid NOT NULL REFERENCES questions(id),
    presentation jsonb NOT NULL DEFAULT '{}',
    hints_used   int NOT NULL DEFAULT 0,
    opened_at    timestamptz,
    deadline_at  timestamptz,
    answered_at  timestamptz,
    answer       jsonb,
    correct      boolean,
    points       int NOT NULL DEFAULT 0,
    elapsed_ms   int,
    PRIMARY KEY (session_id, idx),
    UNIQUE (session_id, question_id)
);
CREATE INDEX quiz_session_questions_question_idx ON quiz_session_questions (question_id);
