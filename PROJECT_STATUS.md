# Qualification

The original v0.1.0 core candidate is [7506dad](https://github.com/TahaKlai/PulseDB/commit/7506dad68801de876edd779494917ed44f421a3f). Its [runner queue](https://github.com/TahaKlai/PulseDB/actions/runs/52858099582) was delayed during the Actions incident. Check [CI](https://github.com/TahaKlai/PulseDB/actions) for the exact target commit before tagging. Verify published downloads against SHA256SUMS, test each extracted native archive and update only the PulseDB profile entry after success.

Windows Go 1.27.5 and Ubuntu WSL Go 1.26.12 passed go vet ./... and go test ./... . Linux go test -race ./... and a five-second parser fuzz run passed. Both platforms passed native package, CLI restart and launch/stop checks. Chrome passed desktop and mobile tests. All 36 Linux benchmark runs passed. No local Redis server or redis-cli was available. The independent redis-py 7.1.0 check passed.

The source now supports LFU and asynchronous loopback snapshots. Run python scripts/replica_check.py after building. Both native processes passed disconnect, write rejection, replacement and reconnect tests on both platforms. See [experiments](EXPERIMENTS.md) for the difference between the model and the working snapshot protocol.
