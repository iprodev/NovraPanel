// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package panel

import (
	"os"
	"syscall"
)

func ownerOf(fi os.FileInfo) (int, int) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return int(st.Uid), int(st.Gid)
	}
	return -1, -1
}
