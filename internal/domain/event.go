package domain

import "time"

type EventStatus string

const (
	StatusNew        EventStatus = "new"
	StatusProcessing EventStatus = "processing"
	StatusDone       EventStatus = "done"
)

type Event struct {
	ID          string
	UserID      string
	Type        string
	Payload     []byte
	Status      EventStatus
	CreatedAt   time.Time
	ProcessedAt *time.Time
}
