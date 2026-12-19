package lifestyle

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound         = errors.New("lifestyle: not found")
	ErrDuplicateName    = errors.New("lifestyle: name already in use")
	ErrCategoryInUse    = errors.New("lifestyle: category still has habits")
	ErrCategoryNotFound = errors.New("lifestyle: category does not exist for this user")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Service struct {
	store *store
	now   func() time.Time
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{store: &store{pool: pool}, now: time.Now}
}
