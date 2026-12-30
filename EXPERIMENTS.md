# Two small experiments

From the source root, run `go test -v -run "TestPolicyTrace|TestAsyncMirror|TestMirrorOverflow"`. The experiments live in experiments_test.go and leave the release executable unchanged.

## Recency and frequency

Consider a cache holding three equal-size entries. Read a, a, a, b, c, d, a and insert each missing key. LRU scores two hits. LFU scores three by keeping a across the short scan. The LFU driver starts frequency at one, increments on hits and breaks ties by recency. It scans all resident keys to choose a victim. The result depends on the trace. Without decay an obsolete hot key could linger indefinitely.

## Single leader and asynchronous follower

Two independent in-memory stores start empty in one process. One leader emits immutable changes into a bounded FIFO through its recording hook. A worker applies each change under the follower lock. The only exposed follower operation is a read. The test pauses delivery to show a stale read, then verifies convergence even though a recency-changing read never crossed the queue. Explicit victim identities make this possible.

The leader accepts writes without waiting for the follower. A full queue fences the link, rejects subsequent replica reads and drops later updates. Recovery requires stopping the pair and rebuilding a consistent copy. Worker interruption can leave a stale copy, and process loss destroys both. There is no durable offset, network transport, leader election or automatic failover. This is a teaching model. Do not use it as a backup.

## Independent client

With the native executable built at the source root and redis-py 7.1.0 installed, run `python compatibility.py`. The check starts its own isolated loopback server and tests binary echo, expiry and a nontransactional pipeline using protocol 2.
