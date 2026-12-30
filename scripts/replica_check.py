"""Verify two disposable native processes without touching existing data."""
from pathlib import Path
import os
import socket
import subprocess as sp
import sys
import time

exe = (Path(sys.argv[1]).resolve() if len(sys.argv) > 1 else
       Path(__file__).resolve().parents[1] / ('pulsedb.exe' if os.name == 'nt' else 'pulsedb'))
with socket.socket() as sock:
    sock.bind(('127.0.0.1', 0))
    link = str(sock.getsockname()[1])


def launch(flag):
    child = sp.Popen([exe, 'server', '-web', '0', '-port', '0', flag, link],
                     stderr=sp.PIPE, text=True)
    line = child.stderr.readline()
    if not line.startswith('TCP 127.0.0.1:'):
        stop(child)
        raise RuntimeError(line)
    return child, line.strip().split(':')[-1]


def stop(child):
    child.kill()
    child.wait()
    child.stderr.close()


def expect(port, expected, *command):
    end = time.monotonic() + 10
    while True:
        proc = sp.run([exe, 'cli', '-port', port, *command], capture_output=True,
                      text=True, timeout=6)
        result = (proc.stderr or proc.stdout).strip()
        if result == expected:
            print(*command, '=>', result)
            return
        if time.monotonic() >= end:
            raise RuntimeError((command, result, expected))
        time.sleep(0.1)


leader, master = launch('-snapshot-port')
try:
    expect(master, 'OK', 'SET', 'seat', 'booked')
    follower, replica = launch('-follow')
    try:
        expect(replica, 'booked', 'GET', 'seat')
        expect(replica, 'READONLY follower rejects writes', 'SET', 'seat', 'wrong')
        stop(leader)
        expect(replica, 'ERR replica not synchronized', 'GET', 'seat')
        leader, master = launch('-snapshot-port')
        expect(master, 'OK', 'SET', 'flight', 'ready')
        expect(replica, 'ready', 'GET', 'flight')
        expect(replica, '(nil)', 'GET', 'seat')
    finally:
        stop(follower)
finally:
    if leader.poll() is None:
        stop(leader)
