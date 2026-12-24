[CmdletBinding()]
param(
    [Parameter()]
    [switch]$Live,

    [Parameter()]
    [ValidateRange(1, 60)]
    [int]$StartupWaitSeconds = 3,

    [Parameter()]
    [string]$OutputPath
)

$ErrorActionPreference = "Stop"

$packageName = "com.cwhateverc.metahome"
$logTag = "MetaHomeVoice:V"
$adbCommand = Get-Command adb -CommandType Application -ErrorAction SilentlyContinue |
    Select-Object -First 1

if (-not $adbCommand) {
    throw "adb was not found on PATH. Install Android platform-tools or add adb.exe to PATH."
}

$script:adbPath = $adbCommand.Source
if ([string]::IsNullOrWhiteSpace($script:adbPath)) {
    $script:adbPath = $adbCommand.Path
}

if ([string]::IsNullOrWhiteSpace($OutputPath)) {
    $logDirectory = Join-Path ([System.IO.Path]::GetTempPath()) "MetaHome"
    $fileName = "MetaHomeVoice-{0}.txt" -f (Get-Date -Format "yyyyMMdd-HHmmss")
    $OutputPath = Join-Path $logDirectory $fileName
}
else {
    $OutputPath = [System.IO.Path]::GetFullPath($OutputPath)
}

$outputDirectory = Split-Path -Parent $OutputPath
if (-not [string]::IsNullOrWhiteSpace($outputDirectory)) {
    New-Item -ItemType Directory -Path $outputDirectory -Force | Out-Null
}

$script:logWriter = [System.IO.StreamWriter]::new(
    $OutputPath,
    $false,
    [System.Text.UTF8Encoding]::new($false)
)
$script:logWriter.AutoFlush = $true

function Write-CaptureLine {
    param(
        [Parameter()]
        [AllowEmptyString()]
        [string]$Message = ""
    )

    $script:logWriter.WriteLine($Message)
    Write-Host $Message
}

function Invoke-Adb {
    param(
        [Parameter(Mandatory)]
        [string[]]$Arguments,

        [Parameter()]
        [switch]$AllowNonZeroExit
    )

    $commandText = "adb " + ($Arguments -join " ")
    Write-CaptureLine "PS> $commandText"

    & $script:adbPath @Arguments 2>&1 |
        ForEach-Object { Write-CaptureLine "$_" }

    $exitCode = $LASTEXITCODE
    if ($exitCode -ne 0 -and -not $AllowNonZeroExit) {
        throw "Command failed with exit code ${exitCode}: $commandText"
    }

    return $exitCode
}

try {
    Write-CaptureLine "Meta Home Android voice log capture"
    Write-CaptureLine "Started: $(Get-Date -Format o)"
    Write-CaptureLine "Package: $packageName"
    Write-CaptureLine "Mode: $(if ($Live) { 'live until Ctrl+C' } else { 'startup snapshot' })"
    Write-CaptureLine "Output: $OutputPath"
    Write-CaptureLine ""

    Write-CaptureLine "PS> adb devices"
    $deviceOutput = @(& $script:adbPath devices 2>&1)
    $devicesExitCode = $LASTEXITCODE
    $deviceStatuses = @()
    foreach ($line in $deviceOutput) {
        $text = "$line"
        if ($text -match '^\s*\S+\s+(device|offline|unauthorized)\s*$') {
            $deviceStatuses += $Matches[1]
            Write-CaptureLine "device_status=$($Matches[1])"
        }
        else {
            Write-CaptureLine $text
        }
    }

    if ($devicesExitCode -ne 0) {
        throw "adb devices failed with exit code $devicesExitCode."
    }
    if ($deviceStatuses.Count -ne 1 -or $deviceStatuses[0] -ne "device") {
        throw "Connect and authorize exactly one Android device, then run this script again."
    }

    Write-CaptureLine ""
    $null = Invoke-Adb -Arguments @("logcat", "-c")
    $null = Invoke-Adb -Arguments @("shell", "am", "force-stop", $packageName)
    $null = Invoke-Adb -Arguments @("shell", "monkey", "-p", $packageName, "1")

    Write-CaptureLine "Waiting ${StartupWaitSeconds}s for app startup..."
    Start-Sleep -Seconds $StartupWaitSeconds

    if ($Live) {
        Write-CaptureLine "Following $logTag. Press Ctrl+C to stop; captured lines are saved as they arrive."
        try {
            $exitCode = Invoke-Adb -Arguments @(
                "logcat",
                "-v",
                "threadtime",
                "-s",
                $logTag
            ) -AllowNonZeroExit
            if ($exitCode -ne 0) {
                Write-CaptureLine "adb logcat exited with code $exitCode."
            }
        }
        catch [System.Management.Automation.PipelineStoppedException] {
            Write-CaptureLine "Live capture stopped by Ctrl+C."
        }
        finally {
            Write-CaptureLine "Live capture ended: $(Get-Date -Format o)"
        }
    }
    else {
        $null = Invoke-Adb -Arguments @(
            "logcat",
            "-d",
            "-v",
            "threadtime",
            "-s",
            $logTag
        )
    }

    Write-CaptureLine ""
    Write-CaptureLine "Log file: $OutputPath"
}
catch {
    Write-CaptureLine "ERROR: $($_.Exception.Message)"
    Write-CaptureLine "Partial log file: $OutputPath"
    throw
}
finally {
    if ($script:logWriter) {
        $script:logWriter.Dispose()
    }
}
