$ErrorActionPreference='Stop'
Set-Location (Split-Path $PSScriptRoot)
if (!(Test-Path -PathType Leaf .pulse-running)) { throw 'No script-started session here' }
Remove-Item -LiteralPath .pulse-running
Write-Output 'Shutdown requested. Allow four seconds for connections to close.'
