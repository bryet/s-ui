package service

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"1.6.7", "1.6.6", true},
		{"v1.7.0", "1.6.6", true},
		{"1.10.0", "1.9.9", true},
		{"1.6.6", "1.6.6", false},
		{"1.6.5", "1.6.6", false},
		{"1.6.6.1", "1.6.6", true},
		{"1.6", "1.6.0", false},
		{"1.7.0-beta", "1.6.6", false},
		{"", "1.6.6", false},
		{"1.6.7", "dev", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sums := "aaa  s-ui-linux-amd64.tar.gz\nBBB *s-ui-linux-arm64.tar.gz\nccc  s-ui-windows-amd64.zip\n"
	if got := checksumFor(sums, "s-ui-linux-amd64.tar.gz"); got != "aaa" {
		t.Errorf("plain entry = %q", got)
	}
	if got := checksumFor(sums, "s-ui-linux-arm64.tar.gz"); got != "bbb" {
		t.Errorf("binary entry = %q", got)
	}
	if got := checksumFor(sums, "s-ui-linux-386.tar.gz"); got != "" {
		t.Errorf("missing entry = %q", got)
	}
}

func TestExtractReleaseIgnoresOtherPaths(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "r.tar.gz")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{
		"s-ui/sui":          "bin",
		"s-ui/install.sh":   "installer",
		"s-ui/s-ui.sh":      "sh",
		"../sui":            "evil",
		"s-ui/../../x":      "evil",
		"other/s-ui.sh":     "evil",
		"s-ui/s-ui.service": "unit",
	} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	f.Close()

	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0700)
	if err := extractRelease(archive, out); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 4 {
		t.Fatalf("extracted %d files, want 4", len(entries))
	}
	if b, _ := os.ReadFile(filepath.Join(out, "sui")); string(b) != "bin" {
		t.Errorf("sui = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "s-ui.sh")); string(b) != "sh" {
		t.Errorf("s-ui.sh = %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "x")); err == nil {
		t.Error("an entry escaped the destination")
	}
}

func TestReleaseTagPattern(t *testing.T) {
	for tag, want := range map[string]bool{"v1.6.7": true, "1.7.0": true, "v1.7.0-beta": false, "v1;rm": false, "": false} {
		if got := releaseTagPattern.MatchString(tag); got != want {
			t.Errorf("tag %q: got %v, want %v", tag, got, want)
		}
	}
}

func TestReleaseSource(t *testing.T) {
	if latestReleaseURL != "https://api.github.com/repos/bryet/s-ui/releases/latest" ||
		releaseDownloadURL != "https://github.com/bryet/s-ui/releases/download/" {
		t.Fatal("update check and archive must use the L2TP fork")
	}
}

func TestCheckBinaryRequiresExactPanelVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a shell")
	}
	bin := filepath.Join(t.TempDir(), "sui")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'S-UI Panel   1.6.11'\necho 'Sing-Box   1.14.9'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.6.1", "1.14.9", "1.6.11"} {
		if err := checkBinary(bin, version); (err == nil) != (version == "1.6.11") {
			t.Errorf("version %s: %v", version, err)
		}
	}
}

func TestScheduleRestartUsesStagedInstaller(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("systemd update")
	}
	stage := t.TempDir()
	t.Setenv("PATH", stage)
	t.Setenv("SUI_DB_FOLDER", filepath.Join(stage, "my db"))
	t.Setenv("ARGS_FILE", filepath.Join(stage, "args"))
	if err := os.WriteFile(filepath.Join(stage, "systemd-run"), []byte(`#!/bin/sh
printf '%s\n' "$@" > "$ARGS_FILE"
exit "$RESULT"
`), 0755); err != nil {
		t.Fatal(err)
	}
	if err := scheduleRestart(stage, "v2.0"); err == nil {
		t.Fatal("scheduled a missing installer")
	}
	installer := filepath.Join(stage, "install.sh")
	if err := os.WriteFile(installer, []byte("#!/bin/bash\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("RESULT", "1")
	if err := scheduleRestart(stage, "v2.0"); err == nil {
		t.Fatal("scheduler failure was ignored")
	}
	t.Setenv("RESULT", "0")
	if err := scheduleRestart(stage, "v2.0"); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(os.Getenv("ARGS_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	want := "--setenv\nSUI_DB_FOLDER=" + os.Getenv("SUI_DB_FOLDER") + "\n/bin/bash\n" + installer + "\n--apply-upgrade\nv2.0\n"
	if !strings.HasSuffix(string(args), want) {
		t.Fatalf("systemd-run args: %s", args)
	}
}

func TestRetryAfterInstallerExitsBeforeStop(t *testing.T) {
	var state upgradeState
	if !state.begin() {
		t.Fatal("first update rejected")
	}
	if state.begin() {
		t.Fatal("concurrent download accepted")
	}
	stage := t.TempDir()
	state.stage = stage
	state.Unlock()
	if state.begin() {
		t.Fatal("second update accepted while the installer is pending")
	}
	if err := os.Remove(stage); err != nil {
		t.Fatal(err)
	}
	if !state.begin() {
		t.Fatal("retry rejected after the installer cleaned up")
	}
	state.Unlock()
}
