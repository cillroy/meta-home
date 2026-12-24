[CmdletBinding(SupportsShouldProcess = $true, ConfirmImpact = 'Medium')]
param(
    [Parameter()]
    [ValidatePattern('^\d+$')]
    [string]$Version,

    [Parameter()]
    [string]$DeploymentDirectory = (Split-Path -Parent $PSScriptRoot),

    [Parameter()]
    [string]$EnvFile = ".env"
)

$ErrorActionPreference = "Stop"

$DeploymentDirectory = [System.IO.Path]::GetFullPath($DeploymentDirectory)
$composeFile = Join-Path $DeploymentDirectory "compose.yml"
$envFilePath = if ([System.IO.Path]::IsPathRooted($EnvFile)) {
    [System.IO.Path]::GetFullPath($EnvFile)
}
else {
    [System.IO.Path]::GetFullPath((Join-Path $DeploymentDirectory $EnvFile))
}

if (-not (Test-Path -LiteralPath $composeFile -PathType Leaf)) {
    throw "Compose file not found: $composeFile. Set -DeploymentDirectory to the runtime deployment folder."
}
if (-not (Test-Path -LiteralPath $envFilePath -PathType Leaf)) {
    throw "Runtime environment file not found: $envFilePath. Keep its secrets out of Git."
}
if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
    throw "Docker CLI is required. Start Docker Desktop or the Docker Engine before running this script."
}

function Get-DotEnvValue {
    param(
        [Parameter(Mandatory = $true)][string]$Path,
        [Parameter(Mandatory = $true)][string]$Name
    )
    foreach ($line in [System.IO.File]::ReadAllLines($Path)) {
        if ($line -match ("^\s*" + [regex]::Escape($Name) + "\s*=\s*(.*)$")) {
            return $Matches[1].Trim().Trim('"').Trim("'")
        }
    }
    return ""
}

$loginServer = Get-DotEnvValue -Path $envFilePath -Name "META_HOME_REGISTRY_LOGIN_SERVER"
if ([string]::IsNullOrWhiteSpace($loginServer)) {
    $loginServer = Get-DotEnvValue -Path $envFilePath -Name "ACR_LOGIN_SERVER"
}
$namespace = Get-DotEnvValue -Path $envFilePath -Name "META_HOME_REGISTRY_NAMESPACE"
$repoApp = Get-DotEnvValue -Path $envFilePath -Name "META_HOME_REPO_APP"
if ([string]::IsNullOrWhiteSpace($repoApp)) { $repoApp = "meta-home" }
$repoAlexa = Get-DotEnvValue -Path $envFilePath -Name "META_HOME_REPO_ALEXA"
if ([string]::IsNullOrWhiteSpace($repoAlexa)) { $repoAlexa = "meta-home-alexaproxy" }
$acrName = Get-DotEnvValue -Path $envFilePath -Name "ACR_NAME"

if ([string]::IsNullOrWhiteSpace($loginServer)) {
    throw "Set META_HOME_REGISTRY_LOGIN_SERVER (or ACR_LOGIN_SERVER) in $envFilePath for registry updates. For build-yourself deploys, rebuild images locally instead of running this script."
}

function Join-RegistryRepository {
    param([string]$Namespace, [string]$Repository)
    if ([string]::IsNullOrWhiteSpace($Namespace)) {
        return $Repository
    }
    return "$Namespace/$Repository"
}

$appRepository = Join-RegistryRepository -Namespace $namespace -Repository $repoApp
$alexaRepository = Join-RegistryRepository -Namespace $namespace -Repository $repoAlexa
$isAcr = $loginServer -like "*.azurecr.io"

if (-not $isAcr) {
    throw @"
scripts/Update-MetaHome.ps1 currently lists builds through Azure ACR tooling.
Configured registry '$loginServer' is not *.azurecr.io.

For GHCR, Docker Hub, or another OCI registry:
  1. Publish numeric tags for both '$appRepository' and '$alexaRepository'
  2. Set META_HOME_IMAGE_REF / ALEXA_PROXY_IMAGE_REF in the host .env
  3. docker login to that registry, then: docker compose --env-file .env pull meta-home alexaproxy
  4. Or enable the opt-in upgrader and install from /admin

For local build-yourself deploys, rebuild and recreate the Compose stack instead.
"@
}

if ([string]::IsNullOrWhiteSpace($acrName)) {
    $acrName = ($loginServer -split '\.')[0]
}

if (-not (Get-Command az -ErrorAction SilentlyContinue)) {
    throw "Azure CLI is required for ACR updates. Install it and sign in with 'az login' before running this script."
}

& az account show --output none --only-show-errors
if ($LASTEXITCODE -ne 0) {
    throw "Azure CLI is not authenticated. Sign in with 'az login' and retry."
}

function Get-AcrRepositoryTags {
    param([Parameter(Mandatory = $true)][string]$Repository)

    $output = & az acr repository show-tags `
        --name $acrName `
        --repository $Repository `
        --output json `
        --only-show-errors
    if ($LASTEXITCODE -ne 0) {
        throw "Could not list tags for ACR repository '$Repository'. Check your ACR read permissions."
    }

    $json = [string]::Join([Environment]::NewLine, @($output))
    try {
        $tags = ConvertFrom-Json -InputObject $json -ErrorAction Stop
    }
    catch {
        throw "Azure CLI returned invalid JSON while listing ACR repository '$Repository': $($_.Exception.Message)"
    }
    return @($tags | ForEach-Object { [string]$_ })
}

function Remove-SupersededLocalImages {
    param(
        [Parameter(Mandatory = $true)][string]$LoginServer,
        [Parameter(Mandatory = $true)][string]$Repository,
        [Parameter(Mandatory = $true)][string]$KeepTag
    )

    $prefix = "$LoginServer/$Repository"
    $rows = & docker image ls --format "{{.Repository}}`t{{.Tag}}"
    if ($LASTEXITCODE -ne 0) {
        Write-Warning "Could not list local images for $prefix."
        return
    }
    foreach ($row in @($rows)) {
        if ([string]::IsNullOrWhiteSpace($row)) { continue }
        $parts = @($row -split "`t", 2)
        if ($parts.Count -ne 2) { continue }
        $repo = $parts[0].Trim()
        $tag = $parts[1].Trim()
        if ($repo -ne $prefix -or $tag -eq $KeepTag -or $tag -eq "<none>" -or [string]::IsNullOrWhiteSpace($tag)) {
            continue
        }
        try {
            & docker image rm -- "${repo}:${tag}"
            if ($LASTEXITCODE -eq 0) {
                Write-Output "Removed old local image ${repo}:${tag}."
            }
            else {
                Write-Warning "Left local image ${repo}:${tag} on this server."
            }
        }
        catch {
            Write-Warning "Left local image ${repo}:${tag} on this server."
        }
    }
}

$metaHomeTags = @(Get-AcrRepositoryTags -Repository $appRepository)
$alexaProxyTags = @(Get-AcrRepositoryTags -Repository $alexaRepository)

if ([string]::IsNullOrWhiteSpace($Version)) {
    $commonBuilds = @(
        $metaHomeTags |
            Where-Object { ($_ -match '^\d+$') -and ($alexaProxyTags -contains $_) } |
            Sort-Object { [long]$_ } -Descending -Unique
    )
    if ($commonBuilds.Count -eq 0) {
        throw "No shared numeric build tags were found in both registry repositories."
    }
    $selectedVersion = [string]$commonBuilds[0]
}
else {
    $selectedVersion = $Version
    if (($metaHomeTags -notcontains $selectedVersion) -or ($alexaProxyTags -notcontains $selectedVersion)) {
        throw "Build tag '$selectedVersion' must exist in both registry repositories before it can be deployed."
    }
}

$metaHomeImage = "$loginServer/${appRepository}:$selectedVersion"
$alexaProxyImage = "$loginServer/${alexaRepository}:$selectedVersion"
Write-Output "Selected registry build tag: $selectedVersion"
Write-Output "Meta Home image: $metaHomeImage"
Write-Output "alexaproxy image: $alexaProxyImage"

$environmentNames = @(
    "META_HOME_IMAGE_VERSION",
    "META_HOME_IMAGE_REF",
    "ALEXA_PROXY_IMAGE_REF",
    "META_HOME_VERSION",
    "META_HOME_BUILD_ID"
)
$originalEnvironment = @{}
foreach ($name in $environmentNames) {
    $originalEnvironment[$name] = [Environment]::GetEnvironmentVariable($name, "Process")
}

try {
    [Environment]::SetEnvironmentVariable("META_HOME_IMAGE_VERSION", $selectedVersion, "Process")
    [Environment]::SetEnvironmentVariable("META_HOME_IMAGE_REF", $metaHomeImage, "Process")
    [Environment]::SetEnvironmentVariable("ALEXA_PROXY_IMAGE_REF", $alexaProxyImage, "Process")
    [Environment]::SetEnvironmentVariable("META_HOME_VERSION", $selectedVersion, "Process")
    [Environment]::SetEnvironmentVariable("META_HOME_BUILD_ID", $selectedVersion, "Process")

    Push-Location $DeploymentDirectory
    try {
        $resolvedImages = @(& docker compose --env-file $envFilePath config --images)
        if ($LASTEXITCODE -ne 0) {
            throw "Could not resolve Docker Compose configuration."
        }
        if (($resolvedImages -notcontains $metaHomeImage) -or ($resolvedImages -notcontains $alexaProxyImage)) {
            throw "Resolved Compose images do not match selected registry build '$selectedVersion'."
        }

        if (-not $PSCmdlet.ShouldProcess($DeploymentDirectory, "Deploy Meta Home build $selectedVersion")) {
            return
        }

        & az acr login --name $acrName --only-show-errors
        if ($LASTEXITCODE -ne 0) {
            throw "Could not authenticate Docker to ACR '$acrName'."
        }

        & docker compose --env-file $envFilePath pull meta-home alexaproxy
        if ($LASTEXITCODE -ne 0) {
            throw "Docker could not pull the selected images."
        }

        & docker compose --env-file $envFilePath up -d meta-home alexaproxy
        if ($LASTEXITCODE -ne 0) {
            throw "Docker Compose could not start the selected images."
        }

        $metaHomeContainer = [string](& docker compose --env-file $envFilePath ps -q meta-home)
        if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($metaHomeContainer)) {
            throw "Could not find the deployed Meta Home container."
        }
        $runningImage = [string](& docker inspect --format '{{.Config.Image}}' $metaHomeContainer)
        if ($LASTEXITCODE -ne 0 -or $runningImage -ne $metaHomeImage) {
            throw "Meta Home is not running the selected image. Expected '$metaHomeImage', found '$runningImage'."
        }

        $healthDeadline = (Get-Date).AddSeconds(90)
        do {
            $healthStatus = [string](& docker inspect --format '{{.State.Health.Status}}' $metaHomeContainer)
            if ($LASTEXITCODE -ne 0) {
                throw "Could not inspect Meta Home container health."
            }
            if ($healthStatus -eq "healthy") {
                break
            }
            if ($healthStatus -eq "unhealthy") {
                throw "Meta Home container health check failed."
            }
            Start-Sleep -Seconds 2
        } while ((Get-Date) -lt $healthDeadline)

        if ($healthStatus -ne "healthy") {
            throw "Meta Home did not become healthy within 90 seconds (status: '$healthStatus')."
        }

        $alexaProxyContainer = [string](& docker compose --env-file $envFilePath ps -q alexaproxy)
        if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($alexaProxyContainer)) {
            throw "Could not find the deployed alexaproxy container."
        }
        $alexaProxyStatus = [string](& docker inspect --format '{{.State.Status}}' $alexaProxyContainer)
        if ($LASTEXITCODE -ne 0 -or $alexaProxyStatus -ne "running") {
            throw "alexaproxy is not running (status: '$alexaProxyStatus')."
        }

        & docker compose --env-file $envFilePath ps meta-home alexaproxy
        if ($LASTEXITCODE -ne 0) {
            throw "Could not display final container status."
        }
        # Persist the deployed build so a later compose up or reboot keeps it.
        $persistNames = @("META_HOME_IMAGE_VERSION", "META_HOME_VERSION", "META_HOME_BUILD_ID")
        $envBytes = [System.IO.File]::ReadAllBytes($envFilePath)
        $hasBom = ($envBytes.Length -ge 3 -and $envBytes[0] -eq 0xEF -and $envBytes[1] -eq 0xBB -and $envBytes[2] -eq 0xBF)
        $envText = [System.IO.File]::ReadAllText($envFilePath)
        $newline = if ($envText.Contains("`r`n")) { "`r`n" } else { "`n" }
        $envLines = $envText -split "\r?\n"
        $changed = $false
        for ($i = 0; $i -lt $envLines.Count; $i++) {
            foreach ($name in $persistNames) {
                if ($envLines[$i] -match ("^\s*" + [regex]::Escape($name) + "\s*=")) {
                    $replacement = "$name=$selectedVersion"
                    if ($envLines[$i] -ne $replacement) {
                        $envLines[$i] = $replacement
                        $changed = $true
                    }
                }
            }
        }
        if ($changed) {
            $backupPath = "$envFilePath.bak-" + (Get-Date -Format "yyyy-MM-dd-HHmmss")
            Copy-Item -LiteralPath $envFilePath -Destination $backupPath -Force
            $utf8 = New-Object System.Text.UTF8Encoding($hasBom)
            [System.IO.File]::WriteAllText($envFilePath, ($envLines -join $newline), $utf8)
            Write-Output "Saved build $selectedVersion to $envFilePath (previous file backed up to $backupPath)."
        }
        else {
            Write-Output "$envFilePath already records build $selectedVersion."
        }
        try {
            Remove-SupersededLocalImages -LoginServer $loginServer -Repository $appRepository -KeepTag $selectedVersion
            Remove-SupersededLocalImages -LoginServer $loginServer -Repository $alexaRepository -KeepTag $selectedVersion
            $upgraderRepository = Join-RegistryRepository -Namespace $namespace -Repository "meta-home-upgrader"
            $upgraderId = [string](& docker compose --env-file $envFilePath ps -q upgrader)
            if ($LASTEXITCODE -eq 0 -and -not [string]::IsNullOrWhiteSpace($upgraderId)) {
                $upgraderImage = [string](& docker inspect --format "{{.Config.Image}}" $upgraderId.Trim())
                $upgraderPrefix = "$loginServer/${upgraderRepository}:"
                if ($LASTEXITCODE -eq 0 -and $upgraderImage.StartsWith($upgraderPrefix)) {
                    $upgraderTag = $upgraderImage.Substring($upgraderPrefix.Length)
                    if ($upgraderTag -notmatch '@') {
                        Remove-SupersededLocalImages -LoginServer $loginServer -Repository $upgraderRepository -KeepTag $upgraderTag
                    }
                }
            }
        }
        catch {
            Write-Warning "Meta Home is healthy. Older local images could not all be removed."
        }
        Write-Output "Deployment complete. Meta Home build $selectedVersion is healthy."
    }
    finally {
        Pop-Location
    }
}
finally {
    foreach ($name in $environmentNames) {
        [Environment]::SetEnvironmentVariable($name, $originalEnvironment[$name], "Process")
    }
}
