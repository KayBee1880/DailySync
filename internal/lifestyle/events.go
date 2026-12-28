package lifestyle

import (
	"encoding/json"

	"dailysync/internal/platform/outbox"
)

const (
	EntriesTopic     = "dailysync.entries"
	EventEntryLogged = "EntryLogged"
)

type EntryLogged struct {
	UserID     string      `json:"user_id"`
	HabitID    string      `json:"habit_id"`
	EntryID    string      `json:"entry_id"`
	MetricKind MetricKind  `json:"metric_kind"`
	Date       string      `json:"date"`
	Value      json.Number `json:"value"`
	Created    bool        `json:"created"`
}

func entryLoggedMessage(userID string, kind MetricKind, e Entry, created bool) outbox.Message {
	return outbox.Message{
		Topic:     EntriesTopic,
		Key:       userID,
		EventType: EventEntryLogged,
		Data: EntryLogged{
			UserID:     userID,
			HabitID:    e.HabitID,
			EntryID:    e.ID,
			MetricKind: kind,
			Date:       e.Date.Format(dateLayout),
			Value:      json.Number(FormatValue(e.Value)),
			Created:    created,
		},
	}
}
