"""Optional redis-py 7.1 RESP2 smoke check on a disposable server."""
import os
from pathlib import Path
import subprocess
import redis

exe = Path(__file__).resolve().with_name('pulsedb.exe' if os.name == 'nt' else 'pulsedb')
with subprocess.Popen([exe, 'server', '-web', '0', '-port', '0'],
                      stderr=subprocess.PIPE, text=True) as child:
    try:
        line = child.stderr.readline()
        if not line.startswith('TCP 127.0.0.1:'):
            raise RuntimeError(line)
        port = int(line.strip().split(':')[-1])
        with redis.Redis(host='127.0.0.1', port=port, protocol=2, socket_timeout=3) as r:
            assert r.ping() and r.echo(b'\xff\x00\r\n') == b'\xff\x00\r\n'
            assert r.set('counter', '41', nx=True, ex=20)
            assert r.execute_command('INCR', 'counter') == 42
            pipe = r.pipeline(transaction=False)
            got = pipe.get('counter').mget(['missing', 'counter']).exists('counter').execute()
            assert got == [b'42', [None, b'42'], 1]
            assert r.expire('counter', 9) and r.persist('counter')
            assert r.ttl('counter') == -1 and r.delete('counter') == 1
            print(redis.__version__, 'RESP2 compatibility passed')
    finally:
        child.kill()
        child.wait()
