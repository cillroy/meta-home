# Meta Home Architecture

## 1. Purpose

This document defines the current system architecture for Meta Home.

Meta Home is a personal-use, voice-first home-control system that connects supported Meta AI glasses to an Android companion application and a small containerized backend that invokes existing Amazon Alexa devices and routines.

The architecture prioritizes:

- narrow security boundaries;
- replaceable vendor integrations;
- capability-driven wearable support;
- identical Docker Compose deployment across supported hosts;
- private multi-platform container distribution;
- simple operations suitable for a personal project.

Locked project decisions belong in `AGENTS.md`. Security policy belongs in `SECURITY.md`.

---

## 2. System Context

```text
Meta AI glasses
      |
      | Meta Wearables DAT / Bluetooth
      v
Meta Home Android app
      |
      | authenticated HTTPS
      v
Cloudflare Access / Tunnel
      |
      v
Docker Compose host
      |
      +-- cloudflared
      |
      +-- meta-home
      |      |
      |      `-- AlexaAdapter
      |              |
      |              v
      +-- alexaproxy
      |        |
      |        v
      |   Amazon Alexa
      |        |
      |   existing devices /
      |   routines / existing
      |   SmartThings linkage
      |
      `-- upgrader (opt-in, private)
```

The mobile application never directly calls alexaproxy.

The public application boundary is Meta Home's HTTP API.

---

## 3. Trust Boundaries

### Boundary A: Wearable to Android

The wearable integration uses the current Meta Wearables Device Access Toolkit and the applicable mobile Bluetooth/audio paths.

The Android application owns wearable session lifecycle, command capture, phrase normalization, user feedback, and the local home-screen pin order.

Current Meta documentation says Wearables DAT integrations operate through sessions and can access supported glasses microphones, speakers, and camera capabilities; Display functionality is exposed for supported Display hardware. Vendor-specific implementation must follow current documentation rather than assumptions embedded in this architecture document.

### Boundary B: Android to Meta Home API

The Android application sends only normalized Meta Home action IDs through authenticated HTTPS.

Example:

```text
spoken phrase
    -> porch_lights_on
    -> POST /v1/actions/execute
```

Natural-language input is not treated as trusted provider execution text.

### Boundary C: Meta Home to alexaproxy

Meta Home performs server-side authorization before calling `AlexaAdapter`.

`AlexaAdapter` isolates provider-specific behavior from the public Meta Home API.

```text
HTTP actionId
    -> action authorization
    -> trusted fixed provider mapping
    -> AlexaAdapter
    -> alexaproxy
```

### Boundary D: Private ACR to Runtime Hosts

Azure Container Registry stores the production container images privately.

The publishing identity has write access to the private registry.

Runtime hosts receive pull-only access where supported by the chosen ACR authorization configuration.

No ACR credentials belong in the repository or images.

---

## 4. Wearable Architecture

Meta Home targets current DAT-compatible Meta AI glasses.

The core design is capability-driven rather than generation-driven:

```text
DAT-supported wearable
        |
        v
capability/session discovery
        |
        +-- voice/audio baseline
        |
        +-- camera capability       optional
        |
        `-- display capability      optional
```

The exact discovery mechanisms and SDK APIs must come from current Meta documentation.

### Compatibility states

Meta Home distinguishes:

```text
Vendor documented
Meta Home target
Meta Home validated
```

A wearable can be vendor-documented without being physically validated for Meta Home.

Detailed status belongs in `docs/COMPATIBILITY.md`.

### Display

Display capability is an enhancement inside the same Meta Home Android application, not a separate Meta Home product.

Do not make the voice/audio baseline depend on a display being present.

---

## 5. Android Architecture

Canonical application ID:

```text
com.cwhateverc.metahome
```

Language:

```text
Kotlin
```

Logical components:

```text
Android application
|
+-- WearableIntegration
|     +-- registration
|     +-- session lifecycle
|     +-- audio interaction
|     `-- capability handling
|
+-- CommandNormalizer
|     `-- phrase -> allow-listed actionId
|
+-- MetaHomeApiClient
|     `-- authenticated HTTPS
|
+-- UserFeedback
|     `-- concise success/failure audio
|
`-- Status
      +-- backend health
      `-- Alexa provider health
```

Provider credentials remain server-side.

ACR publication credentials remain CI-side.

---

## 6. Public API Architecture

Baseline endpoints:

```text
GET  /v1/health
GET  /v1/actions
GET  /v1/devices
POST /v1/actions/execute
```

`GET /v1/devices` returns the Echo speakers available to alexaproxy, not Alexa smart-home devices or groups. When `/admin` has saved a household default, the same response includes that Echo's opaque ID. The Android app uses the phone's saved Echo when one is still online, then the household default, then another online Echo. The server validates a selected Echo ID against the live provider inventory before executing an already allow-listed action. If a request omits `deviceId` and the catalog action has no Echo name, the server uses the household default when one is set.

`GET /v1/actions` returns enabled action IDs, descriptions, and accepted spoken phrases. The Android app uses that server catalog for phrase matching; fixed provider targets remain server-side in `config/actions.json`.

The operator editor is served by `meta-home` at `/admin`. Its authenticated API validates and atomically persists the catalog to the host-mounted configuration file, then swaps the live catalog without restarting the service. The same administrator identity can save a household default Echo, the Alexa unlock voice code, and whether newer server builds install automatically to `config/settings.json`. The admin API reports only whether that code is saved. Management accepts a verified Cloudflare Access user token whose `email` claim matches `META_HOME_ADMIN_EMAIL` and rejects service tokens. Ordinary client endpoints retain their service-token allow-list. Android can read the default Echo ID and cannot write household settings or read the unlock voice code. After a confirmed unlock, Meta Home sends the catalog unlock text together with the stored code as digit words in one alexaproxy `/command`, then reads the Echo reply from `/history`. A rate-limited combined command is retried; a rate-limited history read is retried with a longer pause; a remaining voice-code prompt, a lock that is not responding, or any other provider rejection fails closed. An ordinary command or Echo-list read that Amazon rate-limits is retried the same way. A second execute waits until the current provider conversation finishes. `/admin` can show a short redacted table of recent provider command and history results, including the Cloudflare client ID that sent the command. The table can be filtered by any column with one or more selected values, typed partial matches, suggestions from the current logs, and * or ? wildcards, limited to a From/To time range or a preset such as the last 30 minutes, today, or this week, sorted, and copied. Each column filter and the full filter set can be cleared. Those rows are stored in host `logs/provider-diagnostics.json` when `./logs` is mounted, so they remain after a container recreate. This editor manages explicit actions and Echo speakers; it does not discover Alexa smart-home inventory.

`contracts/openapi.yaml`, once present, is authoritative for the Android/backend contract.

### Request path

```text
Android actionId
      |
      v
Cloudflare
      |
      v
request authentication
      |
      v
schema validation
      |
      v
rate limit
      |
      v
requestId idempotency
      |
      v
action allow-list
      |
      v
AlexaAdapter
```

The backend independently authorizes the action even after Cloudflare authentication succeeds.

---

## 7. Docker Compose Architecture

Canonical services:

```text
services:
  cloudflared
  meta-home
  alexaproxy
  upgrader   (opt-in profile)
```

`compose.yml` lives at repository root.

### cloudflared

Responsibilities:

- maintain outbound Cloudflare Tunnel connectivity;
- route the protected application hostname to Meta Home;
- avoid inbound home-router port forwarding.

### meta-home

Responsibilities:

- health/status;
- API schema validation;
- allow-listed actions;
- request idempotency;
- rate limiting;
- one alexaproxy conversation at a time, with a later command waiting instead of overlapping Amazon calls;
- provider abstraction;
- normalized error handling;
- non-sensitive operational metadata;
- JSON logs on stdout and, when Compose mounts host `./logs`, the same lines in `logs/meta-home.log` so an upgrade can recreate the container without deleting that history.
- `/admin` provider diagnostics persisted in `logs/provider-diagnostics.json` and reloaded after a container recreate.

### alexaproxy

Responsibilities:

- provider session/authentication;
- provider-specific Amazon Alexa interaction.

Rules:

- private Docker network only;
- no direct public Cloudflare route;
- authenticated/runtime state stored persistently outside ephemeral container layers;
- Meta Home starts alexaproxy with `serve --state-dir /data`;
- the named Docker volume `alexaproxy-state` is mounted at `/data`;
- the expected persisted credential file is `/data/credentials.json`;
- unofficial Amazon dependency treated as replaceable.

### upgrader

Opt-in Compose profile. It is not started by a normal `docker compose up`.

Responsibilities:

- list numeric build tags published for both `meta-home` and `meta-home-alexaproxy`;
- pull and recreate those two services when the administrator asks, or when `/admin` settings have automatic updates turned on and a newer shared build is published;
- restore the previous containers if Meta Home does not become healthy;
- after Meta Home is healthy, replace itself with the matching `meta-home-upgrader` tag when that tag is published;
- remove leftover previous/helper containers and older local image tags for Meta Home, alexaproxy, and itself, leaving the tags the running containers use;
- record the installed build in the host's private environment file.

Rules:

- private Docker networks only, with outbound access to the private registry;
- no direct public Cloudflare route;
- the only service that mounts the Docker socket;
- the only service that holds the registry pull identity;
- meta-home calls it only at `http://upgrader:8080`, after the administrator email check for an interactive install, or from the automatic-update loop after that setting is saved;
- does not update `cloudflared`;
- does not replace the `alexaproxy-state` volume.

---

## 8. Container Host Architecture

### Windows

Supported Windows targets:

```text
Windows 10 Pro
Windows 11 Pro
```

Runtime architecture:

```text
Windows 10/11 Pro
      |
Docker Desktop
      |
Linux container engine
      |
WSL 2 preferred
      |
linux/amd64 Meta Home images
```

Meta Home does not currently require native Windows container images.

### Raspberry Pi

```text
Raspberry Pi 64-bit Linux
      |
Docker Engine
      |
Docker Compose
      |
linux/arm64 Meta Home images
```

### Portable Compose design

The host architecture target is:

```text
same compose.yml
same logical image names
same configuration model
        |
        +-- Windows -> linux/amd64
        `-- Pi      -> linux/arm64
```

Host-specific Compose files should not be introduced unless a real technical difference requires them.

---

## 9. Multi-Platform Images

Target platforms:

```text
linux/amd64
linux/arm64
```

Docker multi-platform images contain platform-specific image manifests under one logical image reference. The registry/client can select the variant that matches the host architecture.

Meta Home uses Docker Buildx in CI.

Conceptually:

```text
meta-home:<version>
     |
     +-- linux/amd64
     `-- linux/arm64

meta-home-alexaproxy:<version>
     |
     +-- linux/amd64
     `-- linux/arm64

meta-home-upgrader:<version>
     |
     +-- linux/amd64
     `-- linux/arm64
```

A successful multi-platform build does not replace runtime acceptance testing.

---

## 10. Image Distribution

Hosts choose one of two modes:

```text
Build yourself                     Pull from a registry
---------------                    --------------------
compose/buildx local tags          META_HOME_REGISTRY_LOGIN_SERVER
meta-home:dev, …                   + META_HOME_IMAGE_REF / …
manual rebuild to update           optional /admin upgrader install
```

Supported registry examples: private Azure Container Registry, GHCR, Docker Hub, or another OCI registry. The upgrader lists tags with ACR's tag API for `*.azurecr.io` hosts and the OCI Distribution `/v2/.../tags/list` API otherwise. Registry host and credentials stay in the host `.env`; `/admin` only selects a shared numeric tag from that configured source.

The operator's private ACR production example (identifiers and checklist) remains in `docs/ACR_SETUP.md`:

```text
Resource group: meta-home-rg
Registry: metahome
Login server: myregistry.azurecr.io
```

Distribution model when using a private registry:

```text
CI or local publish
     |
     | authenticated publish identity
     v
Operator-chosen registry (ACR / GHCR / Hub / other)
     |
     +-------------------------------+
     |                               |
     v                               v
Windows 10/11 Pro               Raspberry Pi
Docker Desktop                  Docker Engine
linux/amd64                     linux/arm64
```

---


---

## 12. CI Output Architecture

### Private ACR

Normal deployment source:

```text
meta-home:<version>
meta-home-alexaproxy:<version>
meta-home-upgrader:<version>
```

After a successful publish, each of those repositories keeps only the last 10 numeric build tags, counting the build just published. Older numeric tags and unreferenced child manifests from those builds are deleted.

### Pipeline artifacts

Expected logical artifact groups:

```text
meta-home-build
docker-images-multiarch
test-reports
```

OCI archives and checksums provide build evidence/offline recovery.

They are not the preferred routine deployment path once ACR publication is configured.

---

## 13. Alexa Provider Architecture

```text
MetaHomeAction
      |
      v
ActionAuthorization
      |
      v
AlexaAdapter
      |
      v
AlexaproxyClient
      |
      v
alexaproxy container
      |
      v
Amazon Alexa
```

`AlexaAdapter` is the provider seam.

If alexaproxy becomes unusable because Amazon changes private APIs, replace the adapter implementation rather than rewriting Android, Cloudflare, or the Meta Home public API.

---

## 14. Existing SmartThings Integration

SmartThings is not a direct Meta Home backend dependency in v1.

Supported conceptual path:

```text
Meta Home
    -> Alexa
        -> existing SmartThings-linked device
```

Do not duplicate the device graph unless an explicit future architecture decision requires it.

---

## 15. Cloudflare Architecture

```text
Android / external network
       |
Cloudflare authentication
       |
Cloudflare Tunnel
       |
cloudflared container
       |
meta-home container
```

alexaproxy has no public ingress.

The origin does not trust `CF-Access-Client-Id` after Access is enabled. Cloudflare strips that header. meta-home verifies `Cf-Access-Jwt-Assertion` and allow-lists the service-token client id in `common_name`. Signing keys are a host-refreshed file. meta-home has no Internet path of its own to download them.

Cloudflare credentials and application credentials are never committed to source control.

---

## 16. Security Architecture

Defense in depth:

```text
Cloudflare authentication
        |
        v
Meta Home request validation
        |
        v
rate limiting / idempotency
        |
        v
action allow-list
        |
        v
fixed provider mapping
        |
        v
alexaproxy
```

Security-sensitive physical actions stay disabled for MVP.

Detailed policy belongs in `SECURITY.md`.

---

## 17. Deployment and Update Architecture

Desired routine deployment from `/admin`, once the upgrader profile is running:

```text
administrator selects a shared numeric build, the newest one, or turns on automatic updates
     |
upgrader pulls meta-home and alexaproxy
     |
recreate those two containers
     |
health validation
     |
record the build in the private environment file
     |
replace the upgrader with the same published build
     |
remove leftover containers and older local images
```

The host-side path remains:

```text
select version
     |
docker compose pull
     |
docker compose up -d
     |
health validation
     |
harmless acceptance action
```

Rollback:

```text
select last known-good version
     |
pull
     |
recreate/update
     |
health + acceptance validation
```

Provider persistent state must survive image updates/recreation. Meta Home standardizes that state at `/data` inside the alexaproxy container, persisted by the `alexaproxy-state` volume; the expected saved credential file is `/data/credentials.json`.

---

## 18. Future Extension Points

Future features must fit behind explicit boundaries.

### Camera

Conceptual seam:

```text
CameraProvider
```

Ring-specific future work, if approved:

```text
RingCameraProvider
```

### Display

Display features remain optional wearable capabilities in the existing Android application.

### Natural-language AI

An LLM may eventually assist with phrase interpretation, but it must output an approved internal action ID. It must never bypass the server allow-list or become an arbitrary execution channel.

### Second household

A second household, including one whose operator cannot run a server, is another Compose deployment on its own host. The planned host is a Linux VM on Azure using the same `compose.yml` and the existing ACR images. That deployment has its own Alexa login, action catalog, Cloudflare hostname, and admin email. The same Android app points at that hostname. This is not a multi-tenant service, and it does not share the first house's `alexaproxy` credentials.

Door unlock, garage or gate opening, lock, and garage close are not part of this extension. They stay out until an explicit security review.

---

## 19. Deliberate Non-Goals

Current architecture does not include:

- Home Assistant;
- direct SmartThings cloud API integration;
- Kubernetes/AKS;
- Docker Swarm;
- native Windows-container images;
- public alexaproxy access;
- arbitrary shell execution;
- arbitrary Alexa-text execution from Internet clients;
- unrestricted LLM-driven home actions;
- a multi-tenant service that shares one Alexa login or one action catalog across households.

These require explicit architecture changes.

---

## 20. Architecture Validation

Architecture is not considered validated solely because code builds.

Evidence is tracked through:

```text
docs/COMPATIBILITY.md
tests/ACCEPTANCE.md
```

In particular, validate:

- real provider action execution;
- provider state persistence;
- authenticated external Cloudflare path;
- Android Wi-Fi and cellular operation;
- actual wearable registration/session/audio behavior;
- Windows 10 Pro Docker Desktop runtime;
- Windows 11 Pro Docker Desktop runtime;
- Raspberry Pi ARM64 runtime;
- ACR multi-platform publishing/pulling;
- rollback behavior.

---

## 21. Related Documents

```text
README.md
AGENTS.md
SECURITY.md
docs/COMPATIBILITY.md
docs/IMPLEMENTATION_PLAN.md
docs/IMPLEMENTATION_CHECKLIST.md
docs/DOCKER_DEPLOYMENT.md
docs/ACR_SETUP.md
docs/ALEXAPROXY.md
docs/DEVELOPER_HANDOFF.md
tests/ACCEPTANCE.md
contracts/openapi.yaml
compose.yml
```
