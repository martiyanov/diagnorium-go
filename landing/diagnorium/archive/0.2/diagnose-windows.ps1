#requires -Version 5.1
<#
.SYNOPSIS
Read-only Windows diagnostic collector. Diagnorium 0.2.

.DESCRIPTION
Collects hardware, memory, storage, startup, process and event data into one JSON.
It never deletes user data, installs software, edits the registry, or changes settings.
Some storage reliability counters need an elevated PowerShell; partial data is allowed.
By default only fast bounded checks run. Folder-size scans are extended mode and are
enabled only with -IncludeCleanupSizes; they are bounded by file count and time.

.PARAMETER OutputPath
Destination JSON file. Default: diagnorium-report.json beside this script.

.PARAMETER EventDays
How many days of System/Application warnings/errors to inspect (1..30). Default 14.

.PARAMETER IncludeCleanupSizes
Optional extended mode: bounded scan of TEMP and a few Windows folders. Not enabled by default.

.PARAMETER SkipCleanupSizes
Deprecated compatibility switch; folder-size scan is already off by default.

.PARAMETER Force
Allow replacing an existing output file (write is atomic via a temporary file).

.EXAMPLE
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\diagnose-windows.ps1 -OutputPath .\diagnorium-report.json -Force
#>
[CmdletBinding()]
param(
    [string]$OutputPath,
    [ValidateRange(1, 30)][int]$EventDays = 14,
    [switch]$IncludeCleanupSizes,
    [switch]$SkipCleanupSizes,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$runStopwatch = [System.Diagnostics.Stopwatch]::StartNew()
$startedUtc = [DateTime]::UtcNow

if ($PSVersionTable.PSEdition -ne 'Desktop' -or $PSVersionTable.PSVersion -lt [version]'5.1') {
    throw 'Diagnorium 0.2 requires Windows PowerShell 5.1 (Desktop) on Windows 10/11 x64.'
}
if (-not [Environment]::Is64BitOperatingSystem -or [Environment]::OSVersion.Version.Major -lt 10) {
    throw 'Diagnorium 0.2 supports Windows 10/11 x64 only.'
}
if (-not [Environment]::Is64BitProcess) {
    throw 'Start 64-bit Windows PowerShell 5.1: the 32-bit host is not supported.'
}
$installationType = ''
try {
    $installationType = [string](Get-ItemProperty -LiteralPath 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' -Name InstallationType -ErrorAction Stop).InstallationType
} catch {
    throw 'Cannot verify that this is a Windows 10/11 client OS. The collector supports client Windows only.'
}
if ($installationType -ne 'Client') {
    throw 'Diagnorium 0.2 supports Windows 10/11 client only, not Windows Server.'
}

if ([string]::IsNullOrWhiteSpace($OutputPath)) {
    $OutputPath = Join-Path $PSScriptRoot 'diagnorium-report.json'
}
$OutputPath = [System.IO.Path]::GetFullPath($OutputPath)
if ($OutputPath.StartsWith('\\') -or $OutputPath.StartsWith('//')) {
    throw 'Network (UNC) report paths are not allowed. Choose a local folder.'
}
$outputExistedAtStart = Test-Path -LiteralPath $OutputPath
if ($outputExistedAtStart) {
    if (-not $Force) { throw "Report already exists: $OutputPath. Pass -Force to replace it or choose another -OutputPath." }
    $outItem = Get-Item -LiteralPath $OutputPath -Force -ErrorAction Stop
    if (($outItem.Attributes -band [System.IO.FileAttributes]::ReparsePoint) -ne 0) {
        throw 'Refusing to replace a reparse point (symlink/junction). Choose another local output path.'
    }
}

try { $PSDefaultParameterValues['Get-CimInstance:OperationTimeoutSec'] = 15 } catch { }

$script:deadlineUtc = $startedUtc.AddSeconds(120)
$script:partialNotes = $null

function Add-Partial {
    param([string]$Code)
    if ($null -ne $script:partialNotes -and -not [string]::IsNullOrWhiteSpace($Code)) {
        $script:partialNotes.Add([string]$Code)
    }
}

$moduleResults = New-Object System.Collections.Generic.List[object]
$moduleErrors = New-Object System.Collections.Generic.List[object]

function Invoke-Module {
    param([string]$Id, [scriptblock]$Body)
    if ([DateTime]::UtcNow -gt $script:deadlineUtc) {
        $moduleResults.Add([pscustomobject]@{
            id = $Id
            ok = $false
            status = 'timeout'
            duration_ms = 0
            error = 'deadline_exceeded'
            notes = @()
        })
        return $null
    }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $script:partialNotes = New-Object System.Collections.Generic.List[string]
    try {
        $result = & $Body
        $sw.Stop()
        $notes = @($script:partialNotes | Select-Object -Unique)
        $status = if ($notes.Count -gt 0) { 'partial' } else { 'ok' }
        $moduleResults.Add([pscustomobject]@{
            id = $Id
            ok = ($status -eq 'ok')
            status = $status
            duration_ms = [math]::Round($sw.Elapsed.TotalMilliseconds)
            error = $null
            notes = $notes
        })
        return $result
    } catch {
        $sw.Stop()
        $errorType = $_.Exception.GetType().Name
        $moduleResults.Add([pscustomobject]@{
            id = $Id
            ok = $false
            status = 'error'
            duration_ms = [math]::Round($sw.Elapsed.TotalMilliseconds)
            error = $errorType
            notes = @($script:partialNotes | Select-Object -Unique)
        })
        $moduleErrors.Add([pscustomobject]@{ module = $Id; error_class = $errorType })
        return $null
    }
}

function Add-SkippedModule {
    param([string]$Id, [string]$Reason = 'skipped')
    $moduleResults.Add([pscustomobject]@{
        id = $Id
        ok = $false
        status = 'skipped'
        duration_ms = 0
        error = $null
        notes = @($Reason)
    })
}

function To-ISO($Value) {
    if ($null -eq $Value) { return $null }
    try { return ([datetime]$Value).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ') }
    catch { return [string]$Value }
}

function To-MB($Bytes) {
    if ($null -eq $Bytes) { return $null }
    return [math]::Round(([double]$Bytes / 1MB), 0)
}

function To-GB($Bytes) {
    if ($null -eq $Bytes) { return $null }
    return [math]::Round(([double]$Bytes / 1GB), 1)
}

function ConvertTo-NullableNumber($Value) {
    if ($null -eq $Value) { return $null }
    if ($Value -is [string] -and [string]::IsNullOrWhiteSpace($Value)) { return $null }
    if ($Value -is [array]) { return $null }
    try { return [double]$Value } catch { return $null }
}

function Get-WinEventSafe {
    param([hashtable]$Filter, [int]$Limit = 300, [string]$Tag = 'event.query')
    try {
        return @(Get-WinEvent -FilterHashtable $Filter -MaxEvents $Limit -ErrorAction Stop)
    } catch {
        $fqid = [string]$_.FullyQualifiedErrorId
        $msg = [string]$_.Exception.Message
        if ($fqid -notmatch 'NoMatchingEventsFound' -and $msg -notmatch 'No events were found') {
            # Empty result and unavailable log are different states.
            Add-Partial ($Tag + '.unavailable')
        }
        return @()
    }
}

function Get-DirStats {
    param([string]$Path, [int]$MaxFiles = 5000, [int]$TimeoutMs = 3000)
    if ([string]::IsNullOrWhiteSpace($Path) -or -not (Test-Path -LiteralPath $Path)) { return $null }
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    $cutoff = (Get-Date).AddDays(-30)
    $stack = New-Object System.Collections.Stack
    try { $stack.Push((Get-Item -LiteralPath $Path -Force -ErrorAction Stop)) } catch { return $null }
    [int64]$sum = 0
    [int]$count = 0
    [int]$oldCount = 0
    [bool]$truncated = $false
    while ($stack.Count -gt 0) {
        if ($count -ge $MaxFiles -or $sw.ElapsedMilliseconds -ge $TimeoutMs) { $truncated = $true; break }
        $dir = $stack.Pop()
        try {
            foreach ($file in [System.IO.Directory]::EnumerateFiles($dir.FullName)) {
                if ($count -ge $MaxFiles -or $sw.ElapsedMilliseconds -ge $TimeoutMs) { $truncated = $true; break }
                try {
                    $fi = New-Object System.IO.FileInfo($file)
                    $sum += $fi.Length
                    $count += 1
                    if ($fi.LastWriteTime -lt $cutoff) { $oldCount += 1 }
                } catch { $truncated = $true }
            }
            if ($truncated) { break }
            foreach ($sub in [System.IO.Directory]::EnumerateDirectories($dir.FullName)) {
                try {
                    $di = New-Object System.IO.DirectoryInfo($sub)
                    if (([int]$di.Attributes -band [int][System.IO.FileAttributes]::ReparsePoint) -eq 0) { $stack.Push($di) }
                } catch { $truncated = $true }
            }
        } catch { $truncated = $true }
    }
    return [pscustomobject]@{
        size_mb = [math]::Round(($sum / 1MB), 1)
        file_count = $count
        old_file_count = $oldCount
        truncated = $truncated
        elapsed_ms = [math]::Round($sw.ElapsedMilliseconds)
    }
}

function Get-HexCode([string]$Value) {
    $m = [regex]::Match($Value, '0x([0-9a-fA-F]{1,16})')
    if ($m.Success) { return ('0x' + $m.Groups[1].Value.ToUpper()) }
    return $null
}

function Get-BugcheckCode($EventRecord) {
    try {
        $xml = [xml]$EventRecord.ToXml()
        foreach ($node in @($xml.Event.EventData.Data)) {
            if ([string]$node.Name -eq 'BugcheckCode') {
                $raw = [string]$node.'#text'
                if ($raw -match '^0x([0-9a-fA-F]+)$') { return (Get-HexCode $raw) }
                if ($raw -match '^\d+$') {
                    try { return ('0x{0:X8}' -f [uint32]$raw) } catch { }
                }
            }
        }
    } catch { }
    return (Get-HexCode ([string]$EventRecord.Message))
}

$data = [ordered]@{
    schema_version = '0.2'
    agent = [ordered]@{ name = 'diagnorium-proto'; version = '0.2.0'; rules_version = '0.2.0' }
    run_id = [guid]::NewGuid().ToString()
    collected_at_utc = $startedUtc.ToString('yyyy-MM-ddTHH:mm:ssZ')
    duration_sec = $null
    elevated = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
    diagnostics = [ordered]@{ module_results = @(); errors = @() }
}
$data.system = Invoke-Module 'system.model' {
    $cs = Get-CimInstance Win32_ComputerSystem -ErrorAction Stop
    [ordered]@{ manufacturer = [string]$cs.Manufacturer; model = [string]$cs.Model }
}

$data.bios = Invoke-Module 'bios.summary' {
    $b = Get-CimInstance Win32_BIOS -ErrorAction Stop
    [ordered]@{
        version = ([string]$b.SMBIOSBIOSVersion).Trim()
        release_date = (To-ISO $b.ReleaseDate)
    }
}

$data.os = Invoke-Module 'os.summary' {
    $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
    [ordered]@{
        caption = [string]$os.Caption
        version = [string]$os.Version
        build = [string]$os.BuildNumber
        architecture = [string]$os.OSArchitecture
        system_drive = [string]$os.SystemDrive
        last_boot_utc = (To-ISO $os.LastBootUpTime)
        uptime_seconds = [math]::Round(((Get-Date) - $os.LastBootUpTime).TotalSeconds)
    }
}

$data.cpu = Invoke-Module 'cpu.summary' {
    $cpus = @(Get-CimInstance Win32_Processor -ErrorAction Stop)
    if ($cpus.Count -eq 0) { throw 'No processor data returned.' }
    $cpu = $cpus[0]
    $coreSum = ($cpus | ForEach-Object { [int]$_.NumberOfCores } | Measure-Object -Sum).Sum
    $logicalSum = ($cpus | ForEach-Object { [int]$_.NumberOfLogicalProcessors } | Measure-Object -Sum).Sum
    [ordered]@{
        name = ([string]$cpu.Name).Trim()
        socket_count = $cpus.Count
        cores = [int]$coreSum
        logical_processors = [int]$logicalSum
        max_clock_mhz = ConvertTo-NullableNumber $cpu.MaxClockSpeed
        current_clock_mhz = ConvertTo-NullableNumber $cpu.CurrentClockSpeed
        load_percent = ConvertTo-NullableNumber $cpu.LoadPercentage
    }
}

$data.memory = Invoke-Module 'memory.usage' {
    $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
    $perf = $null
    try { $perf = Get-CimInstance Win32_PerfFormattedData_PerfOS_Memory -ErrorAction Stop }
    catch { Add-Partial 'memory.perf_counters_unavailable' }
    $totalRaw = ConvertTo-NullableNumber $os.TotalVisibleMemorySize
    $freeRaw = ConvertTo-NullableNumber $os.FreePhysicalMemory
    $totalMb = if ($null -ne $totalRaw) { [math]::Round(($totalRaw / 1024), 0) } else { $null }
    $freeMb = if ($null -ne $freeRaw) { [math]::Round(($freeRaw / 1024), 0) } else { $null }
    $load = $null
    if ($null -ne $totalMb -and $totalMb -gt 0 -and $null -ne $freeMb) { $load = [math]::Round((1 - ($freeMb / $totalMb)) * 100, 1) }
    $modules = @()
    try {
        $modules = @(Get-CimInstance Win32_PhysicalMemory -ErrorAction Stop | ForEach-Object {
            [ordered]@{
                slot = [string]$_.DeviceLocator
                capacity_gb = To-GB $_.Capacity
                speed_mhz = ConvertTo-NullableNumber $_.Speed
                configured_clock_mhz = ConvertTo-NullableNumber $_.ConfiguredClockSpeed
                manufacturer = ([string]$_.Manufacturer).Trim()
                part_number = ([string]$_.PartNumber).Trim()
            }
        })
    } catch { Add-Partial 'memory.physical_modules_unavailable' }
    $pagefiles = @()
    try {
        $pagefiles = @(Get-CimInstance Win32_PageFileUsage -ErrorAction Stop | ForEach-Object {
            [ordered]@{
                name = [string]$_.Name
                allocated_mb = ConvertTo-NullableNumber $_.AllocatedBaseSize
                current_usage_mb = ConvertTo-NullableNumber $_.CurrentUsage
                peak_usage_mb = ConvertTo-NullableNumber $_.PeakUsage
            }
        })
    } catch { Add-Partial 'memory.pagefiles_unavailable' }
    [ordered]@{
        total_mb = $totalMb
        available_mb = $freeMb
        load_percent = $load
        commit_limit_mb = if ($perf) { To-MB $perf.CommitLimit } else { $null }
        committed_mb = if ($perf) { To-MB $perf.CommittedBytes } else { $null }
        pages_input_per_sec = if ($perf) { ConvertTo-NullableNumber $perf.PagesInputPersec } else { $null }
        pages_output_per_sec = if ($perf) { ConvertTo-NullableNumber $perf.PagesOutputPersec } else { $null }
        page_faults_per_sec = if ($perf) { ConvertTo-NullableNumber $perf.PageFaultsPersec } else { $null }
        modules = $modules
        pagefiles = $pagefiles
    }
}

$data.gpus = @(Invoke-Module 'gpu.summary' {
    @(
        Get-CimInstance Win32_VideoController -ErrorAction Stop | ForEach-Object {
            $date = $null
            if ($_.DriverDate) { $date = (To-ISO $_.DriverDate) }
            $ram = $null
            if ($null -ne $_.AdapterRAM -and [double]$_.AdapterRAM -gt 0) { $ram = To-MB $_.AdapterRAM }
            [ordered]@{
                name = [string]$_.Name
                driver_version = [string]$_.DriverVersion
                driver_date = $date
                adapter_ram_mb = $ram
            }
        }
    )
})

$data.volumes = @(Invoke-Module 'volumes.summary' {
    $logical = @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3' -ErrorAction Stop)
    $result = @()
    foreach ($d in $logical) {
        $letter = ([string]$d.DeviceID).TrimEnd(':')
        $mediaType = $null
        $diskNumber = $null
        try {
            $part = Get-Partition -DriveLetter $letter -ErrorAction Stop | Select-Object -First 1
            if ($part) {
                $diskNumber = [int]$part.DiskNumber
                try {
                    $diskInfo = Get-Disk -Number $diskNumber -ErrorAction Stop
                    $candidateType = [string]$diskInfo.MediaType
                    if ($candidateType -and $candidateType -notmatch '^(Unspecified|Unknown)$') { $mediaType = $candidateType }
                } catch { Add-Partial 'volumes.disk_lookup_failed' }
            }
        } catch { Add-Partial 'volumes.media_type_lookup_failed' }
        $size = ConvertTo-NullableNumber $d.Size
        $free = ConvertTo-NullableNumber $d.FreeSpace
        $pct = $null
        if ($null -ne $size -and $size -gt 0 -and $null -ne $free) { $pct = [math]::Round(($free / $size) * 100, 1) }
        $result += [ordered]@{
            drive_letter = [string]$d.DeviceID
            file_system = [string]$d.FileSystem
            size_gb = if ($null -ne $size) { To-GB $size } else { $null }
            free_gb = if ($null -ne $free) { To-GB $free } else { $null }
            free_percent = $pct
            media_type = $mediaType
            media_type_source = if ($mediaType) { 'Get-Disk.MediaType via partition.disk_number' } else { $null }
            disk_number = $diskNumber
        }
    }
    return $result
})

$data.disks = @(Invoke-Module 'storage.health' {
    $result = @()
    foreach ($disk in @(Get-PhysicalDisk -ErrorAction Stop)) {
        $rel = $null
        try { $rel = $disk | Get-StorageReliabilityCounter -ErrorAction Stop }
        catch { Add-Partial 'storage.reliability_counter_unavailable' }
        $result += [ordered]@{
            friendly_name = [string]$disk.FriendlyName
            media_type = [string]$disk.MediaType
            bus_type = [string]$disk.BusType
            health_status = [string]$disk.HealthStatus
            operational_status = (($disk.OperationalStatus | ForEach-Object { [string]$_ }) -join ',')
            size_gb = To-GB $disk.Size
            smart_counters_available = ($null -ne $rel)
            temperature_c = if ($rel) { ConvertTo-NullableNumber $rel.Temperature } else { $null }
            power_on_hours = if ($rel) { ConvertTo-NullableNumber $rel.PowerOnHours } else { $null }
            wear = if ($rel) { ConvertTo-NullableNumber $rel.Wear } else { $null }
            read_errors_total = if ($rel) { ConvertTo-NullableNumber $rel.ReadErrorsTotal } else { $null }
            read_errors_uncorrected = if ($rel) { ConvertTo-NullableNumber $rel.ReadErrorsUncorrected } else { $null }
            write_errors_total = if ($rel) { ConvertTo-NullableNumber $rel.WriteErrorsTotal } else { $null }
            write_errors_uncorrected = if ($rel) { ConvertTo-NullableNumber $rel.WriteErrorsUncorrected } else { $null }
            read_latency_max_ms = if ($rel) { ConvertTo-NullableNumber $rel.ReadLatencyMax } else { $null }
            write_latency_max_ms = if ($rel) { ConvertTo-NullableNumber $rel.WriteLatencyMax } else { $null }
        }
    }
    return $result
})

$data.startup = Invoke-Module 'startup.inventory' {
    $entries = @(
        Get-CimInstance Win32_StartupCommand -ErrorAction Stop | ForEach-Object {
            $loc = [string]$_.Location
            $scope = 'other'
            if ($loc -match 'HKLM|HKEY_LOCAL_MACHINE|LocalMachine') { $scope = 'machine' }
            elseif ($loc -match 'HKCU|HKEY_CURRENT_USER|HKU|CurrentVersion\\Run') { $scope = 'user' }
            elseif ($loc -match 'Startup') { $scope = 'common' }
            # Do not collect Location or Command: they can contain user paths or secrets.
            [ordered]@{
                name = [string]$_.Name
                scope = $scope
            }
        }
    )
    [ordered]@{
        count = $entries.Count
        entries = $entries
        scope_note = 'Win32_StartupCommand: partial inventory; does not include all scheduled tasks, services or UWP apps.'
    }
}

$data.processes = Invoke-Module 'processes.snapshot' {
    $all = @(Get-Process -ErrorAction Stop)
    $top = @(
        $all | Sort-Object WorkingSet64 -Descending | Select-Object -First 15 | ForEach-Object {
            $cpu = $null
            if ($null -ne $_.CPU) { $cpu = [math]::Round([double]$_.CPU, 1) }
            [ordered]@{
                name = $_.ProcessName
                pid = $_.Id
                ws_mb = To-MB $_.WorkingSet64
                private_mb = To-MB $_.PrivateMemorySize64
                cpu_seconds = $cpu
            }
        }
    )
    $topCpu = @()
    $logical = 0
    if ($null -ne $data.cpu) { $logical = [int]$data.cpu.logical_processors }
    try {
        $topCpu = @(
            Get-CimInstance Win32_PerfFormattedData_PerfProc_Process -ErrorAction Stop |
                Where-Object { $_.Name -notmatch '^(Idle|_Total)$' } |
                Sort-Object PercentProcessorTime -Descending | Select-Object -First 10 | ForEach-Object {
                    $raw = ConvertTo-NullableNumber $_.PercentProcessorTime
                    $norm = $null
                    if ($null -ne $raw -and $logical -gt 0) { $norm = [math]::Round(($raw / $logical), 1) }
                    [ordered]@{
                        name = $_.Name
                        pid = [int]$_.IDProcess
                        cpu_percent_raw = $raw
                        cpu_percent_normalized = $norm
                    }
                }
        )
    } catch { Add-Partial 'processes.cpu_counters_unavailable' }
    $threads = $null
    try { $threads = ($all | ForEach-Object { $_.Threads.Count } | Measure-Object -Sum).Sum }
    catch { Add-Partial 'processes.thread_counts_unavailable' }
    [ordered]@{
        count = $all.Count
        thread_count = if ($null -eq $threads) { $null } else { [int]$threads }
        top_memory = $top
        top_cpu = $topCpu
        top_cpu_note = 'cpu_percent_raw is a formatted multi-logical-processor counter; cpu_percent_normalized divides it by logical processors.'
    }
}

$data.events = Invoke-Module 'events.summary' {
    $since = (Get-Date).AddDays(-1 * [Math]::Abs($EventDays))
    $sysEvents = Get-WinEventSafe -Filter @{ LogName = 'System'; StartTime = $since; Level = 1,2,3 } -Limit 500 -Tag 'event.system'
    $bugEvents = Get-WinEventSafe -Filter @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-WER-SystemErrorReporting'; Id = 1001; StartTime = $since } -Limit 50 -Tag 'event.bugcheck'
    $appHangEvents = Get-WinEventSafe -Filter @{ LogName = 'Application'; ProviderName = 'Application Hang'; Id = 1002; StartTime = $since } -Limit 50 -Tag 'event.application_hang'
    $wheaEvents = Get-WinEventSafe -Filter @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-WHEA-Logger'; StartTime = $since } -Limit 50 -Tag 'event.whea'
    $wuEvents = Get-WinEventSafe -Filter @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-WindowsUpdateClient'; Id = 20; StartTime = $since } -Limit 50 -Tag 'event.update_failure'
    $wuSuccess = Get-WinEventSafe -Filter @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-WindowsUpdateClient'; Id = 19; StartTime = $since } -Limit 50 -Tag 'event.update_success'

    $bugchecks = @()
    foreach ($e in $bugEvents) {
        $bugchecks += [ordered]@{
            time_utc = (To-ISO $e.TimeCreated)
            code = (Get-BugcheckCode $e)
            id = [int]$e.Id
            provider = [string]$e.ProviderName
        }
    }
    $whea = @()
    foreach ($e in @($wheaEvents)) {
        $whea += [ordered]@{
            time_utc = (To-ISO $e.TimeCreated)
            id = [int]$e.Id
            provider = [string]$e.ProviderName
        }
    }
    $hangs = @()
    foreach ($e in $appHangEvents) {
        $appRaw = ''
        if ($e.Properties.Count -gt 0) { $appRaw = [string]$e.Properties[0].Value }
        $app = ''
        if ($appRaw) {
            try { $app = [System.IO.Path]::GetFileName($appRaw.Replace('"', '')) } catch { $app = '' }
            if ($app.Length -gt 80) { $app = $app.Substring(0, 80) }
        }
        $hangs += [ordered]@{
            time_utc = (To-ISO $e.TimeCreated)
            app = $app
            provider = [string]$e.ProviderName
        }
    }
    $updates = @()
    foreach ($e in $wuEvents) {
        $updates += [ordered]@{
            time_utc = (To-ISO $e.TimeCreated)
            code = (Get-HexCode ([string]$e.Message))
            id = [int]$e.Id
            provider = [string]$e.ProviderName
        }
    }
    $groups = @(
        $sysEvents | Group-Object ProviderName, Id | Sort-Object Count -Descending | Select-Object -First 20 | ForEach-Object {
            $parts = $_.Name -split ', ', 2
            [ordered]@{
                provider = [string]$parts[0]
                id = if ($parts.Count -gt 1) { [int]$parts[1] } else { 0 }
                count = [int]$_.Count
            }
        }
    )
    $lastFail = @($wuEvents | Sort-Object TimeCreated -Descending | Select-Object -First 1)
    $successAfterFail = $false
    if ($lastFail.Count -gt 0) {
        $successAfterFail = (@($wuSuccess | Where-Object { $_.TimeCreated -gt $lastFail[0].TimeCreated }).Count -gt 0)
    }
    [ordered]@{
        window_days = [Math]::Abs($EventDays)
        bugchecks = $bugchecks
        kernel_power_41_count = @($sysEvents | Where-Object { $_.Id -eq 41 -and $_.ProviderName -match 'Kernel-Power' }).Count
        unexpected_shutdown_count = @($sysEvents | Where-Object { $_.Id -eq 6008 -and $_.ProviderName -match 'EventLog' }).Count
        whea = $whea
        app_hangs = $hangs
        update_failures = $updates
        update_success_count = @($wuSuccess).Count
        update_success_after_last_failure = $successAfterFail
        system_error_groups = $groups
        truncated = [ordered]@{
            system_errors = (@($sysEvents).Count -ge 500)
            bugchecks = (@($bugEvents).Count -ge 50)
            whea = (@($wheaEvents).Count -ge 50)
            app_hangs = (@($appHangEvents).Count -ge 50)
            update_failures = (@($wuEvents).Count -ge 50)
            update_successes = (@($wuSuccess).Count -ge 50)
        }
    }
}

$data.drivers = @(Invoke-Module 'drivers.display_net' {
    $list = @(
        Get-CimInstance Win32_PnPSignedDriver -ErrorAction Stop |
            Where-Object { $_.DeviceClass -in @('DISPLAY', 'NET') } |
            Select-Object -First 40 | ForEach-Object {
                [ordered]@{
                    category = [string]$_.DeviceClass
                    name = [string]$_.DeviceName
                    version = [string]$_.DriverVersion
                    date = (To-ISO $_.DriverDate)
                }
            }
    )
    if ($list.Count -ge 40) { Add-Partial 'drivers.truncated_at_40' }
    return $list
})

$data.antivirus = @(Invoke-Module 'security.antivirus' {
    @(
        Get-CimInstance -Namespace 'root/SecurityCenter2' -ClassName AntiVirusProduct -ErrorAction Stop | ForEach-Object {
            [ordered]@{ name = [string]$_.displayName; registration_source = 'SecurityCenter2' }
        }
    )
})

$data.thermal = Invoke-Module 'thermal.acpi' {
    $zones = @()
    try {
        $zones = @(
            Get-CimInstance -Namespace 'root/WMI' -ClassName MSAcpi_ThermalZoneTemperature -ErrorAction Stop | ForEach-Object {
                [math]::Round(([double]$_.CurrentTemperature / 10) - 273.15, 1)
            }
        )
    } catch { Add-Partial 'thermal.acpi_unavailable' }
    [ordered]@{
        acpi_zones_c = $zones
        note = 'ACPI thermal-zone readings are not always a live CPU temperature and do not prove absence of overheating. A separate stress test was not part of this scan.'
    }
}

if ($IncludeCleanupSizes -and -not $SkipCleanupSizes) {
    $data.cleanup = @(Invoke-Module 'cleanup.sizes' {
        $items = @()
        $u = Get-DirStats $env:TEMP -MaxFiles 5000 -TimeoutMs 3000
        if ($u) { $items += [ordered]@{ id = 'user_temp'; label = 'User TEMP'; size_mb = $u.size_mb; file_count = $u.file_count; old_file_count = $u.old_file_count; truncated = [bool]$u.truncated; size_kind = 'logical_not_reclaimable' } }
        $w = Get-DirStats (Join-Path $env:WINDIR 'Temp') -MaxFiles 5000 -TimeoutMs 3000
        if ($w) { $items += [ordered]@{ id = 'windows_temp'; label = 'Windows TEMP'; size_mb = $w.size_mb; file_count = $w.file_count; old_file_count = $w.old_file_count; truncated = [bool]$w.truncated; size_kind = 'logical_not_reclaimable' } }
        $wu = Get-DirStats (Join-Path $env:WINDIR 'SoftwareDistribution\Download') -MaxFiles 5000 -TimeoutMs 3000
        if ($wu) { $items += [ordered]@{ id = 'update_cache'; label = 'Windows Update download cache'; size_mb = $wu.size_mb; file_count = $wu.file_count; old_file_count = $wu.old_file_count; truncated = [bool]$wu.truncated; size_kind = 'logical_not_reclaimable' } }
        $lk = Get-DirStats (Join-Path $env:WINDIR 'LiveKernelReports') -MaxFiles 5000 -TimeoutMs 3000
        if ($lk) { $items += [ordered]@{ id = 'livekernel_dumps'; label = 'LiveKernelReports'; size_mb = $lk.size_mb; file_count = $lk.file_count; old_file_count = $lk.old_file_count; truncated = [bool]$lk.truncated; size_kind = 'logical_not_reclaimable' } }
        return $items
    })
} else {
    $data.cleanup = @()
    Add-SkippedModule 'cleanup.sizes' 'not_requested'
}

foreach ($name in @('gpus', 'volumes', 'disks', 'drivers', 'antivirus', 'cleanup')) {
    if ($null -eq $data[$name]) { $data[$name] = @() }
    elseif ($data[$name] -isnot [array]) { $data[$name] = @($data[$name]) }
}

$runStopwatch.Stop()
$data.duration_sec = [math]::Round($runStopwatch.Elapsed.TotalSeconds, 1)
$data.diagnostics.module_results = @($moduleResults.ToArray())
$data.diagnostics.errors = @($moduleErrors.ToArray())

$json = $data | ConvertTo-Json -Depth 10
$dir = Split-Path -Parent $OutputPath
if ($dir -and -not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
$tmpPath = Join-Path $dir ('.' + [System.IO.Path]::GetFileName($OutputPath) + '.tmp-' + $PID)
try {
    [System.IO.File]::WriteAllText($tmpPath, $json, (New-Object System.Text.UTF8Encoding($false)))
    if ($outputExistedAtStart) {
        if (-not $Force) { throw 'Report appeared after the initial check; refusing to overwrite without -Force.' }
        # .NET Framework requires a real backup path here; null throws ArgumentException.
        $backupPath = Join-Path $dir ('.' + [System.IO.Path]::GetFileName($OutputPath) + '.bak-' + [guid]::NewGuid().ToString('N'))
        [System.IO.File]::Replace($tmpPath, $OutputPath, $backupPath)
        if (Test-Path -LiteralPath $backupPath) { [System.IO.File]::Delete($backupPath) }
    } else {
        # Move without overwrite fails if a file appeared after the initial check.
        [System.IO.File]::Move($tmpPath, $OutputPath)
    }
} catch {
    if (Test-Path -LiteralPath $tmpPath) { [System.IO.File]::Delete($tmpPath) }
    throw
}

$ok = @($moduleResults | Where-Object { $_.ok -eq $true }).Count
Write-Host ("Diagnostic report saved: {0}" -f $OutputPath)
Write-Host ("Modules OK: {0}/{1}; errors: {2}; elevated: {3}" -f $ok, $moduleResults.Count, $moduleErrors.Count, $data.elevated)
