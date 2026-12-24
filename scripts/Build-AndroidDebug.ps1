[CmdletBinding()]
param(
    [Parameter()]
    [switch]$SkipTests,

    [Parameter()]
    [switch]$UseDeveloperCenterConfig,

    [Parameter()]
    [string]$ConfigPath,

    [Parameter()]
    [switch]$Deploy,

    [Parameter()]
    [string]$DeviceSerial,

    [Parameter()]
    [switch]$AllowDeveloperMode
)

function Resolve-AndroidDeviceSerial {
    param(
        [Parameter()]
        [string]$RequestedSerial
    )

    $adbCommand = Get-Command adb -CommandType Application -ErrorAction SilentlyContinue |
        Select-Object -First 1
    if (-not $adbCommand) {
        throw "adb was not found on PATH. Install Android platform-tools or add adb.exe to PATH."
    }

    $adbPath = $adbCommand.Source
    if ([string]::IsNullOrWhiteSpace($adbPath)) {
        $adbPath = $adbCommand.Path
    }
    $script:adbPath = $adbPath

    $deviceOutput = & $adbPath devices 2>&1
    if ($LASTEXITCODE -ne 0) {
        throw "adb devices failed with exit code $LASTEXITCODE."
    }

    $connected = @()
    foreach ($line in @($deviceOutput)) {
        $text = "$line"
        if ($text -match '^\s*(\S+)\s+device(?:\s|$)') {
            $connected += $Matches[1]
        }
    }

    if (-not [string]::IsNullOrWhiteSpace($RequestedSerial)) {
        if ($connected -notcontains $RequestedSerial) {
            $available = if ($connected.Count -eq 0) { "none" } else { $connected -join ", " }
            throw "Android device '$RequestedSerial' is not connected. Connected devices: $available."
        }
        return $RequestedSerial
    }

    if ($connected.Count -eq 0) {
        throw "No authorized Android device is connected. Connect the phone and accept USB debugging, then retry."
    }
    if ($connected.Count -gt 1) {
        throw "More than one Android device is connected. Pass -DeviceSerial. Connected devices: $($connected -join ', ')."
    }

    return $connected[0]
}

function Install-DebugApk {
    param(
        [Parameter(Mandatory)]
        [string]$Apk,

        [Parameter(Mandatory)]
        [string]$Serial
    )

    Write-Output "Installing debug APK on $Serial."
    & $script:adbPath -s $Serial install -r -t $Apk 2>&1 | ForEach-Object { Write-Output "$_" }
    if ($LASTEXITCODE -ne 0) {
        throw "adb install failed with exit code $LASTEXITCODE."
    }
    Write-Output "Installed debug APK on $Serial."
}

$ErrorActionPreference = "Stop"

$repositoryRoot = Split-Path -Parent $PSScriptRoot
$androidDirectory = Join-Path $repositoryRoot "android"
$gradleWrapper = Join-Path $androidDirectory "gradlew.bat"
$apkPath = Join-Path $androidDirectory "app\build\outputs\apk\debug\app-debug.apk"
$developerCenterConfigPath = if ([string]::IsNullOrWhiteSpace($ConfigPath)) {
    Join-Path $repositoryRoot "local.config.json"
} else {
    $ConfigPath
}
$originalApplicationId = [Environment]::GetEnvironmentVariable("MWDAT_APPLICATION_ID", "Process")
$originalClientToken = [Environment]::GetEnvironmentVariable("MWDAT_CLIENT_TOKEN", "Process")
$developerCenterConfig = $null
$secureClientToken = $null
$clientTokenPointer = [IntPtr]::Zero
$clientToken = $null
$clientTokenValue = $null

if (-not (Test-Path -LiteralPath $gradleWrapper -PathType Leaf)) {
    throw "Gradle wrapper not found: $gradleWrapper"
}

try {
    if ($UseDeveloperCenterConfig) {
        if (Test-Path -LiteralPath $developerCenterConfigPath -PathType Leaf) {
            $developerCenterConfig = Get-Content -LiteralPath $developerCenterConfigPath -Raw |
                ConvertFrom-Json -ErrorAction Stop
            if ($null -eq $developerCenterConfig -or $developerCenterConfig -is [array]) {
                throw "Developer Center config must contain a JSON object."
            }

            $applicationIdProperty = $developerCenterConfig.PSObject.Properties["MWDAT_APPLICATION_ID"]
            $clientTokenProperty = $developerCenterConfig.PSObject.Properties["MWDAT_CLIENT_TOKEN"]
            if ($null -eq $applicationIdProperty -or $applicationIdProperty.Value -isnot [string]) {
                throw "Developer Center config must contain a string MWDAT_APPLICATION_ID."
            }
            if ($null -eq $clientTokenProperty -or $clientTokenProperty.Value -isnot [string]) {
                throw "Developer Center config must contain a string MWDAT_CLIENT_TOKEN."
            }

            $applicationId = $applicationIdProperty.Value.Trim()
            $clientTokenValue = $clientTokenProperty.Value
            $clientTokenProperty.Value = $null
            Write-Output "Loaded Developer Center configuration from $developerCenterConfigPath."
        } else {
            if (-not [string]::IsNullOrWhiteSpace($ConfigPath)) {
                throw "Developer Center config file not found: $developerCenterConfigPath"
            }

            $applicationId = (Read-Host "Developer Center MWDAT_APPLICATION_ID").Trim()
            $secureClientToken = Read-Host "Developer Center MWDAT_CLIENT_TOKEN" -AsSecureString
        }

        if ([string]::IsNullOrWhiteSpace($applicationId) -or $applicationId -eq "0") {
            throw "A non-zero MWDAT_APPLICATION_ID is required for Developer Center configuration."
        }
        if ($null -ne $clientTokenValue) {
            if ([string]::IsNullOrWhiteSpace($clientTokenValue) -or $clientTokenValue -eq "0") {
                throw "A non-zero MWDAT_CLIENT_TOKEN is required for Developer Center configuration."
            }
            $secureClientToken = ConvertTo-SecureString $clientTokenValue -AsPlainText -Force
            $clientTokenValue = $null
        }
        if ($secureClientToken.Length -eq 0) {
            throw "A non-empty MWDAT_CLIENT_TOKEN is required for Developer Center configuration."
        }

        $clientTokenPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secureClientToken)
        $clientToken = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($clientTokenPointer)
        if ([string]::IsNullOrWhiteSpace($clientToken) -or $clientToken -eq "0") {
            throw "A non-zero MWDAT_CLIENT_TOKEN is required for Developer Center configuration."
        }

        [Environment]::SetEnvironmentVariable("MWDAT_APPLICATION_ID", $applicationId, "Process")
        [Environment]::SetEnvironmentVariable("MWDAT_CLIENT_TOKEN", $clientToken, "Process")
        Write-Output "Building with Developer Center DAT configuration."
    }

    $tasks = @()
    if (-not $SkipTests) {
        $tasks += ":app:testDebugUnitTest"
    }
    $tasks += ":app:assembleDebug"

    Push-Location $androidDirectory
    try {
        & $gradleWrapper @tasks --no-daemon
        if ($LASTEXITCODE -ne 0) {
            throw "Android debug build failed with exit code $LASTEXITCODE."
        }
    }
    finally {
        Pop-Location
    }

    if (-not (Test-Path -LiteralPath $apkPath -PathType Leaf)) {
        throw "Gradle completed without producing the expected APK: $apkPath"
    }

    Write-Output "Debug APK: $apkPath"

    if ($Deploy) {
        $deployedApplicationId = [Environment]::GetEnvironmentVariable("MWDAT_APPLICATION_ID", "Process")
        $deployedClientToken = [Environment]::GetEnvironmentVariable("MWDAT_CLIENT_TOKEN", "Process")
        $hasDeveloperCenterIdentity =
            -not [string]::IsNullOrWhiteSpace($deployedApplicationId) -and $deployedApplicationId -ne "0" -and
            -not [string]::IsNullOrWhiteSpace($deployedClientToken) -and $deployedClientToken -ne "0"
        if (-not $hasDeveloperCenterIdentity -and -not $AllowDeveloperMode) {
            throw "Refusing to install a Developer Mode APK. Pass -UseDeveloperCenterConfig so this install keeps the Meta AI registration, or pass -AllowDeveloperMode to install the Developer Mode build anyway."
        }

        $serial = Resolve-AndroidDeviceSerial -RequestedSerial $DeviceSerial
        Install-DebugApk -Apk $apkPath -Serial $serial
    }
}
finally {
    [Environment]::SetEnvironmentVariable("MWDAT_APPLICATION_ID", $originalApplicationId, "Process")
    [Environment]::SetEnvironmentVariable("MWDAT_CLIENT_TOKEN", $originalClientToken, "Process")

    if ($clientTokenPointer -ne [IntPtr]::Zero) {
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($clientTokenPointer)
    }
    if ($secureClientToken) {
        $secureClientToken.Dispose()
    }
    $developerCenterConfig = $null
    $clientToken = $null
    $clientTokenValue = $null
}
