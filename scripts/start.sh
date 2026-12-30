#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")/.."
if [[ ! -x ./pulsedb ]]; then
  command -v go >/dev/null || { echo 'Install Go 1.26+ or extract the Linux release.' >&2; exit 1; }
  go build -trimpath -o pulsedb .
fi
for port in 16379 50922; do
  if (exec 3<>/dev/tcp/127.0.0.1/$port) 2>/dev/null; then echo "Port $port in use" >&2; exit 1; fi
done
(set -C; : > .pulse-running) || { echo "Launch marker exists. Check scripts/stop.sh." >&2; exit 1; }
nohup ./pulsedb server -watch .pulse-running >.pulse-output 2>&1 </dev/null &
child=$!
sleep 1
if ! kill -0 "$child" 2>/dev/null; then cat .pulse-output >&2; rm -f .pulse-running; exit 1; fi
echo "PulseDB PID $child at http://127.0.0.1:50922"
