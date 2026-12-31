// SPDX-License-Identifier: ISC

package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestPublicTrustedGeneratorOverride pins the AWG_CONFIG_GEN trust rule: root
// refuses an override that another account could have provided or replaced
// (non-root-owned file, symlink, missing path, world-writable directory), while
// a non-root caller keeps the documented override.
func TestPublicTrustedGeneratorOverride(t *testing.T) {
	old := geteuid
	t.Cleanup(func() { geteuid = old })

	dir := t.TempDir()
	gen := filepath.Join(dir, "awg-config-gen")
	if err := os.WriteFile(gen, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link-config-gen")
	if err := os.Symlink(gen, link); err != nil {
		t.Fatal(err)
	}
	worldDir := filepath.Join(dir, "world")
	if err := os.Mkdir(worldDir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(worldDir, 0o777); err != nil {
		t.Fatal(err)
	}
	worldGen := filepath.Join(worldDir, "awg-config-gen")
	if err := os.WriteFile(worldGen, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	geteuid = func() int { return 0 }
	for _, tc := range []struct {
		name string
		path string
	}{
		{"non-root-owned file", gen},
		{"symlink", link},
		{"missing path", filepath.Join(dir, "missing")},
		{"path in world-writable directory", worldGen},
	} {
		t.Run("root refuses "+tc.name, func(t *testing.T) {
			if trustedGeneratorOverride(tc.path) {
				t.Errorf("trustedGeneratorOverride(%q) = true for root", tc.path)
			}
		})
	}
	if fd, info, err := verifyGeneratorOverride(gen); err == nil || fd != nil || info != nil {
		if fd != nil {
			fd.Close()
		}
		t.Errorf("verifyGeneratorOverride = (%v, %v, %v), want a refusal with nil handles",
			fd, info, err)
	}

	geteuid = func() int { return 1000 }
	for _, tc := range []struct {
		name string
		path string
	}{
		{"regular file", gen},
		{"symlink", link},
	} {
		t.Run("non-root honours "+tc.name, func(t *testing.T) {
			if !trustedGeneratorOverride(tc.path) {
				t.Errorf("trustedGeneratorOverride(%q) = false for a non-root caller", tc.path)
			}
		})
	}
}
