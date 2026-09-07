package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	goredis "github.com/redis/go-redis/v9"
)

var ErrAlreadyVoted = errors.New("already voted")

// Lua-скрипт гарантирует атомарность: проверка дедупликации + инкремент счетчика за 1 сетевой round-trip
const voteLuaScript = `
if redis.call("EXISTS", KEYS[1]) == 1 then
    return 0
end
redis.call("SET", KEYS[1], ARGV[1], "EX", 86400)
redis.call("INCR", KEYS[2])
return 1
`

type VoteRepo struct {
	client *goredis.Client
}

func NewVoteRepo(client *goredis.Client) *VoteRepo {
	return &VoteRepo{client: client}
}

func voteKey(pollID, optionID string) string {
	return fmt.Sprintf("votes:%s:%s", pollID, optionID)
}

func voterKey(pollID, voterID string) string {
	return fmt.Sprintf("voted:%s:%s", pollID, voterID)
}

func (r *VoteRepo) Cast(ctx context.Context, pollID, optionID, voterID string) error {
	dedupKey := voterKey(pollID, voterID)
	countKey := voteKey(pollID, optionID)

	res, err := r.client.Eval(ctx, voteLuaScript, []string{dedupKey, countKey}, optionID).Int()
	if err != nil {
		return fmt.Errorf("redis eval vote: %w", err)
	}
	if res == 0 {
		return ErrAlreadyVoted
	}
	return nil
}

func (r *VoteRepo) Counts(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, error) {
	if len(optionIDs) == 0 {
		return map[string]int64{}, nil
	}

	keys := make([]string, len(optionIDs))
	for i, id := range optionIDs {
		keys[i] = voteKey(pollID, id)
	}

	vals, err := r.client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("mget votes: %w", err)
	}

	out := make(map[string]int64, len(optionIDs))
	for i, optionID := range optionIDs {
		out[optionID] = parseCount(vals[i])
	}
	return out, nil
}

func (r *VoteRepo) HasVoted(ctx context.Context, pollID, voterID string) (bool, error) {
	n, err := r.client.Exists(ctx, voterKey(pollID, voterID)).Result()
	if err != nil {
		return false, fmt.Errorf("exists voter: %w", err)
	}
	return n > 0, nil
}

func parseCount(v any) int64 {
	switch n := v.(type) {
	case nil:
		return 0
	case string:
		c, _ := strconv.ParseInt(n, 10, 64)
		return c
	case int64:
		return n
	default:
		return 0
	}
}