# Ubuntu 24.04 and its derivatives dropped webkit2gtk-4.0; distributions older
# than that have not grown 4.1. Wails picks between the two with a build tag,
# so ask pkg-config which one is actually installed rather than guessing.
UNAME := $(shell uname -s)
ifeq ($(UNAME),Linux)
  TAGS := $(shell pkg-config --exists webkit2gtk-4.0 || echo "-tags webkit2_41")
endif

.PHONY: build dev clean deps

build:
	wails build $(TAGS) -trimpath

# Live reload while working on the loading page. The site itself is remote and
# is unaffected by this.
dev:
	wails dev $(TAGS)

clean:
	rm -rf build/bin

# The build dependencies on a Debian or Ubuntu machine.
deps:
	sudo apt-get install -y build-essential pkg-config libgtk-3-dev \
		$(shell pkg-config --exists webkit2gtk-4.0 && echo libwebkit2gtk-4.0-dev || echo libwebkit2gtk-4.1-dev)
