#!/usr/bin/env bash
# vibe — build, test and tidy the CLI, for machines without make.
# Mirrors the Makefile: ./make.sh [build|test|vet|fmt-check|check|clean|dist|dist-linux|dist-windows|dist-macos|help]... (default: build)
#
# The binary resolves its bundle (defaults/, profiles/, config.yaml,
# settings.yaml) relative to its own location, so it is built into the repo
# root and must stay there. Put it on $PATH with a symlink, never a copy.
#
# GO, GOFMT and BINARY can be overridden from the environment, as with make.
#
# dist packages a release zip in dist/: the binary plus the bundle it needs
# beside it, under one top-level folder. It builds for GOOS/GOARCH when those
# are set (cross-compiling, with cgo off), else for this machine. BUILD, when
# set, is the CI build number: it becomes the version's third part, in the
# name and in the binary (vibe --version). DIST_LABEL, when set, goes into
# the name too: vibe-<version>[.<build>][-<label>]-<os>-<arch>.
# The zip is made with zip(1) so the binary keeps its executable bit.

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")"

GO="${GO:-go}"
GOFMT="${GOFMT:-gofmt}"
BINARY="${BINARY:-vibe}"
PKG="./src/vibe"

# When this build ran, for vibe --version: Go doesn't record it itself.
build_date() { date -u +%Y-%m-%dT%H:%M:%SZ; }

# build only when a source is newer than the binary, as make would.
target_build() {
  if [[ -f "$BINARY" ]] && [[ -z "$(find . \( -name '*.go' -o -name go.mod -o -name go.sum -o -name VERSION \) \
      -not -path './.git/*' -newer "$BINARY" -print -quit)" ]]; then
    echo "'$BINARY' is up to date."
    return
  fi
  echo "$GO build -o $BINARY $PKG"
  "$GO" build -ldflags "-X vibe.BuildDate=$(build_date)" -o "$BINARY" "$PKG"
}

target_test() {
  echo "$GO test ./..."
  "$GO" test ./...
}

# What the page's tests need, which they fail without: jsdom (from the lockfile) and the Firefox that the Playwright pinned in
# package.json runs. Quick when both are there. Node (22.22 or later) is not installed by this.
target_test_deps() {
  echo "cd internal/companion/uitest && npm ci && npx playwright install firefox"
  (cd internal/companion/uitest && npm ci && npx playwright install firefox)
}

target_vet() {
  echo "$GO vet ./..."
  "$GO" vet ./...
}

# Changes nothing: it lists the files gofmt would change, and fails if there are any. It covers the Go
# files CI would see: tmp/ is git-ignored scratch.
target_fmt_check() {
  echo "$GOFMT -l ."
  local unformatted
  unformatted="$(find . -name '*.go' -not -path './.git/*' -not -path './tmp/*' -print0 | xargs -0 "$GOFMT" -l)"
  if [[ -n "$unformatted" ]]; then
    echo "gofmt would change these files (gofmt -w <file> formats one):" >&2
    echo "$unformatted" >&2
    return 1
  fi
}

target_check() {
  target_fmt_check
  target_vet
  target_test
}

# The files the binary reads from beside itself (see pathresolve.BundleRoot),
# plus what a person unpacking the zip wants to read.
BUNDLE=(config.yaml settings.yaml defaults profiles library readme.md VERSION)

target_dist() {
  local goos goarch os_name version name exe stage
  goos="${GOOS:-$("$GO" env GOOS)}"
  goarch="${GOARCH:-$("$GO" env GOARCH)}"
  os_name="$goos"
  [[ "$goos" == darwin ]] && os_name=macos
  version="$(tr -d '[:space:]' <VERSION)${BUILD:+.$BUILD}"
  name="vibe-$version${DIST_LABEL:+-$DIST_LABEL}-$os_name-$goarch"
  exe=vibe
  [[ "$goos" == windows ]] && exe=vibe.exe
  stage="dist/$name"

  rm -rf "$stage" "$stage.zip"
  mkdir -p "$stage"
  echo "GOOS=$goos GOARCH=$goarch $GO build -o $stage/$exe $PKG"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" "$GO" build -trimpath \
    -ldflags "-X vibe.Build=${BUILD:-} -X vibe.BuildDate=$(build_date)" -o "$stage/$exe" "$PKG"
  cp -R "${BUNDLE[@]}" "$stage/"
  (cd dist && zip -qrX "$name.zip" "$name")
  rm -rf "$stage"
  echo "dist/$name.zip"
}

# dist-linux, dist-windows and dist-macos are dist for one platform, for the common machine of its kind (macOS: Apple silicon), or
# for GOARCH when it is set.
target_dist_linux() { GOOS=linux GOARCH="${GOARCH:-amd64}" target_dist; }
target_dist_windows() { GOOS=windows GOARCH="${GOARCH:-amd64}" target_dist; }
target_dist_macos() { GOOS=darwin GOARCH="${GOARCH:-arm64}" target_dist; }

target_clean() {
  echo "rm -f $BINARY"
  rm -f "$BINARY"
  echo "rm -rf dist"
  rm -rf dist
}

# TARGETS are what ./make.sh can do, with what help says of each: the
# Makefile's targets and words.
TARGETS=(
  "build:build the vibe binary"
  "test:run tests"
  "test-deps:install what the page's tests need: jsdom, and the Firefox for the pinned Playwright"
  "vet:run go vet"
  "fmt-check:check formatting (gofmt), changing nothing: fails if a file would change"
  "check:run the formatting check, vet and tests"
  "dist:build a release zip file in dist/"
  "dist-linux:build a release zip for Linux in dist/ (amd64, or GOARCH)"
  "dist-windows:build a release zip for Windows in dist/ (amd64, or GOARCH)"
  "dist-macos:build a release zip for macOS in dist/ (arm64: Apple silicon, or GOARCH)"
  "clean:remove vibe binary and dist/ folder"
  "help:this help"
)

target_help() {
  local cyan="" plain="" entry
  if [[ -t 1 && -z "${NO_COLOR:-}" ]]; then
    cyan=$'\033[36m' plain=$'\033[0m'
  fi
  for entry in "${TARGETS[@]}"; do
    printf "%s%-20s%s %s\n" "$cyan" "${entry%%:*}" "$plain" "${entry#*:}"
  done
}

[[ $# -eq 0 ]] && set -- build

for target in "$@"; do
  known=false
  for entry in "${TARGETS[@]}"; do
    [[ "${entry%%:*}" == "$target" ]] && known=true
  done
  if ! $known; then
    names=$(printf '%s\n' "${TARGETS[@]%%:*}" | paste -sd, - | sed 's/,/, /g')
    echo "make.sh: no such target '$target' ($names)" >&2
    exit 2
  fi
  "target_${target//-/_}"
done
