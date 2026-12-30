# PulseDB

A Go key-value server for studying the point where a cache decision becomes a durable write. Follow a key from a fragmented TCP request to expiry, watch LRU choose a victim, then restart a separate server to check recovery. One executable contains the server, CLI, benchmark and console.

![PulseDB cache lab after a real eviction](docs/desktop.png)

[Mobile view](docs/mobile.png) · [Learning guide](LEARNING.md) · [Measurements](BENCHMARKS.md) · [Releases](https://github.com/TahaKlai/PulseDB/releases) · [Builds](https://github.com/TahaKlai/PulseDB/actions)

## First minute

Extract a matching amd64 archive into a writable folder, or clone the source and install Go 1.26+. From the project root run one pair of scripts.

| Platform | Start | Stop |
| --- | --- | --- |
| Windows, PowerShell | `pwsh -File scripts/start.ps1` | `pwsh -File scripts/stop.ps1` |
| Linux, Bash | `bash scripts/start.sh` | `bash scripts/stop.sh` |

The scripts build if the executable is missing. After source edits, stop and rebuild with `go build -trimpath -o pulsedb .` (use `pulsedb.exe` on Windows). On WSL use the same checkout under the mounted drive, with Linux Go and the Linux executable. Run one instance per checkout. The scripts check ports and use a local marker to request shutdown. If a crash leaves the marker, run the stop script first. Foreground alternative: `./pulsedb server`, then Ctrl+C.

Open **http://127.0.0.1:50922** and choose **Run example**. It resets only the shared 240-byte playground. Use synthetic data. Previews start hidden, but the demo terminal displays submitted commands and responses. Browser input uses whitespace-separated words. Select **TCP server** for aggregate counters. No TCP keys or values reach the page.

In a second shell, use the CLI (append .exe to the executable on Windows).

```text
$ ./pulsedb cli SET trips 41 NX EX 60
OK
$ ./pulsedb cli INCR trips
42
$ ./pulsedb cli MGET trips absent
42
(nil)
```

## Architecture

```text
CLI / RESP2 → 127.0.0.1:16379 → per-client reader → locked store → optional AOF
                                  bounded writer ← reply       ↘ counters
                                transient hub                     ↓
Browser → 127.0.0.1:50922 → embedded assets + JSON → demo store + metrics
```

The map locates a list element in expected O(1). Its position records recency. Each command samples time while holding one mutex. Reads observe that state and writes take effect at apply, after successful logging. Multi-key operations cannot interleave. This also means fsync or a large scan stalls other store commands. Every 100 ms a sweep examines up to 128 map entries. Lazy checks use the current absolute Unix millisecond deadline, so an old timer cannot delete a replacement. Clock changes can affect expiry.

### Wire contract

Send a flat RESP2 array of 1–128 bulk strings. Each bulk is at most 256 KiB. The 1 MiB frame budget reserves 12 bytes for the array and 14 overhead per bulk. Headers are at most 12 bytes with CRLF. Invalid frames close the stream. The reader buffers 4 KiB and the writer queues eight replies. MGET allows 1 MiB combined value payload. Limits are 64 TCP clients, 32 HTTP connections, 60 seconds per TCP request including idle subscriptions, and three seconds per write. Pipelining preserves reply order. No inline syntax or RESP3.

| Command | Result and edge cases |
| --- | --- |
| PING [message], ECHO message | PONG or binary bulk echo |
| SET key value [NX or XX] [EX seconds or PX milliseconds] | OK, or null bulk if condition fails. NX requires absence, XX requires presence. Positive integral duration only. Replacing clears the previous TTL. |
| GET key, MGET key … | Bulk or null per key, including repeated keys in input order. Only these reads count toward hits and misses. |
| DEL key …, EXISTS key … | Count deleted distinct keys or count present arguments including duplicates |
| INCR key | Starts at zero for absence. Canonical signed decimal int64 only. Preserves TTL. Invalid input and overflow leave data unchanged. |
| EXPIRE key seconds, PERSIST key | 1 on change, 0 if absent or nothing to persist. Nonpositive expiry deletes immediately. |
| TTL key | Floor of remaining seconds, −1 for persistent, −2 for missing |
| SUBSCRIBE channel, UNSUBSCRIBE [channel], PUBLISH channel message | One channel per connection, up to 256 bytes. Only subscription controls while subscribed. Publish counts queued deliveries. A full event queue disconnects the slow reader. Messages are transient. |

### Storage and boundaries

Default `-bytes 67108864 -policy noeviction` rejects over-budget writes. Each entry costs key bytes + value bytes + 64 logical bytes. RSS includes additional map, runtime, buffer and log overhead. Under pressure, a full expiry sweep precedes eviction. With `-policy lru`, successful reads and writes (including TTL changes) move keys to the front. Victims come from the back. Oversized entries fail before eviction.

For durable operation start `./pulsedb server -aof lab.aof -fsync always`. A sidecar lock protects one local path. Use one canonical path and a trusted local filesystem. Never share the file across OS instances. Each PDB1 record has a length, header and payload CRC32, and Go gob payload with explicit removals and an optional replacement. Evictions and replacement share a record. Replay applies effects in order and drops expired entries. An incomplete final record is discarded with a warning. Checksum errors halt startup. A log error blocks further writes. A failed acknowledgement can have an uncertain outcome.

With `-fsync os` the OS schedules flushing and acknowledged writes can be lost. Log growth is unbounded. Restart with `-compact` to write live records into a synced sibling file and rename over the log. This is a startup snapshot, with no periodic checkpoints. Rename durability depends on the filesystem, especially on Windows. Replay needs memory for historical state and does not restore read recency. A smaller restart budget can reject the recovered dataset.

Use on a trusted local machine only. No authentication, TLS, replication or remote management. Both listeners use IPv4 loopback. The console validates Host and Origin, requires JSON POST with a 4 KiB limit, and polls twice per second. Throughput uses observed count differences. Latency covers the last 1,024 store calls including lock wait and logging, excluding networking and pub/sub. Zero can mean below timer resolution.

## Verify

Run `go vet ./...`, `go test ./...`, then on Linux `go test -race ./...` and `go test -fuzz=FuzzRequest -fuzztime=5s -parallel=2`. With Python 3.12+ and the web port free, `python scripts/package.py` builds, extracts and tests the native archive. Run `python scripts/recovery.py` against a local build for an isolated crash demo. For screenshot tests start a disposable default server, install playwright-core and Chrome, then run `node scripts/browser.cjs`. This resets the demo and writes both screenshots.

The runtime uses Go's standard library and original local web assets. Protocol reference: [RESP specification](https://redis.io/docs/latest/develop/reference/protocol-spec/). PulseDB implements the subset above independently.
