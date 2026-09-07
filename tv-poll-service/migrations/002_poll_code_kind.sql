ALTER TABLE polls ADD COLUMN IF NOT EXISTS code TEXT;
ALTER TABLE polls ADD COLUMN IF NOT EXISTS kind TEXT;

UPDATE polls
SET kind = 'choice'
WHERE kind IS NULL OR kind = '';

UPDATE polls
SET code = upper(substr(replace(id::text, '-', ''), 1, 6))
WHERE code IS NULL OR code = '';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'polls_kind_check'
    ) THEN
        ALTER TABLE polls ADD CONSTRAINT polls_kind_check CHECK (kind IN ('choice', 'ab'));
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS polls_code_uidx ON polls (code);
