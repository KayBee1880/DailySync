package lifestyle

import (
	"encoding/json"
	"net/http"
	"time"

	"dailysync/internal/platform/httpjson"
)

type putEntryRequest struct {
	Value json.Number `json:"value"`
	Note  *string     `json:"note"`
}

type entryResponse struct {
	ID        string      `json:"id"`
	HabitID   string      `json:"habit_id"`
	Date      string      `json:"date"`
	Value     json.Number `json:"value"`
	Note      *string     `json:"note"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

type dayEntryResponse struct {
	entryResponse
	HabitName  string  `json:"habit_name"`
	MetricKind string  `json:"metric_kind"`
	Unit       *string `json:"unit"`
}

type entryListResponse struct {
	Entries []entryResponse `json:"entries"`
}

type dayEntryListResponse struct {
	Date    string             `json:"date"`
	Entries []dayEntryResponse `json:"entries"`
}

func toEntryResponse(e Entry) entryResponse {
	return entryResponse{
		ID:        e.ID,
		HabitID:   e.HabitID,
		Date:      e.Date.Format(dateLayout),
		Value:     json.Number(formatValue(e.Value)),
		Note:      e.Note,
		CreatedAt: e.CreatedAt.UTC(),
		UpdatedAt: e.UpdatedAt.UTC(),
	}
}

func (h *Handler) PutEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	var req putEntryRequest
	if err := httpjson.Decode(w, r, &req); err != nil {
		httpjson.Error(w, http.StatusBadRequest, "request body must be a JSON object with a numeric value and optional note")
		return
	}

	entry, inserted, err := h.svc.PutEntry(r.Context(), userID, r.PathValue("id"), r.PathValue("date"), req.Value.String(), req.Note)
	if err != nil {
		writeError(w, r, err)
		return
	}

	status := http.StatusOK
	if inserted {
		status = http.StatusCreated
	}
	httpjson.Write(w, status, toEntryResponse(entry))
}

func (h *Handler) ListHabitEntries(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	entries, err := h.svc.ListHabitEntries(r.Context(), userID, r.PathValue("id"), q.Get("from"), q.Get("to"))
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := entryListResponse{Entries: make([]entryResponse, 0, len(entries))}
	for _, e := range entries {
		resp.Entries = append(resp.Entries, toEntryResponse(e))
	}

	httpjson.Write(w, http.StatusOK, resp)
}

func (h *Handler) ListDayEntries(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	date := r.URL.Query().Get("date")
	entries, err := h.svc.ListDayEntries(r.Context(), userID, date)
	if err != nil {
		writeError(w, r, err)
		return
	}

	resp := dayEntryListResponse{Date: date, Entries: make([]dayEntryResponse, 0, len(entries))}
	for _, e := range entries {
		resp.Entries = append(resp.Entries, dayEntryResponse{
			entryResponse: toEntryResponse(e.Entry),
			HabitName:     e.HabitName,
			MetricKind:    string(e.MetricKind),
			Unit:          e.Unit,
		})
	}

	httpjson.Write(w, http.StatusOK, resp)
}

func (h *Handler) DeleteEntry(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	if err := h.svc.DeleteEntry(r.Context(), userID, r.PathValue("id"), r.PathValue("date")); err != nil {
		writeError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
