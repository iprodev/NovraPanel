// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"os"
	"path/filepath"
)

// writeAtomic replaces path with b, for its owner alone; a file that was
// there keeps its owner, where the writer may give it (as root).
func writeAtomic(path string, b []byte) error {
	uid, gid := -1, -1
	if fi, err := os.Stat(path); err == nil {
		uid, gid = ownerOf(fi)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if uid >= 0 {
		tmp.Chown(uid, gid)
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// writeNew writes a file that must not be there yet, for its owner alone.
func writeNew(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// SameOwner gives path the owner and group of like, as root may: the files
// a command makes for the panel are the panel's.
func SameOwner(path, like string) {
	fi, err := os.Stat(like)
	if err != nil {
		return
	}
	if uid, gid := ownerOf(fi); uid >= 0 {
		os.Chown(path, uid, gid)
	}
}
