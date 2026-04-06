#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
IMAGE="${GMAIL_MCP_IMAGE:-gmail-mcp:latest}"
DATA_DIR="${GMAIL_MCP_DATA:-$SCRIPT_DIR/data}"
OAUTH_PORT="${GMAIL_MCP_OAUTH_PORT:-8099}"

usage() {
	echo "Usage: $0 [--build] [--oauth] [--tty] [--] [docker run args...]" >&2
	echo "  --build   rebuild the image before running" >&2
	echo "  --oauth   publish OAuth port 8099 on the host (only for login / token refresh)" >&2
	echo "  --tty     allocate a TTY (often used with --oauth)" >&2
	echo "  GMAIL_MCP_DATA   host dir mounted at /data (default: <repo>/data)" >&2
	echo "  GMAIL_MCP_IMAGE  image name (default: gmail-mcp:latest)" >&2
	echo "  GMAIL_MCP_OAUTH_PORT  host port when using --oauth (default: 8099)" >&2
}

BUILD=0
OAUTH=0
TTY=0
while [[ $# -gt 0 ]]; do
	case "$1" in
	--build)
		BUILD=1
		shift
		;;
	--oauth)
		OAUTH=1
		shift
		;;
	--tty)
		TTY=1
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	--)
		shift
		break
		;;
	-*)
		echo "Unknown option: $1" >&2
		usage
		exit 1
		;;
	*)
		break
		;;
	esac
done

if [[ -z "$DATA_DIR" ]]; then
	echo "GMAIL_MCP_DATA must not be empty" >&2
	exit 1
fi

if [[ "$BUILD" -eq 1 ]]; then
	docker build -t "$IMAGE" "$SCRIPT_DIR"
fi

RUN_FLAGS=(-i --rm)
if [[ "$TTY" -eq 1 ]]; then
	RUN_FLAGS+=(-t)
fi

DOCKER_ENV=(--env GMAIL_MCP_DATA_DIR=/data)
# OAuth needs a published port so the host browser can reach the callback listener.
# Normal MCP use (with token.json) does not; publishing 8099 by default often conflicts.
if [[ "$OAUTH" -eq 1 ]]; then
	DOCKER_ENV+=(
		--env "GMAIL_MCP_OAUTH_REDIRECT=http://127.0.0.1:${OAUTH_PORT}/oauth2/callback"
		--env "GMAIL_MCP_OAUTH_LISTEN=0.0.0.0:${OAUTH_PORT}"
		-p "127.0.0.1:${OAUTH_PORT}:${OAUTH_PORT}"
	)
fi

exec docker run "${RUN_FLAGS[@]}" "${DOCKER_ENV[@]}" -v "$DATA_DIR:/data" "$IMAGE" "$@"
