package dto

import "time"

type StatsResponse struct {
	EventsEnqueued  int64     `json:"events_enqueued"`
	EventsProcessed int64     `json:"events_processed"`
	EventsFailed    int64     `json:"events_failed"`
	QueueFullErrors int64     `json:"queue_full_errors"`
	UptimeSeconds   float64   `json:"uptime_seconds"`
	CollectedAt     time.Time `json:"collected_at"`
}
