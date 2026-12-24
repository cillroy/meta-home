# Downloads Cloudflare Access public signing keys onto the Docker host.
# meta-home reads this file and does not fetch it itself.
param(
    [Parameter(Mandatory = $true)]
    [string]$TeamDomain,
    [Parameter(Mandatory = $true)]
    [string]$OutFile
)

$team = $TeamDomain.Trim().TrimEnd('/')
if ($team -notlike 'https://*') {
    $team = "https://$team"
}
if ($team -notlike 'https://*.cloudflareaccess.com') {
    throw "TeamDomain must be a cloudflareaccess.com host"
}

$dir = Split-Path -Parent $OutFile
if ($dir) {
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
}

$uri = "$team/cdn-cgi/access/certs"
Invoke-WebRequest -Uri $uri -OutFile $OutFile
$parsed = Get-Content -Raw $OutFile | ConvertFrom-Json
if (-not $parsed.keys -or $parsed.keys.Count -lt 1) {
    throw "Cloudflare certs response did not include signing keys"
}
Write-Output "Wrote $($parsed.keys.Count) public signing keys to $OutFile"
