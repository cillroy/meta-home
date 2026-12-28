# Meta Home Docker Deployment

## Purpose

This document defines the operational deployment model for the Meta Home Docker Compose application across Windows 10/11 Pro and Raspberry Pi 64-bit Linux.

The goal is one canonical `compose.yml`, host-configurable image references (local build or operator-chosen registry), and architecture-specific image selection through Docker's multi-platform image model.

## Supported Hosts

### Windows

- Windows 10 Pro
- Windows 11 Pro
- Docker Desktop
- Linux containers
- WSL 2 preferred
- Target image: `linux/amd64`

Native Windows-container images are not required for current Meta Home scope.

### Raspberry Pi

- 64-bit Linux
- Docker Engine
- Docker Compose
- Target image: `linux/arm64`

Windows Server is not a current Meta Home deployment target.

## Canonical Stack

Repository-root `compose.yml` contains the logical services:

```text
cloudflared
meta-home
alexaproxy
```

Rules:

- `compose.yml` is source controlled.
- The same Compose definition is the target for Windows and Raspberry Pi.
- `alexaproxy` remains private to the Docker application network.
- Cloudflare ingress terminates at `meta-home`.
- Provider authentication/runtime state is persisted outside the ephemeral alexaproxy container layer. Meta Home runs alexaproxy with `--state-dir /data` and mounts the `alexaproxy-state` volume at `/data`; upstream stores `credentials.json` in the selected state directory.
- Do not introduce Kubernetes, AKS, Docker Swarm, or another orchestrator without an explicit architecture change.

## Deploy Modes

### Build yourself

Build the images on the host (or CI), tag them locally, and start Compose without a remote registry:

```text
META_HOME_IMAGE_REF=meta-home:dev
ALEXA_PROXY_IMAGE_REF=meta-home-alexaproxy:dev
META_HOME_UPGRADER_IMAGE_REF=meta-home-upgrader:dev
```

Those are the Compose defaults when image refs are unset. Updates are a rebuild and `docker compose up`.

### Pull from a registry

Point the host `.env` at any OCI registry you control (private ACR, GHCR, Docker Hub, or other):

```text
META_HOME_REGISTRY_LOGIN_SERVER=ghcr.io
META_HOME_REGISTRY_NAMESPACE=my-github-user
META_HOME_REGISTRY_API=auto
META_HOME_IMAGE_VERSION=<version>
META_HOME_IMAGE_REF=ghcr.io/my-github-user/meta-home:${META_HOME_IMAGE_VERSION}
ALEXA_PROXY_IMAGE_REF=ghcr.io/my-github-user/meta-home-alexaproxy:${META_HOME_IMAGE_VERSION}
META_HOME_UPGRADER_IMAGE_REF=ghcr.io/my-github-user/meta-home-upgrader:${META_HOME_IMAGE_VERSION}
```

For Docker Hub use `META_HOME_REGISTRY_LOGIN_SERVER=docker.io` and the same namespace pattern. For Azure Container Registry, set the `*.azurecr.io` login server (and optional `ACR_NAME` / `ACR_LOGIN_SERVER` for Azure tooling). The operator's private ACR checklist remains in `docs/ACR_SETUP.md`.

Each production image should provide:

```text
linux/amd64
linux/arm64
```

Runtime credentials and Cloudflare/provider secrets do not belong in `.env.example` or Git.

## Runtime Configuration

Use a non-committed runtime `.env` or equivalent environment configuration.

Preferred non-secret registry identifiers:

```text
META_HOME_REGISTRY_LOGIN_SERVER=<registry-host>
META_HOME_REGISTRY_NAMESPACE=<optional-owner-or-org>
META_HOME_REGISTRY_API=auto
META_HOME_IMAGE_VERSION=<version>
META_HOME_IMAGE_REF=<registry>/<optional-namespace>/meta-home:${META_HOME_IMAGE_VERSION}
ALEXA_PROXY_IMAGE_REF=<registry>/<optional-namespace>/meta-home-alexaproxy:${META_HOME_IMAGE_VERSION}
```

Legacy `ACR_LOGIN_SERVER` / `META_HOME_ACR_*` names still work for existing ACR hosts.

## Pre-Deployment Validation

Before deploying to either host:

- [ ] Docker is running.
- [ ] Host is authenticated to private ACR using the approved runtime pull-access model.
- [ ] Intended image version is known.
- [ ] Runtime environment configuration exists.
- [ ] Secrets are stored outside source control.
- [ ] `alexaproxy-state` is mounted at `/data` and alexaproxy starts with `--state-dir /data`.
- [ ] `docker compose config` succeeds.

## Windows 10/11 Pro Deployment

Docker Desktop should run Meta Home as Linux containers. WSL 2 is preferred where applicable.

Validation checklist:

- [ ] Docker Desktop installed and running.
- [ ] Docker Desktop targets Linux containers.
- [ ] WSL 2 backend selected/preferred where supported.
- [ ] ACR authentication succeeds.
- [ ] `docker compose config` succeeds.
- [ ] Pull succeeds.
- [ ] `linux/amd64` image is selected.
- [ ] Stack starts.
- [ ] Health endpoint succeeds.
- [ ] alexaproxy provider state is available.
- [ ] Harmless real action succeeds.

### Updating images

CI or a local publish step can push versioned images, but it does not update a running host by itself. After the one-time upgrader setup below, the administrator can install a published build from `/admin` without a command line. For ACR hosts that have not enabled remote install, `scripts/Update-MetaHome.ps1` remains the operator path. For GHCR/Docker Hub/other registries, use `docker compose pull` / `up` after `docker login`, or enable the upgrader.

#### Remote install

Remote install is off until the host starts the opt-in `upgrader` service. That service is the only container with the Docker socket and the registry pull identity. It is not on the public ingress network. meta-home reaches it on the internal `control` network, and only after the existing Cloudflare Access email check.

Set `META_HOME_REGISTRY_LOGIN_SERVER` (and optional `META_HOME_REGISTRY_NAMESPACE`) to the registry that already holds `meta-home` and `meta-home-alexaproxy` numeric tags. Preferred credential names are `META_HOME_REGISTRY_USERNAME` and `META_HOME_REGISTRY_PASSWORD`. Legacy `META_HOME_ACR_*` / `ACR_LOGIN_SERVER` names still work. Generate `META_HOME_UPGRADER_TOKEN` on the host as 32 random bytes written in hex. Keep registry credentials and the upgrader token only in the private `.env`.

For the operator's private ACR, create a pull-only token as documented in `docs/ACR_SETUP.md`, then:

```powershell
az acr login --name metahome
docker compose --env-file .env --profile upgrader pull upgrader
docker compose --env-file .env --profile upgrader up -d upgrader meta-home
```

For GHCR or Docker Hub, `docker login` to that registry, ensure the upgrader image ref points at your published upgrader tag, then start the same upgrader profile.

The admin page then shows published build numbers that exist for both Meta Home and alexaproxy repositories. When a newer build is available, the main admin screen shows an update notice as well as the Settings panel. **Install latest** selects the highest of those numbers. Settings can also turn on **Install newer server builds automatically**. That setting stays off until an administrator enables it, is stored in host `config/settings.json`, and uses the same private upgrader. While it is on, Meta Home checks for a newer shared build after startup and about every 15 minutes, then installs that build the same way as **Install latest**. Installing another number pulls that tag for both services, recreates those two containers, and waits until Meta Home is healthy. The previous containers are kept until that check passes, and are put back if it does not. After the new containers are healthy, leftover previous containers are removed and older local image tags for Meta Home, alexaproxy, and the upgrader are removed. The tag each running container is using stays on the host. If `meta-home-upgrader` has that same numeric tag, the upgrader then replaces itself with that tag and cleans up again. The same cleanup and updater sync run when the upgrader starts, and when the installed build is already current. The registry keeps the last 10 numeric build tags, including the newest published build, so one of those older builds can be installed again and pulled back down. The alexaproxy login volume and `cloudflared` are left unchanged. The deployed build number is recorded in the private `.env`, with a timestamped backup beside it.

The first host that still runs an older updater needs one Compose pull/up of the upgrader profile so that later `/admin` installs can keep the updater on the same build. `cloudflared` is still not updated.

#### Operator script (ACR)

Use the operator script after signing in with an identity that can read the ACR repositories. Docker Desktop/Engine must be running, and the deployment directory must contain `compose.yml` and its private runtime `.env` with `META_HOME_REGISTRY_LOGIN_SERVER` or `ACR_LOGIN_SERVER` set to a `*.azurecr.io` host.

From the repository checkout:

```powershell
az login
.\scripts\Update-MetaHome.ps1 -DeploymentDirectory the deployment directory
```

By default, the script selects the highest numeric build tag present in both application repositories, then logs Docker into ACR, pulls those images, recreates the two services, and waits for Meta Home's health check. After the health check passes, it records the build number in the private `.env` and leaves a timestamped backup of the previous file. It does not print or commit that file.

To deploy a specific pipeline build instead:

```powershell
.\scripts\Update-MetaHome.ps1 -DeploymentDirectory the deployment directory -Version 799
```

The override must exist in both repositories. Use `-WhatIf` to resolve and display the selected images without logging Docker into ACR or changing running containers. For non-ACR registries, use Compose pull/up or `/admin` remote install instead of this script.

The script deliberately does not update `cloudflared`; it only deploys the two versioned Meta Home application images. After Meta Home is healthy, it removes older local tags of those images and leaves the installed tag. When the upgrader container is running, its older local tags are removed the same way. The alexaproxy authentication volume is preserved when its container is recreated.

For manual Compose operations, first update the image refs and `META_HOME_VERSION`/`META_HOME_BUILD_ID` in the runtime environment, then run:

```text
docker compose pull
docker compose up -d
```

Verify the resulting state rather than assuming an exit code alone proves the application is healthy.

## Raspberry Pi Deployment

Validation checklist:

- [ ] OS is 64-bit Linux.
- [ ] Docker Engine is running.
- [ ] Docker Compose is available.
- [ ] ACR authentication succeeds.
- [ ] `docker compose config` succeeds.
- [ ] Pull succeeds.
- [ ] `linux/arm64` image is selected.
- [ ] Stack starts.
- [ ] Health endpoint succeeds.
- [ ] alexaproxy provider state is available.
- [ ] Harmless real action succeeds.

Normal update flow after authentication:

```text
docker compose pull
docker compose up -d
```

## Architecture Selection

The image architecture must not be hard-coded in normal Compose configuration if the private ACR manifest correctly provides both target variants.

Target behavior:

```text
same image reference
      |
      +-- Windows Docker Desktop -> linux/amd64
      `-- Raspberry Pi          -> linux/arm64
```

Explicit platform overrides should only be added if testing demonstrates a real need.

## Health Verification

After deployment verify, as applicable:

1. Containers are running.
2. `GET /v1/health` succeeds.
3. Backend reports only non-sensitive operational/version information.
4. Alexa provider reports a usable/authenticated state.
5. One harmless allow-listed action succeeds.
6. Cloudflare route reaches Meta Home. The Windows host path is evidenced in `tests/ACCEPTANCE.md` E3. Repeat this check on any new host.
7. alexaproxy is not publicly exposed.
8. For a lock or unlock test, `docker compose logs meta-home` shows confirmation issued/accepted and the alexaproxy command outcome. Those logs include the action ID. A failed command or history read also includes a redacted provider error. They omit tokens, Echo serials, confirmation IDs, and the unlock voice code. The same JSON lines are also written to host `logs/meta-home.log`, which remains after a container upgrade. `/admin` provider diagnostics are kept in `logs/provider-diagnostics.json`.

Do not report the deployment complete if the container is running but the provider cannot execute the intended action.

## Provider Persistence

alexaproxy authentication/runtime state must survive:

- container restart;
- container recreation;
- image update;
- Compose stack update.

Meta Home explicitly runs alexaproxy with `--state-dir /data` and mounts the named volume `alexaproxy-state` at `/data`. Current upstream documentation shows that alexaproxy stores `credentials.json` in the directory selected by `--state-dir`.

Expected persisted credential path inside the container:

```text
/data/credentials.json
```

## Cloudflare Deployment Boundary

`cloudflared` creates the external path to Meta Home.

Target:

```text
Cloudflare
    -> cloudflared
    -> meta-home
```

Not allowed:

```text
Cloudflare
    -> alexaproxy
```

No inbound router port forwarding is part of the normal Meta Home deployment model.

When Access is enabled, set `META_HOME_ACCESS_TEAM_DOMAIN` and `META_HOME_ACCESS_AUD` in the host `.env`. Refresh the public signing keys from the host, which has Internet access, and mount them into meta-home:

```text
cloudflare/refresh-access-certs.ps1 -TeamDomain <team>.cloudflareaccess.com -OutFile <deploy>\cloudflare\access-certs.json
```

meta-home stays off the egress network. Re-run that refresh if Cloudflare rotates the Access signing keys and authorized requests start failing.

### Remote action catalog administration

The optional `/admin` page is available only when Cloudflare Access verification and `META_HOME_ADMIN_EMAIL` are configured. Set that variable in the deployment host's private `.env` to one administrator email address. The admin page and API accept a verified Cloudflare Access user token whose `email` claim matches that address. Service tokens are rejected even when a token also carries the same email. Android action requests remain restricted by the origin's service-token client allow-list.

Remove `META_HOME_ADMIN_TOKEN` from the host `.env` if it is present. meta-home reads `META_HOME_ADMIN_EMAIL`.

Configure Cloudflare Access so that browser identity can reach the application. If the current Access application admits service tokens only, add a narrowly scoped user identity policy for the administrator email. The origin still rejects every other verified identity, and normal action APIs stay on the service-token allow-list.

The `./config` bind mount is writable so validated catalog changes persist in the host's `config/actions.json` and household settings persist in `config/settings.json`. That settings file can hold the household default Echo, the Alexa unlock voice code, and whether newer server builds install automatically. Keep `config/settings.json` out of Git. The `./logs` bind mount keeps Meta Home and upgrader JSON logs on the host after those containers are recreated. After adding or changing `META_HOME_ADMIN_EMAIL`, recreate the `meta-home` service to apply the environment:

```powershell
docker compose up -d --force-recreate meta-home
```

Then open `https://<your-Meta-Home-host>/admin` in a browser signed in to Cloudflare Access as that email. The catalog loads for that signed-in identity. The same page can save a household default Echo from the current speaker list, the four-digit Alexa unlock voice code, and whether newer server builds install automatically. When a code is saved, the input shows a mask and never displays the digits again. The same page shows recent redacted provider diagnostics in a sortable table with filters that stay on the page, column filters that suggest values from the current logs, allow one or more selections, accept typed partial matches or * and ? wildcards, and can be cleared individually or all at once, and time-range presets such as the last 30 minutes, today, and this week, including the Cloudflare client ID that sent each command, and can copy that table. Import/export uses the same validated JSON catalog as [config/actions.example.json](../config/actions.example.json). alexaproxy currently documents Echo speaker discovery only; this UI does not automatically enumerate Alexa smart-home devices or groups.

On Linux hosts, grant the nonroot Meta Home container user write permission to the mounted `config` directory, `actions.json`, and `settings.json` before enabling browser edits. Grant that same user write permission to the mounted `logs` directory so file logging can start. Keep the provider state volume, config data, and host logs outside the image.

## Host Logs

Docker keeps container stdout only for the life of that container. An `/admin` install, automatic update, `scripts/Update-MetaHome.ps1`, or `docker compose up -d` after a new image recreates `meta-home` and `alexaproxy` and then removes the previous containers, so `docker compose logs` shows only the new containers.

Compose mounts host `./logs` at `/app/logs` in `meta-home`. The server still writes JSON to stdout, and it also appends the same lines to `logs/meta-home.log`. The current file rotates at 10 MiB and keeps five older files (`meta-home.log.1` through `meta-home.log.5`). `/admin` provider diagnostics are stored in `logs/provider-diagnostics.json` and reloaded after a container recreate. If that file is missing, Meta Home rebuilds the recent rows from the host JSON logs. The opt-in upgrader writes `logs/upgrader.log` through the deployment-directory mount at `/deploy`. Those files use the existing redaction rules: action IDs, outcomes, and redacted provider errors may appear; tokens, the unlock voice code, and other secrets must not.

`alexaproxy` and `cloudflared` still use Docker's container logs only.

A published image install from `/admin` copies the running container's mounts, then restores `./logs` at `/app/logs` and `META_HOME_LOG_DIR=/app/logs` when those are missing. The upgrader also creates the host `logs` directory if needed. After this log directory is added to `compose.yml`, the next `/admin` install or a Compose recreate applies the mount. If the directory is missing or not writable, Meta Home continues with stdout only and logs `file logging unavailable`.

```text
logs/meta-home.log
logs/provider-diagnostics.json
logs/upgrader.log
```

Keep host log files out of Git. On Linux, the Meta Home process runs as uid 65532:

```bash
mkdir -p logs
chown 65532:65532 logs
```

## Versioning

Routine deployment should use versioned image references.

Recommended conceptual model:

```text
meta-home:1.0.4
meta-home-alexaproxy:1.0.4
```

The exact versioning convention should be finalized before production automation is considered complete.

Do not rely on `latest` as the only deployment identity.

## Rollback

Rollback procedure:

1. Identify last known-good version/digest.
2. Change runtime image version to the known-good version.
3. Pull the selected images.
4. Recreate/update the stack.
5. Verify `/v1/health`.
6. Verify provider authentication/state.
7. Execute a harmless acceptance action.

Conceptually:

```text
previous version
    -> docker compose pull
    -> docker compose up -d
    -> health
    -> provider health
    -> harmless action
```

## ACR Credential Handling

Runtime hosts should use pull-only access where supported by the configured ACR authorization model.

Prefer separate/revocable host credentials or identities for Windows and Raspberry Pi.

Never place registry credentials in:

- `compose.yml`;
- `.env.example`;
- Dockerfiles;
- image layers;
- Git;
- normal logs;
- pipeline artifacts.

Follow `docs/ACR_SETUP.md` for credential configuration and revocation testing.

## OCI Pipeline Artifacts

CI may retain multi-platform OCI archives and SHA-256 checksums.

These serve as:

- build evidence;
- offline recovery material;
- diagnostic artifacts.

They are not the normal deployment source once private ACR publication is operational.

## Host-Specific Overrides

The default architecture avoids separate files such as:

```text
compose-windows.yml
compose-pi.yml
```

Do not introduce those unless there is a verified host-specific requirement that cannot be cleanly expressed through the canonical configuration.

If required later, document why before adding an override or Compose profile.

## Restart and Recovery Testing

Before a host is considered validated:

- [ ] Restart the Meta Home container.
- [ ] Recreate the Meta Home container.
- [ ] Confirm `logs/meta-home.log` still contains earlier JSON lines after that recreation.
- [ ] Restart/recreate alexaproxy while preserving intended state.
- [ ] Verify provider authentication persists as expected.
- [ ] Restart Docker/host where appropriate.
- [ ] Verify the stack returns to a healthy state.
- [ ] Execute the harmless acceptance action.

## Deployment Failure Behavior

Fail closed when:

- required runtime secrets are missing;
- provider authentication is invalid;
- action configuration is invalid;
- schema validation fails;
- ACR image cannot be pulled;
- required provider state cannot be loaded.

Do not automatically substitute another automation/provider architecture to hide a deployment failure.

## Deployment Acceptance

A host deployment is complete only after applicable items pass in:

```text
docs/COMPATIBILITY.md
tests/ACCEPTANCE.md
```

Build success alone does not establish runtime compatibility.

## Related Documents

```text
README.md
AGENTS.md
SECURITY.md
docs/ARCHITECTURE.md
docs/COMPATIBILITY.md
docs/IMPLEMENTATION_PLAN.md
docs/IMPLEMENTATION_CHECKLIST.md
docs/ACR_SETUP.md
docs/ALEXAPROXY.md
tests/ACCEPTANCE.md
compose.yml
```
