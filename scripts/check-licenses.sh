#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-or-later
#
# Fails if a Go module linked into novra-panel, or a package the page is
# built with and ships, has no licence or is under a GPL-family licence.
# NovraPanel is AGPL-3.0; it takes permissively licensed dependencies
# alone (the typeface is under the SIL Open Font License, which allows it
# to be bundled). Novra's own modules are not dependencies in that sense.
set -eu

bad=0
for line in $(go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}={{.Dir}}{{end}}{{end}}' ./cmd/novra-panel | sort -u); do
	path=${line%%=*}
	dir=${line#*=}
	case "$path" in github.com/iprodev/*) continue ;; esac
	licence=$(find "$dir" -maxdepth 1 -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' \) | head -n 1)
	if [ -z "$licence" ]; then
		echo "no licence file: $path"
		bad=1
	elif grep -qiE 'GNU (LESSER |AFFERO |LIBRARY )?GENERAL PUBLIC LICENSE' "$licence"; then
		echo "GPL-family licence: $path"
		bad=1
	fi
done

# The page's packages: those it ships, not those it is built with.
# shellcheck disable=SC2016 # JavaScript, not the shell's
node -e '
const fs = require("fs");
const lock = JSON.parse(fs.readFileSync("web/package-lock.json", "utf8"));
const allowed = /^(MIT|ISC|BSD-2-Clause|BSD-3-Clause|Apache-2.0|0BSD|OFL-1.1)$/;
let bad = 0;
for (const [path, p] of Object.entries(lock.packages)) {
  if (!path || p.dev) continue;
  if (!allowed.test(p.license || "")) {
    console.log(`a licence not allowed: ${path} (${p.license || "none"})`);
    bad = 1;
  }
}
process.exit(bad);
' || bad=1
exit "$bad"
