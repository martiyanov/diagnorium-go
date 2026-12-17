# Diagnorium 0.3.0-go-preview - one-command install and quick scan.
# Usage: irm https://diagnorium.com/install.ps1 | iex
# The collector is read-only. This installer only writes under the user's profile.

& {
  $ErrorActionPreference = 'Stop'

  if ($env:OS -ne 'Windows_NT') {
    throw 'Diagnorium requires Windows 10/11 x64.'
  }
  if (-not [Environment]::Is64BitOperatingSystem) {
    throw 'Diagnorium requires 64-bit Windows 10/11 (x64).'
  }
  if ($PSVersionTable.PSVersion.Major -lt 5) {
    throw 'Windows PowerShell 5.1 or PowerShell 7 is required.'
  }

  try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 } catch { }
  $ProgressPreference = 'SilentlyContinue'

  $zipUrl = 'https://diagnorium.com/download/diagnorium-go-preview.zip'
  $expectedZipSha256 = '05d72d7a075938bb5e5836a6c9cfb00c6eece4653ac2f49d2778d58b35f9a554'
  $expectedExeSha256 = '708155b2a4d61de39be7db6beae630fcf126d750cc746ae7098aed51d58ab56f'
  $installDir = Join-Path $env:LOCALAPPDATA 'Programs\Diagnorium'
  $documents = [Environment]::GetFolderPath('MyDocuments')
  if ([string]::IsNullOrWhiteSpace($documents)) {
    $documents = Join-Path $env:USERPROFILE 'Documents'
  }
  $reportDir = Join-Path $documents 'Diagnorium'
  $reportPath = Join-Path $reportDir 'diagnorium-report.json'
  $reportPage = if ($PSUICulture -like 'ru*') {
    'https://diagnorium.ru/report/'
  } else {
    'https://diagnorium.com/en/report/'
  }

  $tmp = Join-Path ([IO.Path]::GetTempPath()) ('diagnorium-' + [guid]::NewGuid().ToString('N'))
  New-Item -ItemType Directory -Path $tmp -Force | Out-Null
  try {
    $zip = Join-Path $tmp 'diagnorium-go-preview.zip'
    Write-Host 'Downloading Diagnorium 0.3.0-go-preview...'
    Invoke-WebRequest -UseBasicParsing -Uri $zipUrl -OutFile $zip
    $actualZip = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash.ToLowerInvariant()
    if ($actualZip -ne $expectedZipSha256) {
      throw "SHA-256 mismatch for the archive. Expected $expectedZipSha256, got $actualZip."
    }

    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    Expand-Archive -LiteralPath $zip -DestinationPath $installDir -Force
    $exe = Join-Path $installDir 'diagnorium-go-preview.exe'
    if (-not (Test-Path -LiteralPath $exe)) {
      throw "Executable missing after extraction: $exe"
    }
    $actualExe = (Get-FileHash -Algorithm SHA256 -LiteralPath $exe).Hash.ToLowerInvariant()
    if ($actualExe -ne $expectedExeSha256) {
      throw 'SHA-256 mismatch for the executable.'
    }

    $cmd = Join-Path $installDir 'diagnorium.cmd'
    $shim = '@echo off' + [Environment]::NewLine + '"%~dp0diagnorium-go-preview.exe" %*' + [Environment]::NewLine
    [IO.File]::WriteAllText($cmd, $shim, [Text.Encoding]::ASCII)

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $parts = @()
    if ($userPath) { $parts = $userPath -split ';' }
    $inPath = @($parts | Where-Object { $_.TrimEnd('\') -ieq $installDir.TrimEnd('\') }).Count -gt 0
    if (-not $inPath) {
      [Environment]::SetEnvironmentVariable('Path', (($parts + $installDir) -join ';'), 'User')
    }
    if (-not (($env:Path -split ';') -contains $installDir)) {
      $env:Path = $installDir + ';' + $env:Path
    }

    Write-Host ('Installed: ' + $exe)
    Write-Host 'Command: diagnorium quick'
    New-Item -ItemType Directory -Path $reportDir -Force | Out-Null
    Write-Host 'Running a quick scan...'
    & $exe quick -out $reportPath -force
    if ($LASTEXITCODE -ne 0) {
      throw "Diagnorium exited with code $LASTEXITCODE."
    }

    $clipboardOk = $false
    try {
      Set-Clipboard -Value $reportPath
      $clipboardOk = $true
    } catch {
      # Clipboard is optional; the printed path is enough to find the report.
    }
    Write-Host ('Report: ' + $reportPath)
    Write-Host ('Report page: ' + $reportPage)
    Write-Host 'Choose that report file on the page.'
    if ($clipboardOk) {
      Write-Host 'The report path is in your clipboard.'
    }
    try {
      Start-Process $reportPage
    } catch {
      Write-Warning ('Could not open the report page: ' + $_.Exception.Message)
    }
  }
  finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
  }
}
