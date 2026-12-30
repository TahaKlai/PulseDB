"""Exercise a crash/restart on a private, OS-assigned port."""
from pathlib import Path
import subprocess as sp
import tempfile
import os
import sys
import urllib.request

exe = Path(__file__).resolve().parents[1] / ('pulsedb.exe' if os.name == 'nt' else 'pulsedb')
with tempfile.TemporaryDirectory() as work:
    for step in range(2):
        options = ['-compact'] if step else []
        web = '50922' if '--web' in sys.argv else '0'
        with sp.Popen([exe, 'server', '-port', '0', '-web', web, '-aof', 'proof.aof', *options],
                      cwd=work, stderr=sp.PIPE, text=True) as proc:
            try:
                line = proc.stderr.readline()
                if web != '0':
                    if not line.startswith('Console '):
                        raise RuntimeError(line)
                    with urllib.request.urlopen('http://127.0.0.1:50922/', timeout=5) as response:
                        if b'Cache lab' not in response.read():
                            raise RuntimeError('missing console')
                    line = proc.stderr.readline()
                if not line.startswith('TCP 127.0.0.1:'):
                    raise RuntimeError(line)
                port = line.strip().split(':')[-1]

                def cli(expected, *args):
                    result = sp.check_output([exe, 'cli', '-port', port, *args], text=True, timeout=7).strip()
                    if result != expected:
                        raise RuntimeError(result)
                    print(*args, '=>', result)

                cli('PONG', 'PING')
                if step == 0:
                    cli('OK', 'SET', 'flight:7', 'landed')
                else:
                    cli('landed', 'GET', 'flight:7')
            finally:
                proc.kill()
                proc.wait()
