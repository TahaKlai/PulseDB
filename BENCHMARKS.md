# Loopback measurements

![Median throughput by workload and pipeline depth](docs/throughput.svg)

Across three runs per configuration, median throughput at 32 clients with 95% reads was 192,831 requests/s at depth 1 and 335,965 at depth 16. With 50% reads the corresponding medians were 205,375 and 264,993. At one client with 95% reads, the median of run p99s rose from 237 µs to 640 µs between those depths. Batching changes what completion means.

[All 36 observations](docs/raw.csv) include p50, p95 and p99 in microseconds and zero validation errors across 589,824 measured requests. No Redis server or redis-cli was available. These figures make no comparison to Redis.

## Repeat from source

```sh
go build -trimpath -o pulsedb .
./pulsedb bench -reps 3 > docs/raw.csv
python3 scripts/chart.py
```

Recorded on AMD Ryzen 5 5600H, 12 visible CPUs, Ubuntu 24.04.3 under WSL2 (6.6.87.2, about 9.6 GiB visible), Linux amd64 Go 1.26.12, default scheduler and compiler settings except -trimpath. A Windows exploratory run showed timer quantization including zero durations. Only the Linux run is plotted.

Each row uses a fresh in-process TCP server on loopback with an 8 MiB noeviction budget, AOF off and no web listener. Each of 1, 8 or 32 clients initializes 64 private keys with 32-byte values, warms up for 128 operations, then shares 16,384 measured operations equally. PCG seeds (42, zero-based client index) generate uniform keys, 95% or 50% GET probability and otherwise SET. Each client mirrors its own values and checks replies in order. Errors including setup and warmup abort the suite.

Throughput includes generation, framing, network, execution and validation from barrier release through client completion. Latency starts immediately before sending and ends after checking the batch. Each request in a depth-16 batch receives that batch duration. Percentiles use nearest rank. The chart uses median throughput across repetitions. Console timings measure the locked store path separately. This short, fixed-order run shares a CPU with its clients. It excludes disk flushes, eviction, WAN delay and contention for the same keys. It is a reproducible exercise, not a capacity estimate.
