# PulseDB v0.1.0

Initial Windows and Linux amd64 distribution. The native executable includes a RESP2 server, CLI, loopback benchmark and embedded cache lab. See README.md for launch and shutdown, LEARNING.md for a guided demo and BENCHMARKS.md for the measured workload.

Download the archive for your OS plus SHA256SUMS. Compare Get-FileHash -Algorithm SHA256 on Windows or sha256sum on Linux with the corresponding line. Extract into a new writable directory. Launch via scripts/start.ps1 or bash scripts/start.sh. The console listens on http://127.0.0.1:50922 and TCP on 127.0.0.1:16379.

Educational local use only. Optional LFU and asynchronous loopback snapshots are available. No authentication, automatic failover, full Redis compatibility or online log compaction. Persistence is opt-in. Keep trusted AOF files on local storage and maintain backups. The console demo is volatile and shared by tabs.
