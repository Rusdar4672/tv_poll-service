package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tv-poll-service/internal/domain"
)

type PollRepo struct {
	pool *pgxpool.Pool
}

func NewPollRepo(pool *pgxpool.Pool) *PollRepo {
	return &PollRepo{pool: pool}
}

func (r *PollRepo) Create(ctx context.Context, poll domain.Poll) error {
	options, err := json.Marshal(poll.Options)
	if err != nil {
		return fmt.Errorf("marshal options: %w", err)
	}

	_, err = r.pool.Exec(ctx, `
		INSERT INTO polls (id, code, kind, title, question, options, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, poll.ID, poll.Code, poll.Kind, poll.Title, poll.Question, options, poll.Status, poll.CreatedAt, poll.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrCodeConflict
		}
		return fmt.Errorf("insert poll: %w", err)
	}
	return nil
}

func (r *PollRepo) Get(ctx context.Context, idOrCode string) (domain.Poll, error) {
	key := domain.NormalizeCode(idOrCode)
	return scanPoll(r.pool.QueryRow(ctx, `
		SELECT id, code, kind, title, question, options, status, created_at, updated_at
		FROM polls
		WHERE id::text = $1 OR code = $2
	`, idOrCode, key))
}

func (r *PollRepo) List(ctx context.Context) ([]domain.Poll, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, kind, title, question, options, status, created_at, updated_at
		FROM polls ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list polls: %w", err)
	}
	defer rows.Close()

	var polls []domain.Poll
	for rows.Next() {
		poll, err := scanPoll(rows)
		if err != nil {
			return nil, err
		}
		polls = append(polls, poll)
	}
	return polls, rows.Err()
}

func (r *PollRepo) ListActive(ctx context.Context) ([]domain.Poll, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, kind, title, question, options, status, created_at, updated_at
		FROM polls WHERE status = 'active'
	`)
	if err != nil {
		return nil, fmt.Errorf("list active polls: %w", err)
	}
	defer rows.Close()

	var polls []domain.Poll
	for rows.Next() {
		poll, err := scanPoll(rows)
		if err != nil {
			return nil, err
		}
		polls = append(polls, poll)
	}
	return polls, rows.Err()
}

func (r *PollRepo) UpdateStatus(ctx context.Context, idOrCode string, status domain.Status) (domain.Poll, error) {
	key := domain.NormalizeCode(idOrCode)
	return scanPoll(r.pool.QueryRow(ctx, `
		UPDATE polls
		SET status = $3, updated_at = $4
		WHERE id::text = $1 OR code = $2
		RETURNING id, code, kind, title, question, options, status, created_at, updated_at
	`, idOrCode, key, status, time.Now().UTC()))
}

func (r *PollRepo) SaveSnapshots(ctx context.Context, pollID string, results []domain.OptionResult) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin snapshot tx: %w", err)
	}
	defer tx.Rollback(ctx)

	now := time.Now().UTC()
	for _, opt := range results {
		_, err = tx.Exec(ctx, `
			INSERT INTO vote_snapshots (poll_id, option_id, count, synced_at)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (poll_id, option_id)
			DO UPDATE SET count = EXCLUDED.count, synced_at = EXCLUDED.synced_at
		`, pollID, opt.OptionID, opt.Count, now)
		if err != nil {
			return fmt.Errorf("upsert snapshot: %w", err)
		}
	}
	return tx.Commit(ctx)
}

func (r *PollRepo) Snapshots(ctx context.Context, pollID string) (map[string]int64, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT option_id, count FROM vote_snapshots WHERE poll_id = $1
	`, pollID)
	if err != nil {
		return nil, fmt.Errorf("load snapshots: %w", err)
	}
	defer rows.Close()

	out := make(map[string]int64)
	for rows.Next() {
		var optionID string
		var count int64
		if err := rows.Scan(&optionID, &count); err != nil {
			return nil, err
		}
		out[optionID] = count
	}
	return out, rows.Err()
}

func scanPoll(row pgx.Row) (domain.Poll, error) {
	var (
		poll    domain.Poll
		options []byte
	)
	err := row.Scan(
		&poll.ID, &poll.Code, &poll.Kind, &poll.Title, &poll.Question,
		&options, &poll.Status, &poll.CreatedAt, &poll.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Poll{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Poll{}, fmt.Errorf("scan poll: %w", err)
	}
	if err := json.Unmarshal(options, &poll.Options); err != nil {
		return domain.Poll{}, fmt.Errorf("unmarshal options: %w", err)
	}
	return poll, nil
}