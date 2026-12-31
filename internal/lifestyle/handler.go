package lifestyle

import (
	"errors"
	"log/slog"
	"net/http"

	"dailysync/internal/auth"
	"dailysync/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func currentUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := auth.UserIDFromContext(r.Context())
	if !ok {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpjson.Error(w, http.StatusUnauthorized, "authentication required")
		return "", false
	}

	return userID, true
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		httpjson.Error(w, http.StatusBadRequest, verr.Message)
	case errors.Is(err, ErrNotFound):
		httpjson.Error(w, http.StatusNotFound, "not found")
	case errors.Is(err, ErrDuplicateName):
		httpjson.Error(w, http.StatusConflict, "name is already in use")
	case errors.Is(err, ErrCategoryInUse):
		httpjson.Error(w, http.StatusConflict, "category still has habits; move or delete them first")
	case errors.Is(err, ErrCategoryNotFound):
		httpjson.Error(w, http.StatusBadRequest, "category_id does not match any of your categories")
	default:
		slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		httpjson.Error(w, http.StatusInternalServerError, "internal server error")
	}
}
