# Qualification

Windows Go 1.27.5 and Ubuntu WSL Go 1.26.12 passed go vet ./... and go test ./... . Linux go test -race ./... and a five-second parser fuzz run passed. Chrome desktop and mobile, native launch/stop, Python recovery and 36 Linux benchmark runs passed. Redis tools unavailable.

Next gate for v0.1.0 is the exact-commit Actions matrix and clean native archive checks. See the Actions and Releases links in README for live status. No replication or LFU in this release.
