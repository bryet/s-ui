package cronjob

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/logger"
	"github.com/op/go-logging"
)

func TestScheduledResetCommitsBoundaryWithTraffic(t *testing.T) {
	logger.InitLogger(logging.ERROR)
	if err := database.InitDB(filepath.Join(t.TempDir(), "panel.db")); err != nil {
		t.Fatal(err)
	}
	db := database.GetDB()
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	job := NewResetTrafficJob()
	for _, q := range []string{
		"INSERT INTO settings(key,value) VALUES ('globalReset','@daily'),('globalResetLast','1')",
		"INSERT INTO clients(name,up,down,total_up,total_down,enable) VALUES ('shared',21,0,5,0,1)",
		"CREATE TRIGGER block_next BEFORE UPDATE ON settings WHEN old.key='globalResetLast' BEGIN SELECT RAISE(ABORT,'busy'); END",
	} {
		if err := db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func(up, total int64, changes int64) {
		t.Helper()
		var c model.Client
		if err := db.First(&c).Error; err != nil {
			t.Fatal(err)
		}
		var count int64
		if err := db.Model(&model.Changes{}).Count(&count).Error; err != nil {
			t.Fatal(err)
		}
		if c.Up != up || c.TotalUp != total || count != changes {
			t.Errorf("got up=%d total=%d changes=%d, want %d/%d/%d", c.Up, c.TotalUp, count, up, total, changes)
		}
	}
	job.Run()
	check(21, 5, 0)
	if err := db.Exec("DROP TRIGGER block_next").Error; err != nil {
		t.Fatal(err)
	}
	job.Run()
	check(0, 26, 1)
	if next, err := job.GetGlobalResetLast(); err != nil || next <= time.Now().Unix() {
		t.Fatalf("next=%d err=%v", next, err)
	}
	if err := db.Exec("UPDATE clients SET up=9").Error; err != nil {
		t.Fatal(err)
	}
	job.Run()
	check(9, 26, 1)
}
