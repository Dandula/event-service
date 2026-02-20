package postgres

import (
	"context"
	"event-service/internal/db"
	"event-service/internal/domain"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EventRepository struct {
	pool *pgxpool.Pool
}

func NewEventRepository(pool *pgxpool.Pool) *EventRepository {
	return &EventRepository{pool: pool}
}

// querier returns the active pgx.Tx from ctx if one was injected by TxManager,
// otherwise falls back to the connection pool.
func (r *EventRepository) querier(ctx context.Context) db.Querier {
	if tx, ok := db.TxFromContext(ctx); ok {
		return tx
	}
	return r.pool
}

func (r *EventRepository) Create(ctx context.Context, event *domain.Event) error {
	query := `INSERT INTO events (id, user_id, type, payload, status, created_at, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err := r.querier(ctx).Exec(ctx, query,
		event.ID,
		event.UserID,
		event.Type,
		event.Payload,
		event.Status,
		event.CreatedAt,
		event.ProcessedAt,
	)
	return err
}

func (r *EventRepository) CreateBatch(ctx context.Context, events []*domain.Event) error {
	batch := &pgx.Batch{}
	query := `INSERT INTO events (id, user_id, type, payload, status, created_at, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	for _, event := range events {
		batch.Queue(query,
			event.ID,
			event.UserID,
			event.Type,
			event.Payload,
			event.Status,
			event.CreatedAt,
			event.ProcessedAt,
		)
	}

	br := r.querier(ctx).SendBatch(ctx, batch)
	defer br.Close()

	for range events {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func (r *EventRepository) GetByID(ctx context.Context, id string) (*domain.Event, error) {
	query := `SELECT id, user_id, type, payload, status, created_at, processed_at
		FROM events WHERE id = $1`

	var e domain.Event
	err := r.querier(ctx).QueryRow(ctx, query, id).Scan(
		&e.ID, &e.UserID, &e.Type, &e.Payload, &e.Status, &e.CreatedAt, &e.ProcessedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (r *EventRepository) GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error) {
	query := `SELECT id, user_id, type, payload, status, created_at, processed_at
		FROM events WHERE user_id = $1 ORDER BY created_at DESC`

	rows, err := r.querier(ctx).Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []*domain.Event
	for rows.Next() {
		var e domain.Event
		if err := rows.Scan(
			&e.ID, &e.UserID, &e.Type, &e.Payload, &e.Status, &e.CreatedAt, &e.ProcessedAt,
		); err != nil {
			return nil, err
		}
		events = append(events, &e)
	}
	return events, rows.Err()
}

// ClaimForProcessing atomically transitions an event from new → processing.
// Returns nil, nil if the event does not exist or is already in a non-new status.
func (r *EventRepository) ClaimForProcessing(ctx context.Context, id string) (*domain.Event, error) {
	query := `UPDATE events SET status = 'processing'
		WHERE id = $1 AND status = 'new'
		RETURNING id, user_id, type, payload, status, created_at, processed_at`

	var e domain.Event
	err := r.querier(ctx).QueryRow(ctx, query, id).Scan(
		&e.ID, &e.UserID, &e.Type, &e.Payload, &e.Status, &e.CreatedAt, &e.ProcessedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &e, nil
}

func (r *EventRepository) UpdateStatus(ctx context.Context, id string, status domain.EventStatus) error {
	query := `UPDATE events SET status = $1, processed_at = $2 WHERE id = $3`

	var processedAt *time.Time
	if status == domain.StatusDone {
		now := time.Now()
		processedAt = &now
	}

	_, err := r.querier(ctx).Exec(ctx, query, status, processedAt, id)
	return err
}

func (r *EventRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM events WHERE id = $1`
	_, err := r.querier(ctx).Exec(ctx, query, id)
	return err
}
