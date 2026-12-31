# awg-openbsd — build and install.
#
# The kernel and ifconfig are built by install.sh on OpenBSD; these targets
# cross-build the three shipped Go tools and check the generated kernel patch,
# the shipped shell scripts and MANIFEST.sha256. Everything here is POSIX sh
# and Go: the tree carries no Python. The build and check targets need only
# `sh`, `sha256sum`/`sha256` and `go`; `check-manifest-coverage` additionally
# needs `git`, `awk`, `sort`, `cmp` and `mktemp` where it runs. The target host
# has no Go toolchain, but `make check` is a build-host gate and fails closed
# when Go is missing.

SHELL ?= /bin/sh
GO    ?= go

.PHONY: install go-build go-fmt go-test go-vet check-go check-syntax check-patch check-manifest check-manifest-coverage check awgctl clean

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

# MANIFEST.sha256 lists SHA256 of regular source files; it excludes itself and
# the src/net symlink. Linux ships sha256sum; OpenBSD ships sha256.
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

# check-manifest-coverage verifies MANIFEST.sha256 covers exactly the regular
# source files (excludes MANIFEST.sha256 and src/net symlink). Requires a git
# checkout in the current directory (including a linked worktree, where .git
# is a file); in a plain export dir it prints a NOTICE and succeeds so CI can
# gate it.
# POSIX sh: uses mktemp files (cleaned via trap) instead of bash process substitution.
# Manifest side strips leading '*' (archive-style from sha256sum -b) and './'.
check-manifest-coverage:
	@if ! git rev-parse --git-dir >/dev/null 2>&1; then \
	    echo "NOTICE: check-manifest-coverage skipped (.git not present in current directory; plain export dir)"; \
	    exit 0; \
	fi; \
	tracked_file=$$(mktemp "$${TMPDIR:-/tmp}/awg-manifest.XXXXXX") || exit 1; \
	manifest_file=$$(mktemp "$${TMPDIR:-/tmp}/awg-manifest.XXXXXX") || { rm -f "$$tracked_file"; exit 1; }; \
	trap 'rm -f "$$tracked_file" "$$manifest_file"' EXIT INT TERM HUP; \
	git ls-files | grep -v '^MANIFEST\.sha256$$' | grep -v '^src/net$$' | sort > "$$tracked_file"; \
	awk '{q=$$2; sub(/^\*/,"",q); sub(/^\.\//,"",q); print q}' MANIFEST.sha256 | sort > "$$manifest_file"; \
	if cmp -s "$$tracked_file" "$$manifest_file"; then \
	    echo "manifest coverage: OK"; \
	    exit 0; \
	fi; \
	echo "manifest coverage: MISMATCH" >&2; \
	echo "--- tracked (git ls-files, excl. MANIFEST.sha256, src/net) ---" >&2; \
	cat "$$tracked_file" >&2; \
	echo "--- manifest (MANIFEST.sha256 column 2, normalized) ---" >&2; \
	cat "$$manifest_file" >&2; \
	echo "--- missing from manifest ---" >&2; \
	comm -23 "$$tracked_file" "$$manifest_file" >&2; \
	echo "--- extra in manifest ---" >&2; \
	comm -13 "$$tracked_file" "$$manifest_file" >&2; \
	exit 1

check:
	@$(MAKE) --no-print-directory check-go check-syntax check-patch check-manifest check-manifest-coverage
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
