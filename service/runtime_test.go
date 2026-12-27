package service

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
)

type restoreUpload struct{ *bytes.Reader }

func (restoreUpload) Close() error { return nil }

// The incoming database and the current one deliberately share a client name.
func restoreFixture(t *testing.T) (*Runtime, *model.Client, restoreUpload) {
	t.Helper()
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	if err := database.InitDB(config.GetDBPath()); err != nil {
		t.Fatal(err)
	}
	oldPending, oldOnline, oldUpdate, prevCore := pendingStats, onlineResources, LastUpdate, corePtr
	pendingStats, onlineResources, corePtr = nil, &onlines{}, nil
	t.Cleanup(func() {
		pendingStats, onlineResources, LastUpdate, corePtr = oldPending, oldOnline, oldUpdate, prevCore
		if pool, err := database.GetDB().DB(); err == nil {
			pool.Close()
		}
	})
	db := database.GetDB()
	if err := db.Create(&model.Setting{Key: "version", Value: config.GetSchemaVersion()}).Error; err != nil {
		t.Fatal(err)
	}
	c := createClient(t, db, &model.Client{Name: "shared", Up: 7})
	data, err := database.GetDb("")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Model(c).Update("up", 100).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := saveStats(db.WithContext(ctx), []model.Stats{{Resource: "user", Tag: c.Name, Direction: true, Traffic: 43}}, true, 60); err == nil {
		t.Fatal("missing initial save failure")
	}
	return NewRuntime(true, 60), c, restoreUpload{bytes.NewReader(data)}
}

func TestRestoreDrainsPreviousRuntime(t *testing.T) {
	run, client, upload := restoreFixture(t)
	// A handler or job has started but has yet to issue its final query.
	work, importer := run.Begin(), run.Begin()
	done := make(chan error, 1)
	go func() {
		defer importer.End()
		_, err := importer.Restore(upload)
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		probe := run.Begin()
		if probe == nil {
			break
		}
		probe.End()
		if time.Now().After(deadline) {
			work.End()
			t.Fatal("restore never blocked admission")
		}
		runtime.Gosched()
	}
	select {
	case err := <-done:
		work.End()
		t.Fatalf("restore did not wait for in-flight work: %v", err)
	default:
	}
	err := database.GetDB().Exec("UPDATE clients SET up = up + 1").Error
	work.End()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("restore did not finish")
	}
	select {
	case <-run.Restored():
	default:
		t.Fatal("missing restart notification")
	}
	run.Stop()
	if run.Begin() != nil {
		t.Fatal("old runtime still accepts work")
	}
	if len(pendingStats) != 0 || len(onlineResources.User) != 0 {
		t.Fatal("old traffic or online users still queued")
	}
	if err := saveStats(database.GetDB(), nil, true, 60); err != nil {
		t.Fatal(err)
	}
	if got := reload(t, database.GetDB(), client.Id).Up; got != 7 {
		t.Fatalf("imported client up=%d, want 7", got)
	}
	fallbacks, err := filepath.Glob(config.GetDBPath() + ".backup-*")
	if err != nil || len(fallbacks) != 1 {
		t.Fatalf("fallback count=%d, error=%v", len(fallbacks), err)
	}
	old, err := sql.Open("sqlite3", "file:"+fallbacks[0]+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	var up, traffic int64
	if err := old.QueryRow("SELECT up, (SELECT sum(traffic) FROM stats) FROM clients").Scan(&up, &traffic); err != nil {
		t.Fatal(err)
	}
	if up != 144 || traffic != 43 {
		t.Fatalf("fallback up=%d, traffic=%d", up, traffic)
	}
}

func TestRestoreAbortsIfFinalStatsFail(t *testing.T) {
	run, client, upload := restoreFixture(t)
	db := database.GetDB()
	if err := db.Exec("CREATE TRIGGER block_stats BEFORE INSERT ON stats BEGIN SELECT RAISE(ABORT,'busy'); END").Error; err != nil {
		t.Fatal(err)
	}
	importer := run.Begin()
	_, err := importer.Restore(upload)
	importer.End()
	if err == nil || database.GetDB() != db || len(pendingStats) != 1 {
		t.Fatalf("failed import: err=%v pending=%d", err, len(pendingStats))
	}
	select {
	case <-run.Restored():
		t.Fatal("failed import scheduled restart")
	default:
	}
	op := run.Begin()
	if op == nil {
		t.Fatal("failure left operations blocked")
	}
	defer op.End()
	if err := db.Exec("DROP TRIGGER block_stats").Error; err != nil {
		t.Fatal(err)
	}
	if err := saveStats(db, nil, true, 60); err != nil {
		t.Fatal(err)
	}
	if got := reload(t, db, client.Id).Up; got != 143 {
		t.Fatalf("after retry up=%d", got)
	}
}

func TestConcurrentRestoresOnlyReplaceOnce(t *testing.T) {
	run, _, upload := restoreFixture(t)
	first, second := run.Begin(), run.Begin()
	done := make(chan error, 2)
	for _, op := range []*Operation{first, second} {
		reader := *upload.Reader
		go func() {
			defer op.End()
			_, err := op.Restore(restoreUpload{&reader})
			done <- err
		}()
	}
	// An observer may look up the global pool while it is being reopened.
	// Do not use the handle for queries outside an admitted operation.
	var successes int
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	deadline := time.After(10 * time.Second)
	for finished := 0; finished < 2; {
		select {
		case err := <-done:
			finished++
			if err == nil {
				successes++
			}
		case <-deadline:
			t.Fatal("concurrent restores deadlocked")
		case <-tick.C:
			if database.GetDB() == nil {
				t.Fatal("observed an uninitialized database")
			}
		}
	}
	run.Stop()
	backups, err := filepath.Glob(config.GetDBPath() + ".backup-*")
	if successes != 1 || err != nil || len(backups) != 1 {
		t.Fatalf("successes=%d backups=%d err=%v", successes, len(backups), err)
	}
}
