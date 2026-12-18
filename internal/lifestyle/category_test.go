package lifestyle

import (
	"context"
	"errors"
	"testing"
)

const someUserID = "73b4cc63-f1d8-4f28-9be8-17b55a00eb97"

func TestCreateCategoryRejectsInvalidNameBeforeStore(t *testing.T) {
	svc := &Service{}

	_, err := svc.CreateCategory(context.Background(), someUserID, "   ")

	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v; want *ValidationError", err)
	}
}

func TestRenameCategoryMalformedIDIsNotFound(t *testing.T) {
	svc := &Service{}

	_, err := svc.RenameCategory(context.Background(), someUserID, "not-a-uuid", "Fitness")

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v; want ErrNotFound", err)
	}
}

func TestDeleteCategoryMalformedIDIsNotFound(t *testing.T) {
	svc := &Service{}

	err := svc.DeleteCategory(context.Background(), someUserID, "1 OR 1=1")

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v; want ErrNotFound", err)
	}
}
