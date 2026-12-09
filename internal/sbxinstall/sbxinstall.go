// Package sbxinstall installs Docker Sandboxes (sbx) from its latest stable
// GitHub release, for vibe --install-sbx. Each platform's release differs:
//
//   - Linux: a tarball holding sbx and an install.sh that copies it into
//     ~/.docker/sbx, which is patched before it runs (see PatchInstaller).
//   - macOS (Apple Silicon only): a tarball of Sbx.app and a bin/ of links
//     into it, a .dmg holding just Sbx.app, and a Homebrew cask of the .dmg.
//   - Windows (x64 only): an MSI installing for the user, and one
//     installing for every user.
//
// Like selfupdate, nothing here needs a GitHub login or GitHub's API.
package sbxinstall

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"vibe/internal/fscopy"
	"vibe/internal/selfupdate"

	"vibe/internal/pathresolve"
	"vibe/internal/proc"
)

// Releases is where sbx's releases live. A variable so tests can point it at
// a stand-in server.
var Releases = "https://github.com/docker/sbx-releases/releases"

// API is GitHub's REST API listing of sbx's releases, for when its feed
// doesn't reach back far enough (see selfupdate.PreviousTagAt). A variable
// so tests can point it at a stand-in server.
var API = "https://api.github.com/repos/docker/sbx-releases/releases"

// PreviousStableTag returns the tag of the newest stable release older than
// installed ("v0.54.0", or an RC of it), or "" when there is none.
func PreviousStableTag(installed string) (string, error) {
	return selfupdate.PreviousTagAt(Releases, API, installed)
}

// Installer is the install script inside the release tarball's folder.
const Installer = "install.sh"

// stableTag matches a release proper ("v0.46.0"), not an RC
// ("v0.47.0-rc2"), a nightly or a dev build.
var stableTag = regexp.MustCompile(`^v?\d+\.\d+\.\d+$`)

// Stable reports whether tag names a stable release.
func Stable(tag string) bool {
	return stableTag.MatchString(tag)
}

// LatestStableTag returns the latest stable release's tag. GitHub's latest
// release is never one marked as a prerelease, which every sbx RC, nightly
// and dev build is; the tag is checked too, so one marked wrongly is refused
// rather than installed.
func LatestStableTag() (string, error) {
	tag, err := selfupdate.LatestTagAt(Releases)
	if err != nil {
		return "", err
	}
	if !Stable(tag) {
		return "", fmt.Errorf("the latest sbx release, %s, isn't a stable release (vX.Y.Z) — not installing it; see %s", tag, Releases)
	}
	return tag, nil
}

// The macOS and Windows release assets.
const (
	DarwinTarball     = "DockerSandboxes-darwin.tar.gz"
	DarwinDMG         = "DockerSandboxes-darwin.dmg"
	WindowsMSI        = "DockerSandboxes.msi"        // for the user, in %LOCALAPPDATA%
	WindowsMachineMSI = "DockerSandboxesMachine.msi" // for every user, in Program Files
)

// BrewCask is Docker's Homebrew cask of sbx's .dmg.
const BrewCask = "docker/tap/sbx"

// Supported reports whether sbx's releases have a build vibe can install for
// an OS and architecture: macOS's are Apple Silicon only, and Windows' x64
// only.
func Supported(goos, goarch string) bool {
	switch goos {
	case "linux":
		return goarch == "amd64" || goarch == "arm64"
	case "darwin":
		return goarch == "arm64"
	case "windows":
		return goarch == "amd64"
	}
	return false
}

// MinMacOS is the oldest macOS sbx runs on: 14, Sonoma — what Docker's
// cask requires.
const MinMacOS = 14

// SupportedMacOS reports whether a macOS version, as sw_vers
// -productVersion prints it ("14.5"), is new enough for sbx. One that can't
// be read is given the benefit of the doubt.
func SupportedMacOS(version string) bool {
	major, err := strconv.Atoi(strings.SplitN(strings.TrimSpace(version), ".", 2)[0])
	return err != nil || major >= MinMacOS
}

// AssetName is the Linux release tarball for an architecture:
// DockerSandboxes-linux-amd64.tar.gz or DockerSandboxes-linux-arm64.tar.gz.
func AssetName(goarch string) string {
	return "DockerSandboxes-linux-" + goarch + ".tar.gz"
}

// Download fetches tag's asset into dir, returning the downloaded file's
// path. sbx's releases publish no checksums file, so there's nothing to
// check it against beyond it coming over HTTPS from GitHub.
func Download(tag, asset, dir string) (string, error) {
	dest := filepath.Join(dir, asset)
	if err := selfupdate.Fetch(Releases+"/download/"+tag+"/"+asset, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// Untar unpacks a .tar.gz into dir, keeping file modes, and returns the one
// top-level folder it holds (docker-sbx).
func Untar(tarGz, dir string) (string, error) {
	tops, err := Unpack(tarGz, dir)
	if err != nil {
		return "", err
	}
	if len(tops) != 1 {
		return "", fmt.Errorf("%s holds more than one top-level entry (%s)", tarGz, strings.Join(tops, ", "))
	}
	return filepath.Join(dir, tops[0]), nil
}

// Unpack unpacks a .tar.gz into dir, keeping file modes and symbolic links,
// and returns the names of the entries at its top level, in the order they
// first appear. Nothing in it may land outside dir: not a "../" in a name,
// nor a link pointing out.
func Unpack(tarGz, dir string) ([]string, error) {
	f, err := os.Open(tarGz)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", tarGz, err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var tops []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", tarGz, err)
		}
		name := filepath.FromSlash(strings.TrimPrefix(h.Name, "./"))
		if name == "" || name == "." {
			continue
		}
		target := filepath.Join(dir, name)
		if !pathresolve.Within(dir, target) {
			return nil, fmt.Errorf("%s: entry %q would land outside %s", tarGz, h.Name, dir)
		}
		if top := strings.SplitN(filepath.ToSlash(name), "/", 2)[0]; !slices.Contains(tops, top) {
			tops = append(tops, top)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
		case tar.TypeReg:
			if err := fscopy.WriteFrom(tr, target, os.FileMode(h.Mode).Perm()); err != nil {
				return nil, err
			}
		case tar.TypeSymlink:
			if rooted(h.Linkname) || !pathresolve.Within(dir, filepath.Join(filepath.Dir(target), filepath.FromSlash(h.Linkname))) {
				return nil, fmt.Errorf("%s: link %q points outside %s", tarGz, h.Name, dir)
			}
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return nil, err
			}
			if err := os.Symlink(h.Linkname, target); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%s: entry %q isn't a file, folder or link", tarGz, h.Name)
		}
	}
	if len(tops) == 0 {
		return nil, errors.New(tarGz + " is empty")
	}
	return tops, nil
}

// rooted reports whether a link's target leaves its folder's tree outright:
// absolute, or, on Windows, starting at a drive's root (\x) or naming a
// drive (C:x), neither of which filepath.IsAbs counts.
func rooted(link string) bool {
	return filepath.IsAbs(link) || filepath.VolumeName(link) != "" || strings.HasPrefix(filepath.ToSlash(link), "/")
}

// Replace moves each of names from the folder from into the folder to,
// replacing whatever to already has by that name. Each one is swapped in
// with renames, so from must be on the same filesystem as to; an entry that
// can't be moved in is put back as it was.
func Replace(from, to string, names []string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		src, dst := filepath.Join(from, name), filepath.Join(to, name)
		old := ""
		if _, err := os.Lstat(dst); err == nil {
			old = dst + ".vibe-old"
			if err := os.RemoveAll(old); err != nil {
				return err
			}
			if err := os.Rename(dst, old); err != nil {
				return err
			}
		}
		if err := os.Rename(src, dst); err != nil {
			if old != "" {
				os.Rename(old, dst)
			}
			return err
		}
		if old != "" {
			if err := os.RemoveAll(old); err != nil {
				return err
			}
		}
	}
	return nil
}

// Link makes link a symbolic link to target, replacing whatever link was.
func Link(target, link string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Symlink(target, link)
}

// MSIOutcome reads msiexec's exit code: whether the install went through,
// whether Windows needs a restart to finish it, and, when it didn't go
// through, why.
func MSIOutcome(code int) (ok, restart bool, why string) {
	switch code {
	case 0:
		return true, false, ""
	case 3010:
		return true, true, ""
	case 1641:
		return true, true, "" // and Windows is restarting now
	case 1602:
		return false, false, "the install was cancelled"
	case 1618:
		return false, false, "another install is already running — wait for it to finish, then try again"
	case 1625, 1925:
		return false, false, "Windows didn't allow the install — it needs an administrator"
	case 1638:
		return false, false, "another version of Docker Sandboxes is already installed"
	case 1603:
		return false, false, "the installer stopped with a fatal error (Windows Installer's code 1603)"
	}
	return false, false, fmt.Sprintf("msiexec exited with code %d", code)
}

// apparmorStep matches the installer's two lines that need root: copying
// the AppArmor profile into /etc/apparmor.d, and loading it.
var apparmorStep = regexp.MustCompile(`(?m)^([ \t]*)((?:install[ \t].*\$\{apparmor_dir\}|apparmor_parser[ \t]).*)$`)

// writeGuard is the test newer installers make before their AppArmor steps:
// they only go on when the user can already write to /etc/apparmor.d, which
// an ordinary user can't, so the profile is skipped with a note.
var writeGuard = regexp.MustCompile(`(if \[ -w "\$\{apparmor_dir\}" \])(; then)`)

// PatchInstaller makes sbx's install.sh run its AppArmor steps with sudo.
// Run as the user, the script can't write to /etc/apparmor.d; run whole
// under sudo, it installs sbx into root's home instead of the user's. So
// only those steps are elevated, and where the script skips them unless it
// can already write there, that test also passes once sudo is available.
//
// A script that mentions AppArmor but has none of the lines this knows how
// to patch has changed shape since this was written, and is refused rather
// than run as-is.
func PatchInstaller(script string) (string, error) {
	if apparmorStep.MatchString(script) {
		script = apparmorStep.ReplaceAllString(script, "${1}sudo ${2}")
		return writeGuard.ReplaceAllString(script, "${1} || sudo -v${2}"), nil
	}
	if strings.Contains(script, "apparmor") && !strings.Contains(script, "sudo apparmor_parser") {
		return "", errors.New("sbx's " + Installer + " has changed: can't find its AppArmor steps to run them with sudo")
	}
	return script, nil
}

// Paths the installer checks before its AppArmor steps. Variables so tests
// can stand in for them.
var (
	apparmorFS  = "/sys/kernel/security/apparmor"
	apparmorDir = "/etc/apparmor.d"
)

// NeedsSudo reports whether the installer in bundle will run its AppArmor
// steps — and so ask for a password — mirroring the script's own check:
// the profile is bundled, AppArmor is active, and apparmor_parser is there.
func NeedsSudo(bundle string) bool {
	if _, err := os.Stat(filepath.Join(bundle, "apparmor-profile")); err != nil {
		return false
	}
	for _, dir := range []string{apparmorFS, apparmorDir} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return false
		}
	}
	_, err := exec.LookPath("apparmor_parser")
	return err == nil
}

// Prefix is where the installer puts sbx for a user: <home>/.docker/sbx,
// with the binary in its bin folder.
func Prefix(home string) string {
	return filepath.Join(home, ".docker", "sbx")
}

// Version runs sbx at path with "version", and returns the version it
// reports ("v0.46.0").
func Version(path string) (string, error) {
	out, err := proc.Command(path, "version").Output()
	if err != nil {
		return "", err
	}
	return ParseVersion(string(out))
}

// versionWord matches a version as sbx prints it: "v0.46.0", "v0.47.0-rc2".
var versionWord = regexp.MustCompile(`^v?\d+\.\d+\.\d+(?:[-+]\S*)?$`)

// ParseVersion reads the version from sbx version's output — "sbx version
// v0.48.0 <commit>", or before v0.48.0 "sbx version: v0.46.0 <commit>" — as
// the first word shaped like a version. Output with none is an error rather
// than a version, which would compare as older than any release and so be
// offered an upgrade forever.
func ParseVersion(out string) (string, error) {
	for _, word := range strings.Fields(out) {
		if versionWord.MatchString(word) {
			return word, nil
		}
	}
	return "", fmt.Errorf("can't find a version in its output %q", strings.TrimSpace(out))
}
