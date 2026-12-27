package service

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/alireza0/s-ui/logger"
	"github.com/alireza0/s-ui/util/common"
)

const (
	installedBinary = "/usr/local/s-ui/sui"
	// The unit install.sh writes. Upgrading in place only makes sense for the
	// installation that unit runs; anything else was set up by hand.
	systemdUnit = "s-ui.service"
	// Well above the size of a release archive, so a broken or hostile answer
	// cannot fill the disk.
	maxArchiveSize = 512 << 20
)

// Only a plain dotted tag reaches a URL or the restart script.
var releaseTagPattern = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+)*$`)

// A scheduled installer can fail before it stops the current process, e.g.
// if another installation holds the lock. Its EXIT trap removes the staging
// directory in that case, allowing a retry without restarting the panel.
type upgradeState struct {
	sync.Mutex
	stage string
}

func (u *upgradeState) begin() bool {
	if !u.TryLock() {
		return false
	}
	if u.stage != "" {
		if _, err := os.Stat(u.stage); !os.IsNotExist(err) {
			u.Unlock()
			return false
		}
		u.stage = ""
	}
	return true
}

var upgrading upgradeState

// updateMethod tells a container, the systemd service install.sh sets up, and
// everything else apart.
func updateMethod() string {
	if runtime.GOOS != "linux" {
		return UpdateManual
	}
	// Only the image runtimes: an LXC or nspawn guest sets $container too, and
	// install.sh inside one runs under systemd like anywhere else.
	switch os.Getenv("container") {
	case "docker", "podman":
		return UpdateDocker
	}
	for _, marker := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(marker); err == nil {
			return UpdateDocker
		}
	}
	if exe, err := os.Executable(); err == nil && exe == installedBinary && runsAsSystemdUnit() {
		if _, err := exec.LookPath("systemd-run"); err == nil {
			return UpdateSystemd
		}
	}
	return UpdateManual
}

// runsAsSystemdUnit reports whether this process lives in s-ui.service's
// cgroup, which is the one the restart below acts on.
func runsAsSystemdUnit() bool {
	f, err := os.Open("/proc/self/cgroup")
	if err != nil {
		return false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if strings.HasSuffix(scanner.Text(), "/"+systemdUnit) {
			return true
		}
	}
	return false
}

// releaseArch names the archive built for this binary, as release.yml does.
func releaseArch() (string, error) {
	switch runtime.GOARCH {
	case "amd64", "arm64", "386", "s390x":
		return runtime.GOARCH, nil
	case "arm":
		goarm := "7"
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				// Go 1.22 may append ",softfloat" or ",hardfloat".
				if s.Key == "GOARM" && s.Value != "" {
					goarm = s.Value[:1]
				}
			}
		}
		return "armv" + goarm, nil
	}
	return "", common.NewErrorf("no release is built for %s", runtime.GOARCH)
}

// Upgrade installs the latest release over this one and has systemd restart
// the panel on it. Only the transient unit can stop the panel and replace
// its files. A failed download or scheduling request leaves the install intact.
func (s *UpdateService) Upgrade() error {
	info := s.CheckUpdate()
	if info.Method != UpdateSystemd {
		return common.NewError("this installation cannot be updated from the panel")
	}
	if !info.HasUpdate {
		return common.NewError("already on the latest version")
	}
	if !releaseTagPattern.MatchString(info.tag) {
		return common.NewError("unexpected release tag: ", info.tag)
	}
	if !upgrading.begin() {
		return common.NewError("an update is already running")
	}
	defer upgrading.Unlock()
	return upgrading.upgradeTo(info.tag)
}

func (u *upgradeState) upgradeTo(tag string) error {
	arch, err := releaseArch()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	if exe != installedBinary {
		return common.NewError("unsupported install path: ", exe)
	}

	// Next to the binary, so the final rename stays on one filesystem.
	stage, err := os.MkdirTemp(filepath.Dir(exe), ".update-")
	if err != nil {
		return err
	}
	defer func() {
		if u.stage != stage {
			os.RemoveAll(stage)
		}
	}()

	archiveName := "s-ui-linux-" + arch + ".tar.gz"
	base := releaseDownloadURL + tag + "/"
	sums, err := downloadText(base + "SHA256SUMS")
	if err != nil {
		return common.NewError("unable to fetch checksums: ", err)
	}
	expected := checksumFor(sums, archiveName)
	if expected == "" {
		return common.NewError("no checksum published for ", archiveName)
	}
	archive := filepath.Join(stage, archiveName)
	actual, err := downloadFile(base+archiveName, archive)
	if err != nil {
		return common.NewError("unable to download ", archiveName, ": ", err)
	}
	if actual != expected {
		return common.NewError("checksum mismatch for ", archiveName)
	}
	logger.Info("downloaded and verified ", archiveName, " ", tag)

	if err := extractRelease(archive, stage); err != nil {
		return common.NewError("unable to extract ", archiveName, ": ", err)
	}
	newBin := filepath.Join(stage, "sui")
	if err := checkBinary(newBin, strings.TrimPrefix(tag, "v")); err != nil {
		return err
	}

	if err := scheduleRestart(stage, tag); err != nil {
		return err
	}
	u.stage = stage
	return nil
}

func downloadText(url string) (string, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", common.NewErrorf("unexpected status code %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(body), err
}

// downloadFile saves url to dst and returns its SHA-256.
func downloadFile(url, dst string) (string, error) {
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", common.NewErrorf("unexpected status code %d", resp.StatusCode)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(resp.Body, maxArchiveSize+1))
	if err != nil {
		return "", err
	}
	if n > maxArchiveSize {
		return "", common.NewError("archive is too large")
	}
	return hex.EncodeToString(h.Sum(nil)), f.Close()
}

// checksumFor finds name in a sha256sum listing, with or without the * a
// binary entry carries.
func checksumFor(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

// extractRelease takes the four files a release ships from its s-ui/
// directory and ignores everything else, so no entry name can reach a path
// outside dst.
func extractRelease(archive, dst string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	wanted := map[string]os.FileMode{"sui": 0755, "s-ui.sh": 0755, systemdUnit: 0644, "install.sh": 0755}
	found := make(map[string]bool)
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		dir, name := path.Split(strings.TrimPrefix(path.Clean(hdr.Name), "./"))
		mode, ok := wanted[name]
		if dir != "s-ui/" || !ok {
			continue
		}
		if hdr.Size <= 0 || hdr.Size > maxArchiveSize || found[name] {
			return common.NewError("invalid release entry: ", name)
		}
		out, err := os.OpenFile(filepath.Join(dst, name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(tr, maxArchiveSize))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		found[name] = true
	}
	for name := range wanted {
		if !found[name] {
			return common.NewError("no s-ui/", name, " in the archive")
		}
	}
	return nil
}

// checkBinary runs the new binary once, so one that cannot start on this host
// never replaces the one that can.
func checkBinary(bin, version string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-v").CombinedOutput()
	if err != nil {
		return common.NewError("the new binary does not run on this server: ", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] == "S-UI" && fields[1] == "Panel" && fields[2] == version {
			return nil
		}
	}
	return common.NewError("the new binary reports an unexpected version")
}

// Use the installer from this same verified archive. A transient unit survives
// stopping the panel and owns the staging directory once systemd accepts it.
func scheduleRestart(stage, tag string) error {
	installer := filepath.Join(stage, "install.sh")
	if err := exec.Command("/bin/bash", "-n", installer).Run(); err != nil {
		return common.NewError("invalid release installer: ", err)
	}
	args := []string{
		"--collect", "--unit", "s-ui-update-" + time.Now().Format("20060102150405"),
		"--description", "s-ui panel update",
	}
	if dbFolder := os.Getenv("SUI_DB_FOLDER"); dbFolder != "" {
		abs, err := filepath.Abs(dbFolder)
		if err != nil {
			return err
		}
		args = append(args, "--setenv", "SUI_DB_FOLDER="+abs)
	}
	args = append(args, "/bin/bash", installer, "--apply-upgrade", tag)
	out, err := exec.Command("systemd-run", args...).CombinedOutput()
	if err != nil {
		return common.NewError("unable to schedule the restart: ", err, " ", strings.TrimSpace(string(out)))
	}
	logger.Info("update scheduled, restarting the panel")
	return nil
}
