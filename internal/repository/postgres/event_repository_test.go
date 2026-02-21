package postgres

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"event-service/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	if testDBURL := os.Getenv("TEST_DB_URL"); testDBURL != "" {
		return runWithExternalDB(ctx, m, testDBURL)
	}
	return runWithTestcontainers(ctx, m)
}

// runWithExternalDB uses an existing PostgreSQL server (e.g. the docker compose db service).
// It drops and recreates the target database on every run for a clean state.
func runWithExternalDB(ctx context.Context, m *testing.M, testDBURL string) int {
	if err := recreateTestDB(ctx, testDBURL); err != nil {
		log.Fatalf("recreate test database: %v", err)
	}

	pool, err := pgxpool.New(ctx, testDBURL)
	if err != nil {
		log.Fatalf("connect to test database: %v", err)
	}
	defer pool.Close()
	testPool = pool

	if err := applyMigrations(ctx, pool); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	return m.Run()
}

// recreateTestDB connects to the postgres system database on the same server,
// terminates any lingering connections to the test database, then drops and recreates it.
func recreateTestDB(ctx context.Context, testDBURL string) error {
	u, err := url.Parse(testDBURL)
	if err != nil {
		return fmt.Errorf("parse TEST_DB_URL: %w", err)
	}

	dbName := strings.TrimPrefix(u.Path, "/")
	u.Path = "/postgres"
	adminURL := u.String()

	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("connect to postgres database: %w", err)
	}
	defer conn.Close(ctx)

	// Terminate any lingering connections so DROP DATABASE can proceed.
	_, _ = conn.Exec(ctx,
		"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1", dbName)

	id := pgx.Identifier{dbName}.Sanitize()
	if _, err := conn.Exec(ctx, fmt.Sprintf("DROP DATABASE IF EXISTS %s", id)); err != nil {
		return fmt.Errorf("drop test database: %w", err)
	}
	if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s", id)); err != nil {
		return fmt.Errorf("create test database: %w", err)
	}

	return nil
}

// runWithTestcontainers spins up a temporary PostgreSQL container.
// Used as a fallback when TEST_DB_URL is not set (local dev with Go installed).
func runWithTestcontainers(ctx context.Context, m *testing.M) int {
	container, err := tcpostgres.Run(ctx, "postgres:18.1-alpine",
		tcpostgres.WithDatabase("testdb"),
		tcpostgres.WithUsername("test"),
		tcpostgres.WithPassword("test"),
		testcontainers.WithWaitStrategy(
			wait.ForAll(
				wait.ForListeningPort("5432/tcp"),
				wait.ForExec([]string{"pg_isready", "-d", "testdb", "-U", "test"}).
					WithStartupTimeout(5*5*time.Second),
			).WithDeadline(30*time.Second),
		),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}
	defer func() {
		if err := container.Terminate(ctx); err != nil {
			log.Printf("terminate container: %v", err)
		}
	}()

	dbURL, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Fatalf("get connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("create pool: %v", err)
	}
	defer pool.Close()
	testPool = pool

	if err := applyMigrations(ctx, pool); err != nil {
		log.Fatalf("apply migrations: %v", err)
	}

	return m.Run()
}

// applyMigrations executes all *.up.sql files in order using the provided pool.
// Uses pgx directly — no separate DB driver needed.
func applyMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	const migrationsDir = "../../../migrations"

	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		return err
	}

	// os.ReadDir returns entries sorted by name, but be explicit.
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".up.sql") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(migrationsDir, entry.Name()))
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(data)); err != nil {
			return err
		}
	}
	return nil
}

func cleanEvents(t *testing.T) {
	t.Helper()
	_, err := testPool.Exec(context.Background(), "DELETE FROM events")
	require.NoError(t, err)
}

func newTestEvent(userID string) *domain.Event {
	return &domain.Event{
		ID:        uuid.New().String(),
		UserID:    userID,
		Type:      "test.event",
		Payload:   []byte(`{"key":"value"}`),
		Status:    domain.StatusNew,
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}
}

func newRepo() *EventRepository {
	return NewEventRepository(testPool)
}

func TestCreate_InsertsEvent(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	require.NoError(t, repo.Create(ctx, event))

	got, err := repo.GetByID(ctx, event.ID)
	require.NoError(t, err)
	require.NotNil(t, got)

	assert.Equal(t, event.ID, got.ID)
	assert.Equal(t, event.UserID, got.UserID)
	assert.Equal(t, event.Type, got.Type)
	assert.JSONEq(t, string(event.Payload), string(got.Payload))
	assert.Equal(t, event.Status, got.Status)
	assert.WithinDuration(t, event.CreatedAt, got.CreatedAt, time.Second)
}

func TestCreate_DuplicateID(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	require.NoError(t, repo.Create(ctx, event))

	err := repo.Create(ctx, event)
	assert.Error(t, err)
}

func TestCreateBatch_InsertsAll(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	userID := uuid.New().String()
	events := []*domain.Event{
		newTestEvent(userID),
		newTestEvent(userID),
		newTestEvent(userID),
	}

	require.NoError(t, repo.CreateBatch(ctx, events))

	got, err := repo.GetByUserID(ctx, userID)
	require.NoError(t, err)
	assert.Len(t, got, 3)
}

func TestGetByID_NotFound(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	got, err := repo.GetByID(ctx, uuid.New().String())
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestGetByUserID_OrderedDesc(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	userID := uuid.New().String()
	base := time.Now().UTC().Truncate(time.Millisecond)
	events := []*domain.Event{
		{ID: uuid.New().String(), UserID: userID, Type: "t", Payload: []byte(`{}`), Status: domain.StatusNew, CreatedAt: base},
		{ID: uuid.New().String(), UserID: userID, Type: "t", Payload: []byte(`{}`), Status: domain.StatusNew, CreatedAt: base.Add(time.Second)},
		{ID: uuid.New().String(), UserID: userID, Type: "t", Payload: []byte(`{}`), Status: domain.StatusNew, CreatedAt: base.Add(2 * time.Second)},
	}

	for _, e := range events {
		require.NoError(t, repo.Create(ctx, e))
	}

	got, err := repo.GetByUserID(ctx, userID)
	require.NoError(t, err)
	require.Len(t, got, 3)

	// Newest first.
	assert.True(t, got[0].CreatedAt.After(got[1].CreatedAt) || got[0].CreatedAt.Equal(got[1].CreatedAt))
	assert.True(t, got[1].CreatedAt.After(got[2].CreatedAt) || got[1].CreatedAt.Equal(got[2].CreatedAt))
}

func TestGetByUserID_WrongUser(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	userA := uuid.New().String()
	userB := uuid.New().String()

	require.NoError(t, repo.Create(ctx, newTestEvent(userA)))

	got, err := repo.GetByUserID(ctx, userB)
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestClaimForProcessing_TransitionsToProcessing(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	require.NoError(t, repo.Create(ctx, event))

	claimed, err := repo.ClaimForProcessing(ctx, event.ID)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	assert.Equal(t, domain.StatusProcessing, claimed.Status)
}

func TestClaimForProcessing_AlreadyProcessing(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	event.Status = domain.StatusProcessing
	require.NoError(t, repo.Create(ctx, event))

	claimed, err := repo.ClaimForProcessing(ctx, event.ID)
	require.NoError(t, err)
	assert.Nil(t, claimed)
}

func TestClaimForProcessing_NotFound(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	claimed, err := repo.ClaimForProcessing(ctx, uuid.New().String())
	require.NoError(t, err)
	assert.Nil(t, claimed)
}

func TestUpdateStatus_Done_SetsProcessedAt(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	require.NoError(t, repo.Create(ctx, event))

	require.NoError(t, repo.UpdateStatus(ctx, event.ID, domain.StatusDone))

	got, err := repo.GetByID(ctx, event.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.NotNil(t, got.ProcessedAt)
	assert.Equal(t, domain.StatusDone, got.Status)
}

func TestUpdateStatus_NonDone_LeavesProcessedAtNil(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	require.NoError(t, repo.Create(ctx, event))

	require.NoError(t, repo.UpdateStatus(ctx, event.ID, domain.StatusProcessing))

	got, err := repo.GetByID(ctx, event.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Nil(t, got.ProcessedAt)
}

func TestDelete_RemovesEvent(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	event := newTestEvent(uuid.New().String())
	require.NoError(t, repo.Create(ctx, event))

	require.NoError(t, repo.Delete(ctx, event.ID))

	got, err := repo.GetByID(ctx, event.ID)
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestDelete_NonExistent(t *testing.T) {
	cleanEvents(t)
	repo := newRepo()
	ctx := context.Background()

	err := repo.Delete(ctx, uuid.New().String())
	assert.NoError(t, err)
}
