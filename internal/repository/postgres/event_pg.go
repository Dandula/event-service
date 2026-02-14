package postgres

import (
	"context"
	"event-service/internal/domain"
	"event-service/internal/repository"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type eventRepository struct {
	pool *pgxpool.Pool
}

func NewEventRepository(pool *pgxpool.Pool) repository.EventRepository {
	return &eventRepository{pool: pool}
}

func (r *eventRepository) Create(ctx context.Context, event *domain.Event) error {
	query := `INSERT INTO events (id, user_id, type, payload, status, created_at, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`

	_, err := r.pool.Exec(ctx, query,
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

func (r *eventRepository) CreateBatch(ctx context.Context, events []*domain.Event) error {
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

	br := r.pool.SendBatch(ctx, batch)
	defer br.Close()

	for range events {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func (r *eventRepository) GetByID(ctx context.Context, id string) (*domain.Event, error) {
	query := `SELECT id, user_id, type, payload, status, created_at, processed_at
		FROM events WHERE id = $1`

	var e domain.Event
	err := r.pool.QueryRow(ctx, query, id).Scan(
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

func (r *eventRepository) GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error) {
	query := `SELECT id, user_id, type, payload, status, created_at, processed_at
		FROM events WHERE user_id = $1 ORDER BY created_at DESC`

	rows, err := r.pool.Query(ctx, query, userID)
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

func (r *eventRepository) UpdateStatus(ctx context.Context, id string, status domain.EventStatus) error {
	query := `UPDATE events SET status = $1, processed_at = $2 WHERE id = $3`

	var processedAt *time.Time
	if status == domain.StatusDone {
		now := time.Now()
		processedAt = &now
	}

	_, err := r.pool.Exec(ctx, query, status, processedAt, id)
	return err
}

func (r *eventRepository) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM events WHERE id = $1`
	_, err := r.pool.Exec(ctx, query, id)
	return err
}
