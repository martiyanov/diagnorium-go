# Diagnorium helper: download the current Omarchy x86 ISO and open Rufus with it preselected.
# It does NOT write to a USB drive or choose a device. Review Rufus and confirm there.
# Official Omarchy guide: https://omarchy.org/manual/getting-started/

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 } catch {}

$isoName = 'omarchy-4.6.1-x86.iso'
$isoUrl = 'https://iso.omarchy.org/' + $isoName
$isoSha256 = '9421056d1963885737e2748ccd8e4c64776a04c335588c8dd70c97b621d4a594'
$rufusName = 'rufus-4.16p.exe'
$rufusUrl = 'https://github.com/pbatard/rufus/releases/download/v4.16/' + $rufusName
$work = Join-Path $env:USERPROFILE 'Downloads\Diagnorium-Omarchy'
New-Item -ItemType Directory -Path $work -Force | Out-Null
$iso = Join-Path $work $isoName
$rufus = Join-Path $work $rufusName

function Get-DiagnoriumFile([string]$Url, [string]$Dest) {
  $curl = Get-Command curl.exe -ErrorAction SilentlyContinue
  if ($curl) {
    Write-Host "Downloading $Url"
    & $curl.Source -L --fail --retry 3 --continue-at - --output $Dest $Url
    if ($LASTEXITCODE -ne 0) { throw "Download failed: $Url" }
  } else {
    Write-Host "Downloading $Url"
    Invoke-WebRequest -Uri $Url -OutFile $Dest -UseBasicParsing
  }
}

if (Test-Path $iso) {
  $existing = (Get-FileHash -Algorithm SHA256 -Path $iso).Hash.ToLowerInvariant()
  if ($existing -ne $isoSha256) { Remove-Item -LiteralPath $iso -Force }
}
if (-not (Test-Path $iso)) { Get-DiagnoriumFile $isoUrl $iso }
$actual = (Get-FileHash -Algorithm SHA256 -Path $iso).Hash.ToLowerInvariant()
if ($actual -ne $isoSha256) {
  Remove-Item -LiteralPath $iso -Force -ErrorAction SilentlyContinue
  throw 'Omarchy ISO SHA-256 mismatch. Nothing was opened. Delete the file and run the command again.'
}
Write-Host "ISO verified: $iso"

Get-DiagnoriumFile $rufusUrl $rufus
$signature = Get-AuthenticodeSignature -FilePath $rufus
if ($signature.Status -ne 'Valid') { throw 'Rufus signature is not valid. Nothing was opened. Download Rufus manually from https://rufus.ie/.' }
Write-Host "Rufus signature verified: $rufus"

# Rufus supports -i to preselect an ISO. It intentionally has no option to select a physical disk.
Start-Process -FilePath $rufus -ArgumentList ('-i "' + $iso + '"')
Write-Host ''
Write-Host 'Rufus is open with the Omarchy ISO preselected.'
Write-Host '1. Choose your USB stick (8-16 GB; 16 GB recommended).'
Write-Host '2. Click Start and confirm. EVERYTHING ON THAT STICK WILL BE ERASED.'
Write-Host '3. Do NOT choose your Windows system disk.'
Write-Host ''
Write-Host 'Then boot from the stick: on Lenovo 81UT press F12 (or Fn+F12) repeatedly at power-on.'
