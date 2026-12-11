// SPDX-License-Identifier: ISC

package configgen

import (
	"os"

	"github.com/EgolOS/awg-openbsd/internal/awgsys"
)

// FS is the file surface the generator needs. Every method is a real system
// call, so the package never touches the OS directly (docs/GO-PORT.md §7) and a
// test can substitute a recorder or an in-memory tree.
type FS interface {
	Lstat(path string) (os.FileInfo, error)
	Stat(path string) (os.FileInfo, error)
	ReadFile(path string) ([]byte, error)
	// CreateExclusive creates the file, refusing to write through an existing
	// one: a config file that already exists is a refusal, not an overwrite.
	CreateExclusive(path string, data []byte, mode os.FileMode) error
	Chmod(path string, mode os.FileMode) error
	Rename(oldpath, newpath string) error
	Remove(path string) error
	MkdirAll(path string, mode os.FileMode) error
}

// fileSys is the surface in use: the real one unless a test replaces it.
var fileSys FS = awgsys.System{}
