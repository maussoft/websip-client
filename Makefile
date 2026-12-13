# Ubuntu 24.04 and its derivatives dropped webkit2gtk-4.0; distributions older
# than that have not grown 4.1. Wails picks between the two with a build tag,
# so ask pkg-config which one is actually installed rather than guessing.
UNAME := $(shell uname -s)
ifeq ($(UNAME),Linux)
  TAGS := $(shell pkg-config --exists webkit2gtk-4.0 || echo "-tags webkit2_41")
endif

.PHONY: build windows deb msi dev clean deps

# The wails cli is installed with `go install`, and $GOPATH/bin is not always on
# the PATH.
WAILS ?= $(or $(shell command -v wails 2>/dev/null),$(shell go env GOPATH)/bin/wails)
VERSION := $(shell sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)

build:
	$(WAILS) build $(TAGS) -trimpath

# Cross-compiles from Linux, Wails' Windows backend being pure Go. The tags are
# for the bindings, which Wails generates with a native build first.
windows:
	$(WAILS) build -platform windows/amd64 $(TAGS) -trimpath

# A Debian package of the Linux build, for this machine's architecture.
deb: build
	packaging/debian/build.sh $(VERSION)

# Code signing of the Windows exe and MSI with SIGN=1, which scripts/release.sh
# sets: ssctl (github.com/mevdschee/simplysign-go) with the Certum certificate
# of Maussoft B.V., whose key stays in the Certum cloud. Run "ssctl login"
# first, with a token from the SimplySign mobile app.
SIGN  ?=
SSCTL ?= ssctl
sign = $(if $(SIGN),$(SSCTL) sign --name websip-client --url https://github.com/maussoft/websip-client $(1),@echo "not signed (no SIGN=1): $(1)")

# A per-user installer, without admin rights. Needs wixl and msitools.
#
# wixl removes the old version outside the installation transaction, so a failed
# upgrade would leave nothing. RemoveExistingProducts moves to just after
# InstallInitialize (1500), so that it rolls back to the old version.
EXE := build/bin/websip-client.exe
SEQ := build/bin/InstallExecuteSequence.idt
MSI := dist/websip-client_$(VERSION)_amd64.msi
msi: windows
	@mkdir -p dist
	@# The exe is signed before it goes into the MSI, and the MSI last.
	$(call sign,$(EXE))
	wixl -a x64 -D Version=$(VERSION) -D FileVersion=$(VERSION).0 \
		-D ExePath=$(EXE) -D IconPath=build/windows/icon.ico \
		-o $(MSI) installer/websip-client.wxs
	msiinfo export $(MSI) InstallExecuteSequence > $(SEQ)
	sed -i 's/^\(RemoveExistingProducts\t[^\t]*\t\)[0-9]*/\11501/' $(SEQ)
	grep -q '^RemoveExistingProducts.*1501' $(SEQ)
	msibuild $(MSI) -i $(SEQ)
	@# The exe must be versioned in the File table, see installer/websip-client.wxs
	msiinfo export $(MSI) File | grep -qF '$(VERSION).0'
	$(call sign,$(MSI))

# Live reload while working on the loading page. The site itself is remote and
# is unaffected by this.
dev:
	$(WAILS) dev $(TAGS)

clean:
	rm -rf build/bin

# The build dependencies on a Debian or Ubuntu machine.
deps:
	sudo apt-get install -y build-essential pkg-config libgtk-3-dev \
		$(shell pkg-config --exists webkit2gtk-4.0 && echo libwebkit2gtk-4.0-dev || echo libwebkit2gtk-4.1-dev)
