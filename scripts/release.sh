#!/bin/bash
set -e

# Publish a new release: bump the version, build the binaries this machine can
# build, and attach them to a github release.
#
# usage: scripts/release.sh [major|minor|build|X.Y.Z] [--dry-run]
#
# The version comes from the latest git tag, or from wails.json when there are
# no tags yet, and is written back into wails.json before the build so that the
# Windows binary and its installer carry the version they were released under.
#
# What this machine can build, and what it cannot:
#
#   linux/amd64   native, and only against the webkit2gtk this machine has.
#                 The 4.0 and 4.1 series are different sonames, so the archive
#                 is named for the one it was built against and a machine with
#                 the other one cannot run it.
#                 The .deb asks for the one it was built against.
#   windows/amd64 cross-compiled, binary and MSI both. Wails' windows backend is
#                 pure Go, so no C toolchain is involved. Both are signed with
#                 the Certum certificate of Maussoft B.V., so run "ssctl login"
#                 first, with a token from the SimplySign mobile app.
#   darwin        not at all. Wails refuses to cross-compile it and the webview
#                 code is Objective-C against the macOS SDK.
#
# Needs: sudo apt install dpkg-dev wixl msitools zip
#        go install github.com/mevdschee/simplysign-go/cmd/ssctl@latest
#
# So a release cut here carries Linux and Windows. The github workflow builds
# all four on a tag and keeps them as workflow artifacts; a macOS build has to
# be uploaded from a Mac, or pulled from that run.

# Run from the root of the repository, whatever the current directory is
cd "$(dirname "$0")/.."

step=build
dryRun=0
for arg in "$@"; do
  case $arg in
    major|minor|build) step=$arg ;;
    [0-9]*.[0-9]*.[0-9]*) step=$arg ;;
    --dry-run) dryRun=1 ;;
    -h|--help)
      grep '^#' "$0" | sed '1d;s/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "usage: $0 [major|minor|build|X.Y.Z] [--dry-run]"
      exit 1
      ;;
  esac
done

run() {
  if [ "$dryRun" = "1" ]; then
    printf 'would run:'; printf ' %q' "$@"; printf '\n'
  else
    "$@"
  fi
}

# The wails cli is installed with `go install` and $GOPATH/bin is not always on
# the PATH, so find it rather than making that the caller's problem.
wails=$(command -v wails || true)
if [ -z "$wails" ]; then
  wails="$(go env GOPATH)/bin/wails"
fi
if [ ! -x "$wails" ]; then
  echo "wails not found, install it with:"
  echo "  go install github.com/wailsapp/wails/v2/cmd/wails@v2.15.0"
  exit 1
fi

command -v gh >/dev/null || { echo "gh not found, install the github cli"; exit 1; }
gh auth status >/dev/null 2>&1 || { echo "gh is not logged in, run 'gh auth login'"; exit 1; }

for tool in dpkg-deb dpkg-shlibdeps wixl msibuild zip ssctl; do
  command -v $tool >/dev/null || { echo "$tool not found, see the top of this script"; exit 1; }
done
# Nothing is released unsigned. A dry run does not sign, so it only warns.
if ! ssctl info >/dev/null 2>&1; then
  echo "ssctl is not logged in, run 'ssctl login'"
  [ "$dryRun" = "1" ] || exit 1
fi

# Releases are cut from main, from a clean tree, so that the binaries that are
# attached to the release are built from the commit that is tagged
branch=$(git rev-parse --abbrev-ref HEAD)
if [ "$branch" != "main" ]; then
  echo "on branch '$branch', a release is made from 'main'"
  exit 1
fi
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  echo "there are uncommitted changes"
  git status --short
  exit 1
fi

# Get new tags from remote
git fetch --tags --quiet
# Get latest tag name, falling back to the version wails.json carries when this
# is the first release
latestTag=$(git tag --list 'v*' --sort=-v:refname | head -1)
if [ -z "$latestTag" ]; then
  latestTag="v$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)"
  echo "no tags yet, starting from wails.json at $latestTag"
fi
# Parse v1.2.3 into array
version=(${latestTag//./ })
version[0]=${version[0]/v/}
# Calculate new version
case $step in
  major)
    version[0]=$((version[0]+1))
    version[1]=0
    version[2]=0
    ;;
  minor)
    version[1]=$((version[1]+1))
    version[2]=0
    ;;
  build)
    version[2]=$((version[2]+1))
    ;;
  *) # an explicit X.Y.Z, which is how the first release is cut
    version=(${step//./ })
    ;;
esac
# Construct new tag
newVersion=${version[0]}.${version[1]}.${version[2]}
newTag=v$newVersion

if git rev-parse -q --verify "refs/tags/$newTag" >/dev/null; then
  echo "tag $newTag already exists"
  exit 1
fi

# The two webkit series are different sonames and no binary loads on both, so
# ask which one is installed rather than guessing, and say so in the filename
if pkg-config --exists webkit2gtk-4.0; then
  webkit=4.0
else
  webkit=4.1
fi

echo "releasing $latestTag -> $newTag (linux webkit$webkit, windows amd64)"

# ---------------------------------------------------------------------------
# Build
# ---------------------------------------------------------------------------

# The version is compiled in, so it has to be written before the build and
# committed after it
run sed -i "s/\"productVersion\": \"[^\"]*\"/\"productVersion\": \"$newVersion\"/" wails.json

dist=dist
run rm -rf "$dist" build/bin
run mkdir -p "$dist"

# Both put their package in dist. The exe is signed in place before it goes into
# the MSI, so the zip below has the signed one too.
run make deb msi SIGN=1 WAILS="$wails"

# ---------------------------------------------------------------------------
# Package
# ---------------------------------------------------------------------------

name=websip-client
linuxArchive="$name-$newVersion-linux-amd64-webkit$webkit.tar.gz"
windowsArchive="$name-$newVersion-windows-amd64.zip"
windowsInstaller="${name}_${newVersion}_amd64.msi"
debianPackage="${name}_${newVersion}_$(dpkg --print-architecture).deb"

run tar -C build/bin -czf "$dist/$linuxArchive" "$name"
run zip -q -j "$dist/$windowsArchive" "build/bin/$name.exe"

if [ "$dryRun" != "1" ]; then
  (cd "$dist" && sha256sum "$linuxArchive" "$debianPackage" "$windowsArchive" "$windowsInstaller" | sort > SHA256SUMS)
  (cd "$dist" && sha256sum -c --quiet SHA256SUMS)
  echo "checksums verified"
  ls -la "$dist"
fi

# ---------------------------------------------------------------------------
# Commit, tag, publish
# ---------------------------------------------------------------------------

# There is nothing to commit when the version did not change
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
  run git commit -am "release $newTag"
fi
run git tag -a "$newTag" -m "$newTag"
run git push origin main "$newTag"

run gh release create "$newTag" \
  "$dist/$linuxArchive" \
  "$dist/$debianPackage" \
  "$dist/$windowsArchive" \
  "$dist/$windowsInstaller" \
  "$dist/SHA256SUMS" \
  --title "$name $newVersion" \
  --generate-notes

if [ "$dryRun" != "1" ]; then
  echo
  gh release view "$newTag" --json url --jq .url
fi
