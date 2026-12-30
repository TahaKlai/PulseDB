#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")/.."
[[ -f .pulse-running ]] || { echo 'No script-started session here' >&2; exit 1; }
rm .pulse-running
echo 'Shutdown requested. Allow four seconds for connections to close.'
