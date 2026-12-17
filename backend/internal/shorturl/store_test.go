package shorturl

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"go.uber.org/goleak"

	"ft_lgtm/backend/internal/run"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

var discard = slog.New(slog.DiscardHandler)

const (
	busyTimeout = 50 * time.Millisecond
	firstCID    = "bafyfirst"
	secondCID   = "bafysecond"
)

func newStore(t *testing.T, path string) *Store {
	t.Helper()
	store := New(path, busyTimeout, nil, discard)
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func databasePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "short urls?.db")
}

func requireMapping(t *testing.T, store *Store, shortID, want string) {
	t.Helper()
	if cid, err := store.Lookup(t.Context(), shortID); err != nil || cid != want {
		t.Fatalf("Lookup(%q) = %q, %v; want %q", shortID, cid, err, want)
	}
}

func insert(t *testing.T, store *Store, shortID, cid string) {
	t.Helper()
	if err := store.Insert(t.Context(), shortID, cid); err != nil {
		t.Fatal(err)
	}
}

func TestMappingsSurviveReopening(t *testing.T) {
	path := databasePath(t)
	first := newStore(t, path)
	insert(t, first, "a", firstCID)
	insert(t, first, "b", firstCID)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := newStore(t, path)
	requireMapping(t, second, "a", firstCID)
	requireMapping(t, second, "b", firstCID)
	if info, err := os.Stat(path); err != nil || info.Mode() != fileMode {
		t.Fatalf("database file %v, %v; want mode 0600", info, err)
	}
}

func TestOpenSetsTheModeOfAnExistingFile(t *testing.T) {
	path := databasePath(t)
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := newStore(t, path).Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode() != fileMode {
		t.Fatalf("database file %v, %v; want mode 0600", info, err)
	}
}

func TestATakenShortIDKeepsItsMapping(t *testing.T) {
	store := newStore(t, databasePath(t))
	insert(t, store, "a", firstCID)
	if err := store.Insert(t.Context(), "a", secondCID); !errors.Is(err, run.ErrShortIDTaken) {
		t.Fatalf("Insert() = %v, want ErrShortIDTaken", err)
	}
	requireMapping(t, store, "a", firstCID)
}

func TestLookupOfAnUnknownShortID(t *testing.T) {
	store := newStore(t, databasePath(t))
	if cid, err := store.Lookup(t.Context(), "' OR 1=1 --"); !errors.Is(err, run.ErrShortIDUnknown) {
		t.Fatalf("Lookup() = %q, %v; want ErrShortIDUnknown", cid, err)
	}
}

// lockDatabase holds the write lock through a second connection, as another process would.
func lockDatabase(t *testing.T, path string) {
	t.Helper()
	other, err := New(path, 0, nil, discard).openDatabase(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	connection, err := other.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := connection.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(connection.Close(), other.Close()); err != nil {
			t.Error(err)
		}
	})
}

func TestALockedDatabaseFailsAfterTheBusyTimeout(t *testing.T) {
	path := databasePath(t)
	store := newStore(t, path)
	insert(t, store, "a", firstCID)
	lockDatabase(t, path)
	started := time.Now()
	err := store.Insert(t.Context(), "b", firstCID)
	if err == nil || errors.Is(err, run.ErrShortIDTaken) || time.Since(started) < busyTimeout {
		t.Fatalf("Insert() = %v after %v; want a storage error after the busy timeout", err, time.Since(started))
	}
	requireMapping(t, store, "a", firstCID)
}

// TestTheContextEndsAWaitForTheLock keeps the stage timeout above the driver's own wait (docs/milestones.md DEC-05).
func TestTheContextEndsAWaitForTheLock(t *testing.T) {
	path := databasePath(t)
	store := New(path, time.Minute, nil, discard)
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	insert(t, store, "a", firstCID)
	lockDatabase(t, path)
	ctx, cancel := context.WithTimeout(t.Context(), busyTimeout)
	defer cancel()
	started := time.Now()
	err := store.Insert(ctx, "b", firstCID)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 10*time.Second {
		t.Fatalf("Insert() = %v after %v; want the context's deadline", err, time.Since(started))
	}
	requireMapping(t, store, "a", firstCID)
}

func TestTheStoreOpensAgainAfterAFailure(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "volume")
	store := newStore(t, filepath.Join(directory, "short-urls.db"))
	if err := store.Open(t.Context()); err == nil {
		t.Fatal("Open() = nil without a directory")
	}
	if _, err := store.Lookup(t.Context(), "a"); err == nil || errors.Is(err, run.ErrShortIDUnknown) {
		t.Fatalf("Lookup() = %v, want a storage error", err)
	}
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	insert(t, store, "a", firstCID)
	requireMapping(t, store, "a", firstCID)
}

func TestAFileThatIsNoDatabaseIsAStorageError(t *testing.T) {
	path := databasePath(t)
	if err := os.WriteFile(path, []byte("this file is not a SQLite database, only text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := newStore(t, path).Open(t.Context()); err == nil {
		t.Fatal("Open() = nil for a text file")
	}
}

func TestConcurrentInsertionsAndLookups(t *testing.T) {
	store := newStore(t, databasePath(t))
	const writers = 50
	var group sync.WaitGroup
	for i := range writers {
		group.Go(func() {
			shortID := fmt.Sprint("id", i)
			if err := store.Insert(t.Context(), shortID, firstCID); err != nil {
				t.Error(err)
			}
			if cid, err := store.Lookup(t.Context(), shortID); err != nil || cid != firstCID {
				t.Errorf("Lookup(%q) = %q, %v", shortID, cid, err)
			}
		})
	}
	group.Wait()
	var count int
	if err := store.db.QueryRowContext(t.Context(), "SELECT count(*) FROM short_urls").Scan(&count); err != nil || count != writers {
		t.Fatalf("%d mappings, %v; want %d", count, err, writers)
	}
}

func TestOpenRefusesAFIFOWithoutBlocking(t *testing.T) {
	path := filepath.Join(t.TempDir(), "short-urls.db")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	opened := make(chan error, 1)
	go func() { opened <- New(path, time.Second, nil, discard).Open(t.Context()) }()
	select {
	case err := <-opened:
		if err == nil {
			t.Fatal("Open() accepted a FIFO")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Open() blocked on a FIFO")
	}
}
