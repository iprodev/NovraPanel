// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build !unix

package panel

import "os"

func ownerOf(os.FileInfo) (int, int) { return -1, -1 }
