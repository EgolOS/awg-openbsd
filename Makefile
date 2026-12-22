# awg-openbsd — build and install.
#
# The kernel and ifconfig are built by install.sh on OpenBSD; these targets
# cross-build the three shipped Go tools and check the generated kernel patch,
# the shipped shell scripts and MANIFEST.sha256. Everything here is POSIX sh
# and Go: the tree carries no Python, and no target needs anything beyond
# `sh`, `sha256sum`/`sha256` and `go`. The target host has no Go toolchain,
# but `make check` is a build-host gate and fails closed when Go is missing.

SHELL ?= /bin/sh
GO    ?= go

.PHONY: install go-build go-fmt go-test go-vet check-go check-syntax check-patch check-manifest check awgctl clean

install:
	@sh install.sh $(AWG_INSTALL_MODE)

AWG_INSTALL_MODE ?= --all

# The target host has no Go toolchain: the binaries must be built on a build
# host and travel with the tree (install.sh refuses a tree whose build/ is
# empty).
GOOS_TARGET   ?= openbsd
GOARCH_TARGET ?= amd64
GO_BUILD_FLAGS = -trimpath -buildvcs=false -ldflags='-s -w -buildid='

go-build:
	@mkdir -p build
	@for t in awg-quick awg-setup awg-config-gen; do \
		CGO_ENABLED=0 GOOS=$(GOOS_TARGET) GOARCH=$(GOARCH_TARGET) \
		$(GO) build $(GO_BUILD_FLAGS) -o build/$$t ./cmd/$$t || exit 1; \
	done; \
	echo "go: built awg-quick awg-setup awg-config-gen for $(GOOS_TARGET)/$(GOARCH_TARGET)"

go-fmt:
	@files=$$(find cmd internal -name '*.go' 2>/dev/null); \
	if [ -n "$$files" ]; then \
	    unformatted=$$(gofmt -l $$files); \
	    if [ -n "$$unformatted" ]; then echo "gofmt needed: $$unformatted" >&2; exit 1; fi; \
	fi
	@echo "go: gofmt clean"

go-vet:
	@$(GO) vet ./... && $(GO) build ./... && echo "go: vet+build OK"

go-test:
	@$(GO) test ./... && echo "go: test OK"

# `make check` is a build-host gate: without Go it fails rather than reporting
# OK, because the Go tools are what install.sh ships.
check-go:
	@if ! command -v $(GO) >/dev/null 2>&1; then \
	    echo "go: no toolchain ($(GO) not found); install Go to run make check" >&2; \
	    exit 1; \
	fi
	@$(MAKE) --no-print-directory go-fmt go-vet go-test

check-syntax:
	@for f in install.sh generate-patch.sh tools/gen-config.sh \
	    tools/verify-release.sh tools/verify-release-archive.sh; do \
	    if [ -f "$$f" ]; then sh -n "$$f" || exit 1; fi; \
	done
	@echo "shell syntax: OK"

check-patch:
	@sh generate-patch.sh --check
	@echo "generated patch: current"

# MANIFEST.sha256 describes every file the public tree carries. Linux ships
# sha256sum; OpenBSD ships sha256. Fail closed when neither is available.
check-manifest:
	@if command -v sha256sum >/dev/null 2>&1; then \
	    sha256sum -c MANIFEST.sha256 || exit 1; \
	elif command -v sha256 >/dev/null 2>&1; then \
	    sha256 -C MANIFEST.sha256 || exit 1; \
	else \
	    echo "manifest: neither sha256sum nor sha256 is available" >&2; \
	    exit 1; \
	fi
	@echo "manifest: OK"

check:
	@$(MAKE) --no-print-directory check-go check-syntax check-patch check-manifest
	@echo "repository checks: OK"

# Standalone management tool. Built with the host C toolchain; on OpenBSD this
# uses bsd.prog.mk, elsewhere a plain cc invocation of the same source.
awgctl:
	@if [ -f /usr/share/mk/bsd.prog.mk ]; then \
		$(MAKE) -C sbin/awgctl; \
	else \
		$(CC) $(CFLAGS) -DAWGCTL_LINUX -Isrc -Isbin/awgctl -o awgctl sbin/awgctl/awgctl.c -lutil; \
	fi

clean:
	@rm -rf sbin/awgctl/obj build awgctl
