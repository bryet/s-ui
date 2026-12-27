package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/database"
)

func backupDb(output string, exclude string) error {
	if output == "" {
		return fmt.Errorf("-output is required (use - for stdout)")
	}
	source := config.GetDBPath()
	if output != "-" {
		if err := checkBackupOutput(source, output); err != nil {
			return err
		}
	}
	data, err := database.BackupFrom(source, exclude)
	if err != nil {
		return err
	}
	if output == "-" {
		_, err = os.Stdout.Write(data)
		return err
	}
	if err := writeBackup(output, data); err != nil {
		return err
	}
	fmt.Println("backup saved to", output)
	return nil
}

func checkBackupOutput(source, output string) error {
	src, err := os.Stat(source)
	if err != nil {
		return err
	}
	dst, err := os.Lstat(output)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if dst != nil && (!dst.Mode().IsRegular() || os.SameFile(src, dst)) {
		return fmt.Errorf("output must be a regular file separate from the live database")
	}
	srcDir, err := os.Stat(filepath.Dir(source))
	if err != nil {
		return err
	}
	dstDir, err := os.Stat(filepath.Dir(output))
	if err != nil {
		return err
	}
	if os.SameFile(srcDir, dstDir) {
		for _, suffix := range []string{"-wal", "-shm", "-journal"} {
			if filepath.Base(output) == filepath.Base(source)+suffix {
				return fmt.Errorf("output conflicts with a live SQLite file")
			}
		}
	}
	return nil
}

// Publish only after every write, including the final flush, succeeded.
// A failed refresh must leave the previous backup intact.
func writeBackup(output string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(output), ".s-ui-backup-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), output)
}
