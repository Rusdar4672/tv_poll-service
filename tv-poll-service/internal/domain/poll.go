package domain

import (
	"errors"
	"time"
)

type Status string

const (
	StatusDraft  Status = "draft"
	StatusActive Status = "active"
	StatusClosed Status = "closed"
)

type Kind string

const (
	KindChoice Kind = "choice"
	KindAB     Kind = "ab"
)

var (
	ErrNotFound      = errors.New("poll not found")
	ErrInvalidInput  = errors.New("invalid input")
	ErrPollNotActive = errors.New("poll is not active")
	ErrAlreadyVoted  = errors.New("already voted")
	ErrUnknownOption = errors.New("unknown option")
	ErrUnauthorized  = errors.New("unauthorized")
	ErrCodeConflict  = errors.New("poll code conflict")
)

type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Poll struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Kind      Kind      `json:"kind"`
	Title     string    `json:"title"`
	Question  string    `json:"question"`
	Options   []Option  `json:"options"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (p Poll) HasOption(optionID string) bool {
	for _, opt := range p.Options {
		if opt.ID == optionID {
			return true
		}
	}
	return false
}

type OptionResult struct {
	OptionID string `json:"option_id"`
	Text     string `json:"text"`
	Count    int64  `json:"count"`
}

type Results struct {
	PollID  string         `json:"poll_id"`
	Code    string         `json:"code"`
	Total   int64          `json:"total"`
	Options []OptionResult `json:"options"`
}

type CreatePollInput struct {
	Title    string   `json:"title"`
	Question string   `json:"question"`
	Kind     Kind     `json:"kind"`
	Options  []string `json:"options"`
}
