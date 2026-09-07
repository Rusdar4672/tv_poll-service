CREATE TABLE IF NOT EXISTS polls (
    id          UUID PRIMARY KEY,
    title       TEXT NOT NULL,
    question    TEXT NOT NULL,
    options     JSONB NOT NULL,
    status      TEXT NOT NULL CHECK (status IN ('draft', 'active', 'closed')),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS polls_status_idx ON polls (status);
CREATE INDEX IF NOT EXISTS polls_created_at_idx ON polls (created_at DESC);

CREATE TABLE IF NOT EXISTS vote_snapshots (
    poll_id    UUID NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    option_id  TEXT NOT NULL,
    count      BIGINT NOT NULL DEFAULT 0,
    synced_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (poll_id, option_id)
);
