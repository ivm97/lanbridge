#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"

if ! command -v go >/dev/null 2>&1; then
	if [[ -x /usr/local/go/bin/go ]]; then
		export PATH="/usr/local/go/bin:$PATH"
	else
		echo "go not found in PATH" >&2
		exit 1
	fi
fi

if [[ "$(id -u)" -ne 0 ]]; then
	exec sudo env "PATH=$PATH" "$0" "$@"
fi

exec go test ./... "$@"
