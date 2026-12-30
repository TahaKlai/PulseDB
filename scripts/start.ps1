$ErrorActionPreference='Stop'
Set-Location (Split-Path $PSScriptRoot)
if (Test-Path .pulse-running) { throw 'Launch marker exists. Check scripts/stop.ps1.' }
if (!(Test-Path ./pulsedb.exe)) {
  if (!(Get-Command go -ErrorAction SilentlyContinue)) { throw 'Install Go 1.26+ or extract the Windows release.' }
  go build -trimpath -o pulsedb.exe .
  if ($LASTEXITCODE) { throw 'Build failed' }
}
foreach ($port in 16379,50922) {
  if (Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue) { throw "Port $port already in use" }
}
New-Item -ItemType File .pulse-running | Out-Null
try {
  $p=Start-Process ./pulsedb.exe -ArgumentList 'server -watch .pulse-running' -PassThru -WindowStyle Hidden
  for ($i=0;$i -lt 50;$i++) {
    Start-Sleep -Milliseconds 150
    if ($p.HasExited) { throw 'Server exited. Run ./pulsedb.exe server for diagnostics.' }
    if (Get-NetTCPConnection -LocalPort 50922 -State Listen -OwningProcess $p.Id -ErrorAction SilentlyContinue) {
      Write-Output "PulseDB PID $($p.Id) at http://127.0.0.1:50922"
      return
    }
  }
  throw 'Startup timeout'
} catch { Remove-Item -LiteralPath .pulse-running -ErrorAction SilentlyContinue; throw }
