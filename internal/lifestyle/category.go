package lifestyle

import (
	"context"
	"time"
)

const maxCategoryNameRunes = 50

type Category struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (s *Service) CreateCategory(ctx context.Context, userID, name string) (Category, error) {
	normalized, err := normalizeName(name, "category name", maxCategoryNameRunes)
	if err != nil {
		return Category{}, err
	}

	return s.store.createCategory(ctx, userID, normalized)
}

func (s *Service) ListCategories(ctx context.Context, userID string) ([]Category, error) {
	return s.store.listCategories(ctx, userID)
}

func (s *Service) RenameCategory(ctx context.Context, userID, categoryID, name string) (Category, error) {
	if !isUUID(categoryID) {
		return Category{}, ErrNotFound
	}

	normalized, err := normalizeName(name, "category name", maxCategoryNameRunes)
	if err != nil {
		return Category{}, err
	}

	return s.store.renameCategory(ctx, userID, categoryID, normalized)
}

func (s *Service) DeleteCategory(ctx context.Context, userID, categoryID string) error {
	if !isUUID(categoryID) {
		return ErrNotFound
	}

	return s.store.deleteCategory(ctx, userID, categoryID)
}
