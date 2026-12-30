package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	KindStreakMilestone = "streak_milestone"
	listLimit           = 100
)

var ErrNotFound = errors.New("notifications: not found")

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Notification struct {
	ID         string
	HabitID    string
	Kind       string
	StreakDays int
	HabitName  string
	AchievedOn time.Time
	CreatedAt  time.Time
	ReadAt     *time.Time
}

func (n Notification) Message() string {
	return fmt.Sprintf("%d-day streak on %s", n.StreakDays, n.HabitName)
}

type Service struct {
	store *store
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{store: &store{pool: pool}}
}

func (s *Service) List(ctx context.Context, userID, unread string) ([]Notification, error) {
	var unreadOnly bool
	switch unread {
	case "", "false":
	case "true":
		unreadOnly = true
	default:
		return nil, &ValidationError{Message: "unread must be true or false"}
	}

	return s.store.list(ctx, userID, unreadOnly, listLimit)
}

func (s *Service) UnreadCount(ctx context.Context, userID string) (int, error) {
	return s.store.countUnread(ctx, userID)
}

func (s *Service) MarkRead(ctx context.Context, userID, id string) error {
	if !isUUID(id) {
		return ErrNotFound
	}

	return s.store.markRead(ctx, userID, id)
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9') && !('a' <= c && c <= 'f') && !('A' <= c && c <= 'F') {
				return false
			}
		}
	}

	return true
}
