package sqlite

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/audit"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/repository"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "integration.db")
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return store, path
}

func seedUser(t *testing.T, store *Store, role domain.Role, suffix string) domain.User {
	t.Helper()
	now := time.Date(2026, 8, 25, 8, 0, 0, 0, time.UTC)
	user := domain.User{Email: suffix + "@example.test", DisplayName: suffix, PasswordHash: "hash", Role: role, Active: true, CreatedAt: now, UpdatedAt: now}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		created, err := tx.CreateUser(context.Background(), user)
		user = created
		return err
	})
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}
	return user
}

func seedProducer(t *testing.T, store *Store, owner domain.User, state domain.ProducerState, suffix string) domain.Producer {
	t.Helper()
	now := time.Date(2026, 8, 25, 8, 0, 0, 0, time.UTC)
	value := domain.Producer{OwnerUserID: owner.ID, Name: "producer-" + suffix, Kind: domain.KindTea, QualificationRef: "QUAL-" + suffix, State: state, Version: 1, CreatedAt: now, UpdatedAt: now}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		created, err := tx.CreateProducer(context.Background(), value)
		value = created
		return err
	})
	if err != nil {
		t.Fatalf("seed producer: %v", err)
	}
	return value
}

func TestOpenAppliesAllVersionedMigrationsAndForeignKeys(t *testing.T) {
	store, _ := openTestStore(t)
	var migrationCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&migrationCount); err != nil {
		t.Fatal(err)
	}
	if migrationCount != 1 {
		t.Fatalf("migration count = %d, want 1", migrationCount)
	}
	var tableCount int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`).Scan(&tableCount); err != nil {
		t.Fatal(err)
	}
	if tableCount < 17 {
		t.Fatalf("table count = %d, want at least 17 including migration ledger", tableCount)
	}
	result, err := store.db.Exec(`INSERT INTO sessions(user_id,token_hash,expires_at,last_seen_at,created_at) VALUES(999,'bad','x','x','x')`)
	if err == nil {
		rows, _ := result.RowsAffected()
		t.Fatalf("foreign-key violating insert succeeded (%d rows)", rows)
	}
}

func TestMigrationIsIdempotentAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reopen.db")
	first, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer second.Close()
	var count int
	if err := second.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version=1`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("version 1 rows = %d, want 1", count)
	}
}

func TestTransactionRollsBackEveryWriteOnAuditFailure(t *testing.T) {
	store, _ := openTestStore(t)
	owner := seedUser(t, store, domain.RoleProducer, "rollback-owner")
	now := time.Now().UTC()
	producer := domain.Producer{OwnerUserID: owner.ID, Name: "rollback producer", Kind: domain.KindTea, QualificationRef: "ROLLBACK", State: domain.ProducerPending, Version: 1, CreatedAt: now, UpdatedAt: now}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		created, err := tx.CreateProducer(context.Background(), producer)
		if err != nil {
			return err
		}
		badActor := int64(999999)
		return tx.AppendAudit(context.Background(), audit.Event{ActorID: &badActor, RequestID: "rollback", ObjectType: "producer", ObjectRef: fmt.Sprint(created.ID), Action: "submit", Outcome: "success", Details: "{}", OccurredAt: now})
	})
	if err == nil {
		t.Fatal("transaction unexpectedly succeeded")
	}
	var count int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM producers WHERE qualification_ref='ROLLBACK'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rolled-back producer count = %d", count)
	}
}

func TestUserSessionLifecyclePersistsAndRevokes(t *testing.T) {
	store, _ := openTestStore(t)
	user := seedUser(t, store, domain.RoleInspector, "session-user")
	now := time.Date(2026, 8, 25, 9, 0, 0, 0, time.UTC)
	session := domain.Session{UserID: user.ID, TokenHash: "token-hash", ExpiresAt: now.Add(time.Hour), LastSeenAt: now, CreatedAt: now}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		created, err := tx.CreateSession(context.Background(), session)
		session = created
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var found domain.Session
	var owner domain.User
	err = store.View(context.Background(), func(tx repository.Tx) error {
		var err error
		found, owner, err = tx.SessionByHash(context.Background(), "token-hash")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if found.ID != session.ID || owner.ID != user.ID {
		t.Fatalf("session/user mismatch: %+v %+v", found, owner)
	}
	err = store.Transact(context.Background(), func(tx repository.Tx) error {
		if err := tx.TouchSession(context.Background(), found.ID, now.Add(time.Minute)); err != nil {
			return err
		}
		return tx.RevokeSession(context.Background(), "token-hash", now.Add(2*time.Minute))
	})
	if err != nil {
		t.Fatal(err)
	}
	err = store.View(context.Background(), func(tx repository.Tx) error {
		var err error
		found, _, err = tx.SessionByHash(context.Background(), "token-hash")
		return err
	})
	if err != nil || found.RevokedAt == nil {
		t.Fatalf("revoked session = %+v, %v", found, err)
	}
}

func TestProducerOptimisticVersionRejectsLostUpdate(t *testing.T) {
	store, _ := openTestStore(t)
	owner := seedUser(t, store, domain.RoleProducer, "version-owner")
	producer := seedProducer(t, store, owner, domain.ProducerPending, "version")
	first := producer
	first.State = domain.ProducerApproved
	first.Version++
	second := producer
	second.State = domain.ProducerRejected
	second.Version++
	if err := store.Transact(context.Background(), func(tx repository.Tx) error {
		return tx.UpdateProducer(context.Background(), first, producer.Version)
	}); err != nil {
		t.Fatalf("first update: %v", err)
	}
	err := store.Transact(context.Background(), func(tx repository.Tx) error {
		return tx.UpdateProducer(context.Background(), second, producer.Version)
	})
	if !apperror.IsCode(err, apperror.CodeConflict) {
		t.Fatalf("stale update error = %v, want conflict", err)
	}
}

func TestConcurrentVersionUpdatesHaveOneBusinessWinner(t *testing.T) {
	store, _ := openTestStore(t)
	owner := seedUser(t, store, domain.RoleProducer, "concurrent-owner")
	producer := seedProducer(t, store, owner, domain.ProducerPending, "concurrent")
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, state := range []domain.ProducerState{domain.ProducerApproved, domain.ProducerRejected} {
		state := state
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			candidate := producer
			candidate.State = state
			candidate.Version++
			results <- store.Transact(context.Background(), func(tx repository.Tx) error {
				return tx.UpdateProducer(context.Background(), candidate, producer.Version)
			})
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	var success, conflicts int
	for err := range results {
		switch {
		case err == nil:
			success++
		case apperror.IsCode(err, apperror.CodeConflict):
			conflicts++
		default:
			t.Fatalf("unexpected concurrent result: %v", err)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("success/conflicts = %d/%d, want 1/1", success, conflicts)
	}
}

func TestProducerPaginationFilterAndOrdering(t *testing.T) {
	store, _ := openTestStore(t)
	for i := 0; i < 7; i++ {
		owner := seedUser(t, store, domain.RoleProducer, fmt.Sprintf("page-owner-%d", i))
		state := domain.ProducerPending
		if i%2 == 0 {
			state = domain.ProducerApproved
		}
		seedProducer(t, store, owner, state, fmt.Sprintf("page-%d", i))
	}
	var values []domain.Producer
	var total int
	err := store.View(context.Background(), func(tx repository.Tx) error {
		var err error
		values, total, err = tx.ListProducers(context.Background(), domain.ProducerApproved, repository.Page{Limit: 2, Offset: 1})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(values) != 2 {
		t.Fatalf("total/page = %d/%d, want 4/2", total, len(values))
	}
	if values[0].ID <= values[1].ID {
		t.Fatalf("page is not newest first: %d then %d", values[0].ID, values[1].ID)
	}
}

func TestContextCancellationReachesDatabase(t *testing.T) {
	store, _ := openTestStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := store.View(ctx, func(tx repository.Tx) error {
		_, err := tx.UserByID(ctx, 1)
		return err
	})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled query error = %v", err)
	}
}
