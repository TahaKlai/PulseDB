# From a packet to an eviction

## Three-minute walkthrough

- **0:00–0:45** Start the server. Run the README commands in a second terminal. Choose TCP server in the console and watch hits and misses change. The explorer stays empty.
- **0:45–1:30** Run the example. Watch the amber ticket deadline. After expiry, atlas, birch and cedar consume 222 bytes together. GET atlas makes birch the oldest. Adding delta would cost 296 bytes against a 240-byte limit. Identify the missing row and the eviction count.
- **1:30–2:15** Enter `TTL delta`, then `PERSIST delta` before the 30 seconds expire. Try `SET atlas revised NX`. Explain why a null reply preserves the original value. Reset the demo and check the TCP key independently (it may have expired).
- **2:15–3:00** Run `python scripts/recovery.py`. It starts a child on an ephemeral port, uses the bundled CLI, kills only that child after a synced write, restarts with compaction and checks the returned value.

## Trace SET atlas ready

1. In main.go, run encodes CLI arguments with request in wire.go. A bulk length counts bytes including embedded zeroes.
2. In tcp.go, serve calls readRequest, which reads exact payload lengths even if one packet ends halfway through a value. route handles transient subscriptions separately.
3. In store.go, exec locks and checks existence against a single timestamp. commit computes the size difference before mutating order. With LRU it chooses enough victims to cover the deficit.
4. In log.go, appendRecord serializes the entire decision. A successful apply removes old entries and indexes the new front element. The connection writer sends OK. The console's independent store invokes the same exec path directly.
5. In console.go, view snapshots counters and optionally formats bounded demo previews. web/app.js renders them through textContent.

## Interview practice

1. **Why two structures?** A map finds a node quickly. A linked list updates recency without scanning timestamps.
2. **What if a map entry points at a removed node?** Reads may return stale data and usage can drift. remove updates both structures under one lock.
3. **Why sample time once?** Two occurrences of a key in one MGET should agree at an expiry boundary.
4. **Why perform active expiry too?** Unread keys would otherwise occupy the budget indefinitely.
5. **Can a failed SET evict another key?** The victim list stays provisional until record succeeds. Expired entries may still be reclaimed.
6. **Why log victims?** GET changes order without writing to disk. Recomputing LRU on replay could remove a different key.
7. **Is a checksum a transaction?** No. The single effect record groups changes. Checksums help detect damage, without authenticating the file.
8. **Can two INCR calls lose a write?** Both parsing the old integer and applying the next value happen in the same critical section.
9. **Why can p99 increase with pipeline depth?** More operations share a round trip, but completion waits for the whole batch and queueing can grow.
10. **What happens to a stalled subscriber?** A bounded queue decouples publishers. Saturation closes the subscriber and events have no replay.

## Exercise

Add a read-only PTTL command. Start with a fake-clock test at 499 ms remaining and at the exact expiry instant. Preserve the two negative TTL sentinels. Verify the command leaves LRU order and hit counters unchanged.
