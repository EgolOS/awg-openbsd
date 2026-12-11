# awg-openbsd — build and install.
#
# The kernel and ifconfig are built by install.sh on OpenBSD; these targets
# cross-build the three shipped Go tools and keep the generated kernel patch in
# step with the sources. Everything here is POSIX sh and Go: the tree carries no
# Python, and no target needs anything beyond `sh`, `go` and `cc`.

SHELL ?= /bin/sh
GO    ?= go

.PHONY: install go-build go-fmt go-vet check-syntax check-patch check awgctl clean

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

check-syntax:
	@sh -n install.sh
	@sh -n generate-patch.sh
	@sh -n tools/gen-config.sh
	@sh -n tools/verify-release.sh
	@echo "shell syntax: OK"

check-patch:
	@sh generate-patch.sh --check
	@echo "generated patch: current"

# The Go half is checked when a toolchain is present and skipped with a message
# when it is not: this tree installs on hosts that have neither Go nor Python.
check:
	@if ! command -v $(GO) >/dev/null 2>&1; then \
	    echo "go: no toolchain ($(GO) not found) — skipping go-fmt and go-vet"; \
	else \
	    $(MAKE) --no-print-directory go-fmt go-vet; \
	fi
	@$(MAKE) --no-print-directory check-syntax check-patch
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
