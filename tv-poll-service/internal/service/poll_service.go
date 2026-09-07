package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tv-poll-service/internal/domain"
	redisrepo "tv-poll-service/internal/repository/redis"
)

type PollStore interface {
	Create(ctx context.Context, poll domain.Poll) error
	Get(ctx context.Context, idOrCode string) (domain.Poll, error)
	List(ctx context.Context) ([]domain.Poll, error)
	ListActive(ctx context.Context) ([]domain.Poll, error)
	UpdateStatus(ctx context.Context, idOrCode string, status domain.Status) (domain.Poll, error)
	SaveSnapshots(ctx context.Context, pollID string, results []domain.OptionResult) error
	Snapshots(ctx context.Context, pollID string) (map[string]int64, error)
}

type VoteStore interface {
	Cast(ctx context.Context, pollID, optionID, voterID string) error
	Counts(ctx context.Context, pollID string, optionIDs []string) (map[string]int64, error)
	HasVoted(ctx context.Context, pollID, voterID string) (bool, error)
}

type PollService struct {
	polls PollStore
	votes VoteStore
	cache *pollCache
}

func NewPollService(polls PollStore, votes VoteStore) *PollService {
	return &PollService{polls: polls, votes: votes, cache: newPollCache()}
}

func (s *PollService) Create(ctx context.Context, in domain.CreatePollInput) (domain.Poll, error) {
	title := strings.TrimSpace(in.Title)
	question := strings.TrimSpace(in.Question)
	kind := in.Kind
	if kind == "" {
		kind = domain.KindChoice
	}
	if kind != domain.KindChoice && kind != domain.KindAB {
		return domain.Poll{}, domain.ErrInvalidInput
	}
	if title == "" || question == "" {
		return domain.Poll{}, domain.ErrInvalidInput
	}

	var options []domain.Option
	for _, raw := range in.Options {
		text := strings.TrimSpace(raw)
		if text == "" {
			continue
		}
		if utf8.RuneCountInString(text) > 120 {
			return domain.Poll{}, domain.ErrInvalidInput
		}
		options = append(options, domain.Option{
			ID:   uuid.NewString(),
			Text: text,
		})
	}
	if kind == domain.KindAB && len(options) != 2 {
		return domain.Poll{}, domain.ErrInvalidInput
	}
	if kind == domain.KindChoice && (len(options) < 2 || len(options) > 8) {
		return domain.Poll{}, domain.ErrInvalidInput
	}

	now := time.Now().UTC()
	poll := domain.Poll{
		ID:        uuid.NewString(),
		Kind:      kind,
		Title:     title,
		Question:  question,
		Options:   options,
		Status:    domain.StatusDraft,
		CreatedAt: now,
		UpdatedAt: now,
	}

	for attempt := 0; attempt < 8; attempt++ {
		code, err := domain.NewPollCode()
		if err != nil {
			return domain.Poll{}, err
		}
		poll.Code = code
		err = s.polls.Create(ctx, poll)
		if err == nil {
			s.cache.put(poll)
			return poll, nil
		}
		if errors.Is(err, domain.ErrCodeConflict) {
			continue
		}
		return domain.Poll{}, err
	}
	return domain.Poll{}, domain.ErrCodeConflict
}

func (s *PollService) Get(ctx context.Context, idOrCode string) (domain.Poll, error) {
	if poll, ok := s.cache.get(idOrCode); ok {
		return poll, nil
	}
	poll, err := s.polls.Get(ctx, idOrCode)
	if err != nil {
		return domain.Poll{}, err
	}
	s.cache.put(poll)
	return poll, nil
}

func (s *PollService) List(ctx context.Context) ([]domain.Poll, error) {
	return s.polls.List(ctx)
}

func (s *PollService) SetStatus(ctx context.Context, idOrCode string, status domain.Status) (domain.Poll, error) {
	switch status {
	case domain.StatusDraft, domain.StatusActive, domain.StatusClosed:
	default:
		return domain.Poll{}, domain.ErrInvalidInput
	}
	poll, err := s.polls.UpdateStatus(ctx, idOrCode, status)
	if err != nil {
		return domain.Poll{}, err
	}
	s.cache.put(poll)

	if status == domain.StatusClosed {
		if res, err := s.Results(ctx, poll); err == nil {
			_ = s.polls.SaveSnapshots(ctx, poll.ID, res.Options)
		}
	}

	return poll, nil
}

func (s *PollService) Vote(ctx context.Context, pollID, optionID, voterID string) (domain.Results, error) {
	if voterID == "" {
		return domain.Results{}, domain.ErrInvalidInput
	}

	poll, err := s.Get(ctx, pollID)
	if err != nil {
		return domain.Results{}, err
	}
	if poll.Status != domain.StatusActive {
		return domain.Results{}, domain.ErrPollNotActive
	}
	if !poll.HasOption(optionID) {
		return domain.Results{}, domain.ErrUnknownOption
	}

	if err := s.votes.Cast(ctx, poll.ID, optionID, voterID); err != nil {
		if errors.Is(err, redisrepo.ErrAlreadyVoted) {
			return domain.Results{}, domain.ErrAlreadyVoted
		}
		return domain.Results{}, err
	}
	return s.Results(ctx, poll)
}

func (s *PollService) ResultsByID(ctx context.Context, pollID string) (domain.Results, error) {
	poll, err := s.Get(ctx, pollID)
	if err != nil {
		return domain.Results{}, err
	}
	return s.Results(ctx, poll)
}

func (s *PollService) Results(ctx context.Context, poll domain.Poll) (domain.Results, error) {
	ids := make([]string, len(poll.Options))
	for i, opt := range poll.Options {
		ids[i] = opt.ID
	}

	counts, err := s.votes.Counts(ctx, poll.ID, ids)
	if err != nil {
		return domain.Results{}, err
	}

	if allZero(counts) {
		if snap, snapErr := s.polls.Snapshots(ctx, poll.ID); snapErr == nil && len(snap) > 0 {
			counts = snap
		}
	}

	results := domain.Results{
		PollID:  poll.ID,
		Code:    poll.Code,
		Options: make([]domain.OptionResult, 0, len(poll.Options)),
	}
	for _, opt := range poll.Options {
		count := counts[opt.ID]
		results.Total += count
		results.Options = append(results.Options, domain.OptionResult{
			OptionID: opt.ID,
			Text:     opt.Text,
			Count:    count,
		})
	}
	return results, nil
}

func (s *PollService) HasVoted(ctx context.Context, pollID, voterID string) (bool, error) {
	if voterID == "" {
		return false, nil
	}
	poll, err := s.Get(ctx, pollID)
	if err != nil {
		return false, err
	}
	return s.votes.HasVoted(ctx, poll.ID, voterID)
}

func (s *PollService) PersistSnapshots(ctx context.Context) error {
	polls, err := s.polls.ListActive(ctx)
	if err != nil {
		return err
	}
	for _, poll := range polls {
		results, err := s.Results(ctx, poll)
		if err != nil {
			return err
		}
		if err := s.polls.SaveSnapshots(ctx, poll.ID, results.Options); err != nil {
			return err
		}
	}
	return nil
}

func allZero(counts map[string]int64) bool {
	for _, n := range counts {
		if n > 0 {
			return false
		}
	}
	return true
}

type pollCache struct {
	mu    sync.RWMutex
	items map[string]domain.Poll
}

func newPollCache() *pollCache {
	return &pollCache{items: map[string]domain.Poll{}}
}

func (c *pollCache) get(idOrCode string) (domain.Poll, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if p, ok := c.items[idOrCode]; ok {
		return p, true
	}
	p, ok := c.items[domain.NormalizeCode(idOrCode)]
	return p, ok
}

func (c *pollCache) put(p domain.Poll) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items[p.ID] = p
	if p.Code != "" {
		c.items[domain.NormalizeCode(p.Code)] = p
	}
}