# Qualification

The v0.1.0 candidate is [7506dad](https://github.com/TahaKlai/PulseDB/commit/7506dad68801de876edd779494917ed44f421a3f). Follow its [native CI matrix](https://github.com/TahaKlai/PulseDB/actions/runs/52858099582) and [published releases](https://github.com/TahaKlai/PulseDB/releases). Both native jobs must pass before tagging. Download the published archives, compare SHA256SUMS and rerun scripts/recovery.py --web on each matching host.

Windows Go 1.27.5 and Ubuntu WSL Go 1.26.12 passed go vet ./... and go test ./... . Linux go test -race ./... and a five-second parser fuzz run passed. Both platforms passed python -W error scripts/package.py, CLI restart and launch/stop checks. Chrome passed desktop and mobile tests. All 36 Linux benchmark runs passed. No local Redis server or redis-cli was available.

Subsequent test-only additions passed redis-py 7.1.0 compatibility and Linux race testing. See [experiments](EXPERIMENTS.md) for LFU and asynchronous replication scope. Neither changes the packaged server.
