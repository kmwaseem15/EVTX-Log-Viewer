# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
# CI only: starts EVTX_Log_Viewer.exe with a folder holding this PC's exported
# System log and checks that the app answers and has parsed it.
$ErrorActionPreference = 'Stop'
$exe = Resolve-Path "$PSScriptRoot\..\EVTX_Log_Viewer.exe"
$v = (Get-Item $exe).VersionInfo
"Version resource: $($v.ProductName) $($v.ProductVersion), $($v.CompanyName)"
if ($v.ProductName -ne 'EVTX Log Viewer') { throw 'version resource missing' }
Add-Type -AssemblyName System.Drawing
if (-not [System.Drawing.Icon]::ExtractAssociatedIcon($exe)) { throw 'icon missing' }

$dir = Join-Path $env:RUNNER_TEMP 'logs with space'
New-Item -ItemType Directory -Force $dir | Out-Null
wevtutil epl System "$dir\System.evtx" /ow:true
$out = Join-Path $env:RUNNER_TEMP 'out.txt'
$p = Start-Process $exe -ArgumentList '-no-browser', '-idle-exit', '0', "`"$dir`"" -RedirectStandardOutput $out -PassThru
try {
  $url = $null
  foreach ($i in 1..60) {
    Start-Sleep -Milliseconds 500
    if ((Get-Content $out -Raw) -match 'http://127\.0\.0\.1:\d+/\?k=[0-9a-f]+') { $url = $Matches[0]; break }
  }
  if (-not $url) { throw 'the app did not start' }
  $base = $url.Substring(0, $url.IndexOf('/?'))
  Invoke-WebRequest $url -SessionVariable s | Out-Null
  $csrf = (Invoke-RestMethod "$base/api/session" -WebSession $s).PSObject.Properties.Value | Where-Object { $_ -match '^[0-9a-f]{32}$' } | Select-Object -First 1
  $h = @{ 'X-Session-Key' = $csrf }
  $info = Invoke-RestMethod "$base/api/info" -WebSession $s -Headers $h
  "App $($info.version) on $($info.os), Windows Event Log API: $($info.apiAvailable)"
  if (-not $info.apiAvailable) { throw 'Windows Event Log API not available' }
  $log = $null
  foreach ($i in 1..120) {
    $log = @((Invoke-RestMethod "$base/api/logs" -WebSession $s -Headers $h).logs)[0]
    if ($log.count -gt 0 -and $log.state -notin 'parsing', 'loading') { break }
    Start-Sleep -Milliseconds 500
  }
  "Log: $($log | ConvertTo-Json -Compress -Depth 4)"
  if (-not ($log.count -gt 0)) { throw 'the System log was not parsed' }
  foreach ($page in 'support.html', 'terms.html', 'favicon.svg') {
    if ((Invoke-WebRequest "$base/$page" -WebSession $s).StatusCode -ne 200) { throw "$page not served" }
  }
  'OK'
} finally { Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue }
