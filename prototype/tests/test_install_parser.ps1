$ErrorActionPreference = 'Stop'
$paths = @(
  (Join-Path $PSScriptRoot '..\..\landing\diagnorium\install.ps1'),
  (Join-Path $PSScriptRoot '..\..\landing\diagnorium\omarchy-usb.ps1'),
  (Join-Path $PSScriptRoot '..\..\landing\diagnorium\en\omarchy-usb.ps1')
)
foreach ($path in $paths) {
  $tokens = $null
  $errors = $null
  [System.Management.Automation.Language.Parser]::ParseFile($path, [ref]$tokens, [ref]$errors) | Out-Null
  if ($errors.Count -gt 0) {
    $errors | ForEach-Object { Write-Host $_.Message }
    exit 1
  }
  $bytes = [IO.File]::ReadAllBytes($path)
  if (@($bytes | Where-Object { $_ -gt 127 }).Count -gt 0) {
    Write-Host ($path + ' contains non-ASCII bytes')
    exit 1
  }
  Write-Host ([IO.Path]::GetFileName($path) + ' PowerShell parser: OK (ASCII)')
}
