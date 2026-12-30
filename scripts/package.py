"""Build a native release and test a clean extraction."""
from pathlib import Path
import platform
import subprocess
import shutil
import tempfile
import sys
import os

root = Path(__file__).resolve().parents[1]
os.chdir(root)
windows = os.name == 'nt'
if platform.machine().lower() not in ('amd64', 'x86_64') or sys.platform not in ('linux', 'win32'):
    raise SystemExit('Only Windows/Linux amd64 are qualified')
target = 'windows' if windows else 'linux'
exe = 'pulsedb.exe' if windows else 'pulsedb'
out = root / 'dist'
out.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory() as temp:
    stage = Path(temp) / 'package'
    stage.mkdir()
    subprocess.run(['go', 'build', '-trimpath', '-o', stage / exe, '.'], check=True)
    for name in ('README.md', 'RELEASE.md', 'LEARNING.md', 'BENCHMARKS.md'):
        shutil.copy2(name, stage)
    shutil.copytree('scripts', stage / 'scripts', ignore=shutil.ignore_patterns('__pycache__'))
    shutil.copytree('docs', stage / 'docs')
    archive = shutil.make_archive(str(out / ('pulsedb-' + target + '-amd64')),
                                  'zip' if windows else 'gztar', stage)
    test = Path(temp) / 'clean'
    shutil.unpack_archive(archive, test, **({} if windows else {'filter': 'data'}))
    subprocess.run([sys.executable, test / 'scripts/recovery.py', '--web'], check=True, timeout=30)
    subprocess.run([sys.executable, test / 'scripts/replica_check.py'], check=True, timeout=45)
    print(archive)
