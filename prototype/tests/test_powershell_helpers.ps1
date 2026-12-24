$ErrorActionPreference = 'Stop'
$collector = Join-Path (Join-Path (Split-Path -Parent $PSScriptRoot) 'agent') 'diagnose-windows.ps1'
$tokens = $null
$errors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile($collector, [ref]$tokens, [ref]$errors)
if ($errors.Count -gt 0) { throw ('PowerShell syntax errors: ' + $errors.Count) }

# Load only function definitions so pure helpers can be tested on this Mac.
foreach ($f in $ast.FindAll({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] }, $true)) {
    Invoke-Expression $f.Extent.Text
}

if ((Get-HexCode 'bugcheck 0x9f happened') -ne '0x9F') { throw 'Get-HexCode failed on 0x9f' }
if ((Get-HexCode 'no code here') -ne $null) { throw 'Get-HexCode must return null without a code' }
$fake = [pscustomobject]@{ Message = 'The computer has rebooted from a bugcheck. 0x0000009f' }
if ((Get-BugcheckCode $fake) -ne '0x0000009F') { throw 'Get-BugcheckCode failed on a short bugcheck code' }
if ((ConvertTo-NullableNumber $null) -ne $null) { throw 'null is not null' }
if ((ConvertTo-NullableNumber '') -ne $null) { throw 'empty string must not become zero' }
if ((ConvertTo-NullableNumber @()) -ne $null) { throw 'array must not become zero' }
if ((ConvertTo-NullableNumber '12.5') -ne 12.5) { throw 'numeric string handling changed unexpectedly' }

$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ('diagnorium-helper-test-' + [guid]::NewGuid().ToString('N'))
try {
    New-Item -ItemType Directory -Path $tmp | Out-Null
    1..20 | ForEach-Object { [System.IO.File]::WriteAllText((Join-Path $tmp ("f$_.txt")), 'x') }
    $r = Get-DirStats -Path $tmp -MaxFiles 5 -TimeoutMs 2000
    if ($null -eq $r) { throw 'Get-DirStats returned null for an existing folder' }
    if (-not $r.truncated) { throw 'Get-DirStats did not report truncation' }
    if ($r.file_count -gt 5) { throw 'Get-DirStats exceeded MaxFiles' }
    if ($r.size_mb -lt 0) { throw 'Get-DirStats returned a negative size' }
    Write-Output ('PowerShell helper tests: OK (bounded files=' + $r.file_count + ', truncated=' + $r.truncated + ')')
} finally {
    if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp -Recurse -Force }
}
