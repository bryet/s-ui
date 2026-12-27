package cmd

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/database"
)

func TestBackupRefusesMissingSourceAndLiveFiles(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUI_DB_FOLDER", dir)
	path := config.GetDBPath()
	output := filepath.Join(dir, "archive.db")
	if err := backupDb(output, ""); err == nil {
		t.Fatal("backed up a missing database")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("backup created a database")
	}
	if err := database.InitDB(path); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", path, path + "-shm", path + "-wal", path + "-journal", dir} {
		if err := backupDb(name, ""); err == nil {
			t.Errorf("accepted output %q", name)
		}
	}
	if err := os.Link(path, output); err == nil {
		if err := backupDb(output, ""); err == nil {
			t.Fatal("accepted a hard link to the database")
		}
	}
}

func TestBackupPreservesPreviousFileOnFailure(t *testing.T) {
	t.Setenv("SUI_DB_FOLDER", t.TempDir())
	out := filepath.Join(t.TempDir(), "backup.db")
	if err := os.WriteFile(out, []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.GetDBPath(), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := backupDb(out, ""); err == nil {
		t.Fatal("invalid source accepted")
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "previous" {
		t.Fatal("failed backup changed the previous file")
	}
	if err := writeBackup(out, []byte("new")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(out)
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf("backup permissions: %v, %v", info, err)
	}
}
