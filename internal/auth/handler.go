package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"dailysync/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type userResponse struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type loginResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with email and password")
		return
	}

	u, err := h.svc.Register(r.Context(), req.Email, req.Password)

	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		httpjson.Error(w, http.StatusBadRequest, verr.Message)
	case errors.Is(err, ErrEmailTaken):
		httpjson.Error(w, http.StatusConflict, "email is already registered")
	case err != nil:
		internalError(w, r, err)
	default:
		httpjson.Write(w, http.StatusCreated, toUserResponse(u))
	}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with email and password")
		return
	}

	token, expiresAt, err := h.svc.Login(r.Context(), req.Email, req.Password)
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		httpjson.Error(w, http.StatusUnauthorized, "invalid email or password")
	case err != nil:
		internalError(w, r, err)
	default:
		httpjson.Write(w, http.StatusOK, loginResponse{Token: token, ExpiresAt: expiresAt})
	}
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	sess, ok := SessionFromContext(r.Context())
	if !ok {
		unauthorized(w)
		return
	}

	if err := h.svc.Logout(r.Context(), sess); err != nil {
		internalError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := UserIDFromContext(r.Context())
	if !ok {
		unauthorized(w)
		return
	}

	u, err := h.svc.CurrentUser(r.Context(), userID)
	switch {
	case errors.Is(err, ErrNotFound):
		unauthorized(w)
	case err != nil:
		internalError(w, r, err)
	default:
		httpjson.Write(w, http.StatusOK, toUserResponse(u))
	}
}

func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r)
		if !ok {
			unauthorized(w)
			return
		}

		sess, err := h.svc.Authenticate(r.Context(), token)
		if errors.Is(err, ErrUnauthenticated) {
			unauthorized(w)
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(withSession(r.Context(), sess)))
	})
}

func bearerToken(r *http.Request) (string, bool) {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	token = strings.TrimSpace(token)

	return token, token != ""
}

func toUserResponse(u User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt.UTC()}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	httpjson.Error(w, http.StatusUnauthorized, "authentication required")
}

func internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	httpjson.Error(w, http.StatusInternalServerError, "internal server error")
}
