# Meta Home

**Hands-free home automation for Meta AI glasses.**

Meta Home is a personal-use Android application and containerized home service for controlling existing Alexa-connected devices and routines from Meta AI glasses while keeping the phone in your pocket.

The Android client is on [Google Play open testing](https://play.google.com/store/apps/details?id=com.cwhateverc.metahome).

The intended interaction is simple:

1. Start Meta Home from compatible Meta AI glasses.
2. When the ready greeting is on, Haven says "Ready" and then listens. Settings can turn that greeting off.
3. Speak a supported home-control command.
4. The Android app normalizes the phrase to an allow-listed action ID.
5. The phone sends the action through Cloudflare to the Meta Home API. Haven says "Sending" while that happens. If another command is still running, Haven says "One moment" and then sends the waiting command.
6. Meta Home validates the request and passes the approved action through `AlexaAdapter` to the private `alexaproxy` service.
7. Alexa executes the corresponding device command or routine.
8. Meta Home returns a short audible success or failure response.

> **Status:** architecture and implementation stage. Vendor-specific SDK/API behavior must be verified against current documentation during implementation.

---

## Project Goals

- Hands-free home control from currently supported Meta Wearables Device Access Toolkit (DAT) glasses.
- Capability-driven wearable support rather than hard-coded generation logic where current DAT APIs permit it.
- One Android application: `com.cwhateverc.metahome`.
- Kotlin Android implementation.
- Normal operation without taking the phone out of a pocket.
- Work while the phone is on home Wi-Fi or cellular data.
- No phone VPN requirement.
- No inbound home-router port forwarding.
- Reuse the existing Amazon Alexa smart-home ecosystem.
- Continue using SmartThings-linked devices already exposed through Alexa without direct SmartThings cloud API integration in v1.
- Keep the externally accessible API narrow, authenticated, versioned, and allow-listed.
- Keep `alexaproxy` private to the backend container network.
- Portable Docker Compose deployment across Windows 10/11 Pro and Raspberry Pi.
- Private multi-platform container distribution through Azure Container Registry (ACR).
- Preserve normal Meta AI functionality outside the Meta Home interaction.
- Support optional display capabilities within the same product on compatible display-capable glasses.

---

## Wearable Compatibility Strategy

Meta Home targets **current DAT-compatible Meta AI glasses**. The project separates three different concepts:

1. Meta/vendor documentation lists the wearable as supported.
2. Meta Home targets the capabilities exposed by that wearable.
3. Meta Home has physically validated the complete interaction on that wearable.

Do not treat vendor support as proof that Meta Home has been tested on the hardware.

The Android client should prefer capability detection over product-generation checks wherever the current DAT APIs expose the required information.

Conceptual capabilities include:

```text
voice/session interaction
audio input
audio output
camera
display
```

Exact SDK capability names and APIs must come from current Meta documentation.

The operator's Ray-Ban Meta Gen 3 is an explicit physical-validation target before Meta Home claims support for that device.

See `docs/COMPATIBILITY.md` for the compatibility matrix and evidence status.

---

## Canonical Architecture

```mermaid
flowchart TD
    glasses[DAT-compatible Meta AI glasses]
    android[Android phone / Meta Home Android]
    cloudflare[Cloudflare Access / Tunnel]
    tunnel[cloudflared]
    api[meta-home<br/>validation / allow-list]
    adapter[AlexaAdapter]
    proxy[alexaproxy]
    alexa[Amazon Alexa]
    devices[Existing devices, routines,<br/>and SmartThings-linked devices]

    glasses -->|Meta Wearables DAT| android
    android -->|authenticated HTTPS| cloudflare
    cloudflare --> tunnel
    tunnel --> api
    api --> adapter
    adapter --> proxy
    proxy --> alexa
    alexa --> devices
```

The public boundary is the Meta Home API. `alexaproxy` is never the public application endpoint.

---

## Docker Architecture

The backend is a Docker Compose application containing `cloudflared`, `meta-home`, and `alexaproxy`, plus the opt-in private `upgrader`:

```mermaid
flowchart TB
    subgraph host[Docker host]
        cloudflared[cloudflared]
        subgraph app[meta-home]
            adapter[AlexaAdapter]
        end
        subgraph proxy[alexaproxy]
            creds["/data/credentials.json"]
        end
        volume[(alexaproxy-state volume)]
        upgrader[upgrader<br/>opt-in, private]
    end

    cloudflared --> app
    adapter --> proxy
    creds --- volume
    app -.-> upgrader
```

`compose.yml` is committed at the repository root and is the canonical stack definition.

Repository validation checks the committed Compose configuration. It does not dynamically generate the deployment architecture.

Docker Compose is the only runtime orchestrator in current scope. Do not introduce Kubernetes, AKS, Docker Swarm, or another orchestrator without an explicit architecture change.

---

## Supported Docker Hosts

### Windows

Current Windows targets are:

- Windows 10 Pro + Docker Desktop.
- Windows 11 Pro + Docker Desktop.

Meta Home runs as **Linux containers** through Docker Desktop. WSL 2 is the preferred backend where supported.

Windows hosts consume:

```text
linux/amd64
```

Native Windows-container images are not required for the current Meta Home architecture.

### Raspberry Pi

Raspberry Pi uses 64-bit Linux with Docker Engine and Docker Compose and consumes:

```text
linux/arm64
```

The same `compose.yml` and versioned image references are used across Windows Docker Desktop and Raspberry Pi.

---

## Container Image Distribution

Operators can:

1. **Build yourself** — build multi-platform images locally and run Compose with local tags (`meta-home:dev`, …).
2. **Pull from a registry** — point the host `.env` at ACR, GHCR, Docker Hub, or another OCI registry, then pull versioned tags. Optional remote install from `/admin` uses that same host-configured registry.

The operator's private Azure Container Registry remains a supported production example. See `docs/ACR_SETUP.md` for that checklist and `docs/DOCKER_DEPLOYMENT.md` for both deploy modes.

Each production image should provide:

```text
linux/amd64
linux/arm64
```

Security requirements:

- Registry credentials never enter Git, container images, pipeline artifacts, Compose files, or normal logs.
- `/admin` cannot change the registry host or credentials; it only installs allow-listed numeric tags from the preconfigured source. Settings can turn on automatic installs of the newest shared build. A healthy install then updates the updater to that same build when the matching updater image is published, and removes leftover containers and older local copies of those images.

---

## Container Images and CI Artifacts

Preferred routine deployment is versioned images from the operator's chosen registry, or local builds when no registry is used.

CI may also retain OCI image archives and checksums as per-run build evidence/offline recovery artifacts.


Routine host deployment should use versioned ACR image references rather than transferring OCI archives manually.

---


The compiled Android app is **not** published as a binary in GitHub; testers install from [Google Play open testing](https://play.google.com/store/apps/details?id=com.cwhateverc.metahome).

---

## Alexa Integration

The locked v1 provider is `alexaproxy`, isolated behind `AlexaAdapter`:

```mermaid
flowchart LR
    api[Meta Home API] --> allow[Allow-list validation]
    allow --> adapter[AlexaAdapter]
    adapter --> proxy[alexaproxy]
    proxy --> alexa[Amazon Alexa]
```

Provider-specific behavior must not leak into the Android-to-Meta-Home HTTP contract.

`alexaproxy` relies on unofficial/private Amazon APIs and must therefore be treated as replaceable.

Its authentication/runtime state must survive container recreation. Meta Home explicitly runs alexaproxy with `--state-dir /data` and persists that directory with the `alexaproxy-state` Docker volume. alexaproxy stores `credentials.json` in the selected state directory, so the expected persisted credential path inside the container is `/data/credentials.json`.

See `docs/ALEXAPROXY.md`.

---

## SmartThings Position

Meta Home v1 does not directly use the SmartThings cloud API.

Existing SmartThings-linked devices may continue to be controlled through Alexa:

```mermaid
flowchart LR
    home[Meta Home] --> alexa[Alexa]
    alexa --> device[Existing SmartThings-linked device]
```

Direct SmartThings API support requires an explicit architecture change.

---

## Action Security Model

Natural-language input is never forwarded to the backend as an unrestricted Alexa command.

Example:

```mermaid
flowchart TD
    spoken["turn on the porch lights"]
    normalize[Deterministic normalization]
    action[porch_lights_on]
    execute["POST /v1/actions/execute"]
    allow[Server-side allow-list validation]
    mapping[Fixed AlexaAdapter mapping]
    proxy[alexaproxy]

    spoken --> normalize --> action --> execute --> allow --> mapping --> proxy
```

Unknown or ambiguous actions fail closed.

### Managing approved commands

The host-side `config/actions.json` is the source of truth for approved actions, spoken phrases, and fixed Alexa mappings. The Android app receives only enabled action IDs, descriptions, and phrases; provider targets stay on the server.

Open `https://<your-Meta-Home-host>/admin` to use the visual builder for fixed on/off actions or import/export the catalog JSON in the advanced editor. The same page sets the household default Echo, stores the Alexa unlock voice code on the server, shows the running build, and shows recent redacted provider diagnostics in a sortable table with filters that stay on the page, column filters that suggest values from the current logs, allow one or more selections, accept typed partial matches or * and ? wildcards, and can be cleared individually or all at once, and time-range presets such as the last 30 minutes, today, and this week, including the Cloudflare client ID that sent each command. Those rows can be copied and remain after a server update when host `./logs` is mounted. A saved code appears as a mask in that field, and the phone never receives the digits. After the one-time upgrader setup in `docs/DOCKER_DEPLOYMENT.md`, it can install a published build or the newest shared build without a command line. Settings can also turn on automatic installs of newer published builds. That setting stays off until an administrator enables it. Set `META_HOME_ADMIN_EMAIL` in the deployment host's private `.env` to the administrator's email address, and make sure Cloudflare Access permits that browser identity to reach the application. The page and admin API accept a verified Access user token for that email and reject every other identity, including service tokens.

The editor validates the full catalog before saving it atomically to the host-mounted `config/actions.json`. The Android app loads saved changes on its next refresh; no image or app rebuild is needed. The host file can also be edited directly using [config/actions.example.json](./config/actions.example.json) as a reference; restart `meta-home` after manual edits.

This is an explicit action catalog, not automatic Alexa smart-home inventory discovery. The current alexaproxy API lists Echo speakers but does not document listing Alexa lights, switches, or groups, or returning smart-home device state. Define each approved action with a unique ID, unique spoken phrases, and a fixed Alexa target. For an on/off, lock, unlock, open, or close phrase, the app also accepts the other word orders of that same saved name, with or without “the”: “turn on kitchen”, “turn kitchen on”, and “kitchen on” are one command. “Lock the front door” and “front door lock” are one command when that action is enabled. The app never sends arbitrary Alexa text. The visual builder supports on/off commands, and optional lock, unlock, open, and close commands. Each of those directions has its own row toggle, and the expanded row shows spoken phrases for the directions that are turned on. A newer published server build also appears on the main admin screen. It does not claim to provide device-status answers.

The Android home screen shows the glasses connection card at the top of the list, above Commands. The card scrolls out of view as the list moves down, and it returns when the list is scrolled back to the top. Commands groups enabled actions by device above recent commands. Settings can turn the glasses ready greeting on or off. When it is on, Haven says "Ready" after "Hey Meta, open Haven" and then listens. Jump controls move to Commands or Recent commands. Scrolling shrinks the header, jump bar, and command rows. Commands and recent commands show operation icons. A glasses or typed command is added as the newest recent command, and the home screen scrolls that list into view. **See all** opens the full list so you can pin actions, change pin order, run a command, or reset the home view. Pins stay on that phone. Voice commands still match every enabled action, including actions that are not pinned.

Lock, unlock, open, and close stay off until you enable that direction. The first request does not reach Alexa. The glasses ask for yes, and only that confirmation sends the command. Alarm disarm and purchases remain excluded.

See `SECURITY.md`.

---

## Meta Home HTTP API

The Android application sends normalized action IDs.

Core endpoints:

```text
GET  /v1/health
GET  /v1/actions
GET  /v1/devices
POST /v1/actions/execute
```

`GET /v1/devices` lists Alexa Echo speakers that can receive approved commands. It also returns the household default Echo ID when one is saved on `/admin`. It does not enumerate smart-home devices or groups. The Android app uses that default unless the phone has already chosen a different Echo.

The browser editor is served at `/admin`. Its admin endpoints are separate from the Android action API and accept only the configured Access email.

`contracts/openapi.yaml`, when implemented, is the authoritative Android-to-backend HTTP contract.

Example action request:

```json
{
  "requestId": "UUID",
  "actionId": "porch_lights_on",
  "source": "meta-glasses",
  "clientTimestamp": "ISO-8601"
}
```

The health contract should eventually expose non-sensitive version/build information so the Android client and operators can identify the running backend version.

---

## Android Application

Install from [Google Play open testing](https://play.google.com/store/apps/details?id=com.cwhateverc.metahome).

Canonical application package:

```text
com.cwhateverc.metahome
```

Language:

```text
Kotlin
```

Responsibilities:

- current Meta Wearables DAT integration;
- registration/session lifecycle;
- supported voice/audio interaction;
- deterministic command normalization;
- Meta Home HTTPS API client;
- concise audible success/failure feedback;
- backend/provider status;
- a full-screen Play update modal that blocks the rest of the app until the update finishes;
- a grouped command list with See all, pin, order, and reset view;
- capability-gated optional camera/display functionality.

The Android app never receives server-side Amazon/alexaproxy authentication state or ACR publishing credentials.

---

## Cloudflare

Only the Meta Home API is exposed through the Cloudflare application path:

```mermaid
flowchart TD
    internet[Internet / cellular]
    access[Cloudflare Access]
    tunnel[Cloudflare Tunnel]
    cloudflared[cloudflared]
    api[meta-home]
    proxy[alexaproxy<br/>private only]

    internet --> access --> tunnel --> cloudflared --> api
    api --> proxy
```

No inbound router port forward is required for the intended deployment model.

---

## Repository Structure

```mermaid
flowchart TB
    root[meta-home]
    root --> readme[README.md]
    root --> agents[AGENTS.md]
    root --> security[SECURITY.md]
    root --> env[.env.example]
    root --> gitignore[.gitignore]
    root --> compose[compose.yml]
    root --> android[android/<br/>Meta Home Kotlin application]
    root --> server[server/<br/>Dockerfile and Meta Home API source]
    root --> proxy[alexaproxy/<br/>Dockerfile and packaging]
    root --> config[config/<br/>action configuration]
    root --> logs[logs/<br/>host log files]
    root --> contracts[contracts/openapi.yaml]
    root --> cloudflare[cloudflare/<br/>example non-secret configuration]
    root --> docs[docs/]
    root --> tests[tests/ACCEPTANCE.md]
```

---

## Project Documentation

The README is the project navigation hub. Detailed requirements belong in the documents below instead of being duplicated everywhere.

| Document | Purpose |
|---|---|
| `AGENTS.md` | Authoritative locked decisions, AI-agent rules, and stop conditions |
| `SECURITY.md` | Security boundaries, secrets handling, action restrictions, container and ACR controls |
| `docs/IMPLEMENTATION_CHECKLIST.md` | Concise execution order for an AI coding agent |
| `docs/IMPLEMENTATION_PLAN.md` | Detailed phased implementation plan and gates |
| `docs/ARCHITECTURE.md` | System, container, wearable-capability, provider, and registry architecture |
| `docs/COMPATIBILITY.md` | Vendor-documented, targeted, and physically/runtime-validated compatibility |
| `docs/DOCKER_DEPLOYMENT.md` | Compose deployment, host setup, updates, and rollback model |
| `docs/DISTRIBUTION.md` | Play internal testing, GitHub source mirror, and wearable release roles |
| `docs/ACR_SETUP.md` | Private ACR creation, security, CI access, and host pull checklist |
| `docs/ALEXAPROXY.md` | Provider integration, authentication/persistence, and failure policy |
| `docs/DEVELOPER_HANDOFF.md` | Condensed orientation for a new developer or AI coding agent |
| `tests/ACCEPTANCE.md` | Evidence required before a phase or compatibility target is complete |
| `contracts/openapi.yaml` | Authoritative Android-to-Meta-Home HTTP contract when present |
| `compose.yml` | Canonical Docker Compose application definition |
| `.env.example` | Non-secret configuration examples |
| `.gitignore` | Local/generated/secret material excluded from Git |

---

## Local builds

Build artifacts stay on your machine. Do not commit APKs, AABs, or container tarballs (they are gitignored). The signed release app is distributed through [Google Play open testing](https://play.google.com/store/apps/details?id=com.cwhateverc.metahome).

### Android debug APK

From the repository root on Windows:

```powershell
.\scripts\Build-AndroidDebug.ps1
```

Output: `android\app\build\outputs\apk\debug\app-debug.apk`. Pass `-SkipTests` to assemble only, or `-Deploy` to install on a connected device (`adb`). Developer Center / DAT values are covered in `docs/META_DAT.md`.

### Docker containers (build yourself)

`compose.yml` runs local tags by default (`meta-home:dev`, `meta-home-alexaproxy:dev`, `meta-home-upgrader:dev`). Build them from the Dockerfiles, then start the stack:

```bash
docker build -t meta-home:dev server
docker build -t meta-home-alexaproxy:dev alexaproxy
docker build -t meta-home-upgrader:dev upgrader

cp .env.example .env   # then edit secrets / Cloudflare / admin email
docker compose config
docker compose up -d
```

Host setup, registry pulls, and the optional upgrader profile are in `docs/DOCKER_DEPLOYMENT.md`. After Compose mounts host `./logs`, Meta Home keeps `logs/meta-home.log` and `logs/provider-diagnostics.json` across container upgrades. The operator's private ACR checklist is in `docs/ACR_SETUP.md`.

---

## Where Should I Start?

### AI coding agent / developer

```mermaid
flowchart LR
    agents[AGENTS.md] --> checklist[docs/IMPLEMENTATION_CHECKLIST.md]
    checklist --> plan[docs/IMPLEMENTATION_PLAN.md]
    plan --> implement[Implement only the current phase]
    implement --> acceptance[tests/ACCEPTANCE.md]
```

### Operator / infrastructure setup

```mermaid
flowchart LR
    acr[docs/ACR_SETUP.md] --> deploy[docs/DOCKER_DEPLOYMENT.md]
    deploy --> compat[docs/COMPATIBILITY.md]
    compat --> acceptance[tests/ACCEPTANCE.md]
```

### Architecture review

```mermaid
flowchart LR
    readme[README.md] --> architecture[docs/ARCHITECTURE.md]
    architecture --> compat[docs/COMPATIBILITY.md]
    compat --> security[SECURITY.md]
```

### Alexa provider work

```mermaid
flowchart LR
    agents[AGENTS.md] --> alexa[docs/ALEXAPROXY.md]
    alexa --> security[SECURITY.md]
    security --> contract[contracts/openapi.yaml]
    contract --> acceptance[tests/ACCEPTANCE.md]
```

### Meta wearable work

```mermaid
flowchart LR
    agents[AGENTS.md] --> compat[docs/COMPATIBILITY.md]
    compat --> dat[Current Meta DAT documentation / MCP]
    dat --> plan[docs/IMPLEMENTATION_PLAN.md]
    plan --> acceptance[tests/ACCEPTANCE.md]
```

---

## Implementation Order

1. Verify current vendor/runtime assumptions.
2. Prove Docker Compose backend locally.
3. Verify alexaproxy authentication/state persistence.
4. Prove one harmless Alexa-controlled action.
5. Add Cloudflare external access.
6. Implement/test Android without glasses.
7. Integrate current Meta Wearables DAT.
8. Physically validate wearable targets.
9. Publish Android through Google Play internal testing.
10. Validate Windows 10/11 Pro Docker Desktop and Raspberry Pi deployments.
11. Enable optional display/camera features only after the voice-first baseline is stable.

Current step: Phase 7, Meta Wearables DAT integration. The operator reports that the Google Play internal-testing build is installed and commands run (`tests/ACCEPTANCE.md` E10). Google Play distribution is separate from the Meta Wearables Developer Center Beta channel required for DAT voice invocation and speech testing.

Do not advance through a phase gate merely because code compiles. Use `tests/ACCEPTANCE.md` as the completion evidence checklist.

---

## Primary External References

- Meta Home on Google Play: https://play.google.com/store/apps/details?id=com.cwhateverc.metahome
- Meta Wearables Developer documentation: https://wearables.developer.meta.com/
- Meta Wearables MCP: https://mcp.developer.meta.com/wearables
- alexaproxy upstream: https://github.com/akhilcacharya/alexaproxy
- Docker Compose: https://docs.docker.com/compose/
- Docker Desktop WSL: https://docs.docker.com/desktop/features/wsl/
- Azure Container Registry: https://learn.microsoft.com/azure/container-registry/
- Cloudflare Tunnel: https://developers.cloudflare.com/tunnel/

Always verify current vendor documentation before implementing vendor-specific behavior.
