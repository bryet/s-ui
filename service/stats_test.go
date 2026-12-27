package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/alireza0/s-ui/database/model"

	"gorm.io/gorm"
)

// Retried cycles fold into one row per (resource, tag, direction) instead of
// piling up (#1294).
func TestMergeStatsFoldsRetries(t *testing.T) {
	var rows []model.Stats
	for i := 0; i < 100; i++ {
		rows = append(rows,
			model.Stats{Resource: "user", Tag: "alice", Direction: true, Traffic: 1},
			model.Stats{Resource: "user", Tag: "alice", Direction: false, Traffic: 2},
			model.Stats{Resource: "inbound", Tag: "alice", Direction: true, Traffic: 3},
		)
	}
	merged := mergeStats(rows)
	if len(merged) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(merged))
	}
	for i, want := range []int64{100, 200, 300} {
		if merged[i].Traffic != want {
			t.Fatalf("row %d: expected traffic %d, got %d", i, want, merged[i].Traffic)
		}
	}
}

func statsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := clientTestDB(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	oldPending, oldOnline := pendingStats, onlineResources
	pendingStats, onlineResources = nil, &onlines{}
	t.Cleanup(func() {
		pool.Close()
		pendingStats, onlineResources = oldPending, oldOnline
	})
	return db
}

// A deferred constraint lets the statement succeed and only fails COMMIT.
// All statements must use the same connection for PRAGMA foreign_keys.
func failCommit(t *testing.T, db *gorm.DB, event string) {
	t.Helper()
	for _, query := range []string{
		"PRAGMA foreign_keys = ON",
		"CREATE TABLE parent (id INTEGER PRIMARY KEY)",
		"CREATE TABLE child (p INTEGER REFERENCES parent(id) DEFERRABLE INITIALLY DEFERRED)",
		"CREATE TRIGGER fail_commit AFTER " + event + " BEGIN INSERT INTO child VALUES (1); END",
	} {
		if err := db.Exec(query).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestSaveStatsCommitFailureRetriesOnce(t *testing.T) {
	db := statsTestDB(t)
	client := createClient(t, db, &model.Client{Name: "shared", Up: 3})
	failCommit(t, db, "INSERT ON stats")
	batch := []model.Stats{{Resource: "user", Tag: client.Name, Direction: true, Traffic: 17}}
	if err := saveStats(db, batch, true, 60); err == nil {
		t.Error("failed commit returned success")
	}
	if got := reload(t, db, client.Id); got.Up != 3 || got.OnlineAt != 0 {
		t.Fatalf("failed commit changed client: up=%d online=%d", got.Up, got.OnlineAt)
	}
	if len(onlineResources.User) != 0 || len(pendingStats) != 1 {
		t.Fatal("failed commit should keep the batch and leave online users unchanged")
	}
	if err := db.Exec("DROP TRIGGER fail_commit").Error; err != nil {
		t.Fatal(err)
	}
	// An unrelated insert can take the row ID of the rolled back sample.
	if err := db.Create(&model.Stats{Resource: "inbound", Tag: "other", Traffic: 1}).Error; err != nil {
		t.Fatal(err)
	}
	batch[0].Traffic = 5
	if err := saveStats(db, batch, true, 60); err != nil {
		t.Fatal(err)
	}
	if got := onlineResources.User; len(got) != 1 || got[0] != client.Name {
		t.Fatalf("wrong online users: %v", got)
	}
	if err := saveStats(db, nil, true, 60); err != nil {
		t.Fatal(err)
	}
	if got := reload(t, db, client.Id); got.Up != 25 || got.OnlineAt == 0 {
		t.Errorf("after retry up=%d online=%d", got.Up, got.OnlineAt)
	}
	var stats []model.Stats
	if err := db.Where("resource = ?", "user").Find(&stats).Error; err != nil {
		t.Fatal(err)
	}
	if len(stats) != 1 || stats[0].Traffic != 22 || len(pendingStats) != 0 {
		t.Fatalf("unexpected retry result: %+v pending=%d", stats, len(pendingStats))
	}
}

func TestSaveStatsBeginFailure(t *testing.T) {
	db := statsTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	batch := []model.Stats{{Resource: "inbound", Tag: "in", Traffic: 11}}
	if err := saveStats(db.WithContext(ctx), batch, false, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("begin error = %v, want context.Canceled", err)
	}
	if len(pendingStats) != 1 || len(onlineResources.Inbound) != 0 {
		t.Fatal("failed begin discarded pending traffic or published online resources")
	}
	if err := saveStats(db, nil, true, 0); err != nil {
		t.Fatal(err)
	}
	var stat model.Stats
	if err := db.First(&stat).Error; err != nil || stat.Traffic != 11 {
		t.Fatalf("retried stats = %+v, err = %v", stat, err)
	}
}

func TestSaveStatsConcurrentFailures(t *testing.T) {
	db := statsTestDB(t)
	client := createClient(t, db, &model.Client{Name: "shared"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	const n = 32
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			batch := []model.Stats{{Resource: "user", Tag: client.Name, Traffic: 1}}
			if err := saveStats(db.WithContext(ctx), batch, false, 0); err == nil {
				t.Error("canceled transaction returned success")
			}
		}()
	}
	wg.Wait()
	if err := saveStats(db, nil, false, 0); err != nil {
		t.Fatal(err)
	}
	if got := reload(t, db, client.Id); got.Down != n {
		t.Fatalf("down = %d, want %d", got.Down, n)
	}
}
