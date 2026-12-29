package failure

import (
	"errors"
	"fmt"
	"testing"
)

func TestPermanentIsRecognizedThroughWrapping(t *testing.T) {
	cause := errors.New("date is not YYYY-MM-DD")
	err := fmt.Errorf("analytics: %w", Permanent(cause))

	if !IsPermanent(err) {
		t.Fatal("IsPermanent = false; want true for a wrapped permanent error")
	}
	if !errors.Is(err, cause) {
		t.Fatal("errors.Is lost the cause; want Permanent to unwrap to it")
	}
	if err.Error() != "analytics: date is not YYYY-MM-DD" {
		t.Fatalf("message = %q; want the cause's message unchanged", err.Error())
	}
}

func TestOrdinaryErrorsAreNotPermanent(t *testing.T) {
	if IsPermanent(errors.New("connection refused")) || IsPermanent(nil) {
		t.Fatal("IsPermanent = true; want false for ordinary errors and nil")
	}
	if Permanent(nil) != nil {
		t.Fatal("Permanent(nil) != nil; want nil so success stays success")
	}
}
