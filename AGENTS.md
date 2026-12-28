# Meta Home Agent Instructions

## Purpose

This file defines the locked project decisions, engineering guardrails, source-of-truth order, and stop conditions for AI coding agents and developers working on Meta Home.

Read this file before making changes.

Do not silently redesign the architecture to work around a failure. Verify assumptions, implement the current phase, run the required tests, and report blockers.

---

## Prime Directive

1. Inspect the existing repository before editing.
2. Read the required project documents.
3. Verify current vendor documentation before implementing vendor-specific behavior.
4. Implement only the current approved phase.
5. Preserve security boundaries and locked architectural decisions.
6. Run relevant automated tests.
7. Perform required manual/physical validation.
8. Check `tests/ACCEPTANCE.md` before moving to the next phase.
9. Report unresolved assumptions instead of inventing APIs, SDK behavior, credentials, or infrastructure.

---

## Canonical Product Identity

```text
Product: Meta Home
Android application ID: com.cwhateverc.metahome
Android language: Kotlin
Android distribution: Google Play internal testing
```

Meta Home is one Android product. Optional wearable capabilities such as camera or display must be capability-gated inside the same product unless the operator explicitly changes this architecture.

---

## Canonical Wearable Strategy

Meta Home targets **current Meta Wearables Device Access Toolkit-compatible Meta AI glasses** rather than a fixed marketing-generation list.

Rules:

- Use current Meta DAT documentation before implementing wearable SDK behavior.
- Prefer capability detection over generation-specific branching wherever the current SDK supports it.
- Treat voice/audio as the baseline Meta Home experience.
- Treat camera/display functionality as optional capabilities.
- Do not claim a wearable is Meta Home validated merely because Meta documents the hardware as DAT-supported.
- Record vendor-documented, Meta Home-targeted, and physically validated status separately in `docs/COMPATIBILITY.md`.
- The operator's Ray-Ban Meta Gen 3 is an explicit physical-validation target before Meta Home claims support for that device.
- Do not invent SDK methods, capability names, lifecycle behavior, permission flows, or invocation behavior.

---

## Canonical Backend Architecture

The backend is a Docker Compose application containing:

```text
cloudflared
meta-home
alexaproxy
upgrader
```

Flow:

```text
Meta Home Android
    -> Cloudflare Access/Tunnel
    -> cloudflared
    -> meta-home
    -> AlexaAdapter
    -> alexaproxy
    -> Amazon Alexa
```

Rules:

- `compose.yml` lives at repository root.
- `compose.yml` is source controlled.
- Repository validation checks Compose; it does not dynamically generate the architecture.
- Cloudflare public ingress terminates at `meta-home`, never `alexaproxy` or `upgrader`.
- `alexaproxy` stays private to the Compose network.
- `upgrader` is opt-in and private. It is the only service with the Docker socket and the registry pull identity. The admin page may ask it to install a numeric tag that exists in both `meta-home` and `meta-home-alexaproxy`. The same administrator can turn on automatic updates in `/admin` settings; `meta-home` then asks the upgrader to install the newest shared numeric tag. Automatic updates stay off until that setting is saved. After Meta Home is healthy on that tag, the upgrader updates itself to the matching `meta-home-upgrader` tag when that tag is published. After a healthy install, and when the upgrader starts, it deletes leftover previous/helper containers and older local images for those repositories and for `meta-home-upgrader`, leaving the tags the running containers are using. Registry tags stay, so an older build can be pulled again. It does not update `cloudflared`.
- Provider-specific logic stays behind `AlexaAdapter`.
- Persist alexaproxy authentication/runtime state outside ephemeral container layers.
- Meta Home standardizes alexaproxy state inside the container at `/data` by starting alexaproxy with `serve --state-dir /data`.
- Mount the named Docker volume `alexaproxy-state` at `/data`.
- The expected persisted credential file is `/data/credentials.json`.
- Do not add Home Assistant unless the operator explicitly changes the architecture.
- Do not directly integrate the SmartThings cloud API in v1.

---

## Supported Container Hosts

Current host targets are:

### Windows

```text
Windows 10 Pro
Windows 11 Pro
```

Runtime:

```text
Docker Desktop
Linux containers
WSL 2 preferred
linux/amd64
```

Rules:

- Do not design native Windows-container images for current scope.
- Do not treat Windows Server as a current deployment target.
- Use the same `compose.yml` and versioned ACR image references used by Raspberry Pi.

### Raspberry Pi

```text
64-bit Linux
Docker Engine
Docker Compose
linux/arm64
```

The same logical multi-platform image reference must work on both host classes.

---

## Container Orchestration Rule

Docker Compose is the only runtime orchestrator in current scope.

Do not introduce:

- Kubernetes;
- AKS;
- Docker Swarm;
- Nomad;
- another orchestration platform;

unless the operator explicitly approves an architecture change.

---

## Multi-Platform Build Rule

Backend/provider images target:

```text
linux/amd64
linux/arm64
```

Use Docker Buildx for multi-platform builds.

Rules:

- Successful compilation is not proof of runtime compatibility.
- AMD64 runtime support requires applicable host acceptance tests.
- ARM64 runtime support requires applicable host acceptance tests.
- Per-run CI may retain multi-platform OCI image-layout archives and SHA-256 checksums.
- Operators may either build images locally or pull versioned images from a registry they configure.

---

## Image Distribution

Meta Home supports two host deploy modes:

```text
1. Build yourself
   docker buildx / compose build -> local tags (meta-home:dev, …) -> compose up

2. Pull from a registry you choose
   ACR, GHCR, Docker Hub, or another OCI registry
   Host .env sets META_HOME_REGISTRY_LOGIN_SERVER + image refs
   Optional upgrader installs shared numeric tags from that registry via /admin
```

Rules:

- Image refs come from the host `.env` (`META_HOME_IMAGE_REF`, `ALEXA_PROXY_IMAGE_REF`, `META_HOME_UPGRADER_IMAGE_REF`).
- Compose defaults are local tags for build-yourself deploys; they are not a locked public registry.
- Registry login server, namespace, and repository names are host configuration (`META_HOME_REGISTRY_*`).
- `/admin` may install a numeric tag from the preconfigured registry only. It must not change the registry host, image source, or credentials. Automatic updates, when enabled in `/admin` settings, use that same preconfigured registry and the private upgrader. After a healthy install, that upgrader updates itself to the matching published `meta-home-upgrader` tag.
- Do not store registry credentials in Git.
- Do not store registry credentials in `compose.yml`.
- Do not store registry credentials in `.env.example`.
- Do not bake registry credentials into container images.
- Do not expose registry credentials in logs or pipeline artifacts.
- Use versioned/immutable deployment references rather than relying solely on `latest`.
- After a successful ACR publish of Meta Home images, keep only the last 10 numeric build tags in `meta-home`, `meta-home-alexaproxy`, and `meta-home-upgrader`, counting the build just published.

The operator's private Azure Container Registry remains a supported production example. Its identifiers and operator checklist live in `docs/ACR_SETUP.md`. Other operators may use GHCR, Docker Hub, or another private registry without changing application code.

---


---


---

## Alexa Provider Rule

The locked v1 provider is `alexaproxy` behind `AlexaAdapter`.

```text
Meta Home API
    -> server action authorization
    -> AlexaAdapter
    -> alexaproxy
    -> Amazon Alexa
```

Rules:

- Treat alexaproxy as unofficial and replaceable.
- Verify current upstream behavior before coding provider-specific details.
- Inspect current upstream API/OpenAPI documentation when available.
- Never expose arbitrary alexaproxy execution directly to Internet/mobile clients.
- Provider authentication remains server-side.
- A lost/expired provider login fails closed.
- Normalize provider errors before returning them through the Meta Home API.

Read `docs/ALEXAPROXY.md` before provider work.

---

## Action Security Model

Internet/mobile clients send normalized allow-listed `actionId` values.

They do **not** send arbitrary Alexa commands for execution.

Example:

```text
spoken phrase
    -> deterministic normalization
    -> porch_lights_on
    -> server allow-list
    -> fixed provider mapping
    -> alexaproxy
```

Rules:

- Unknown actions fail closed.
- Ambiguous input is not converted into arbitrary provider text.
- Server-side authorization is required even after Cloudflare authentication.
- Implement rate limiting.
- Implement request idempotency.
- Provider failure cannot be reported as success.

The operator approved lock, unlock, open, and close on 2026-12-16. Each one is off until enabled in the server catalog, and Alexa runs only after a spoken yes. See `SECURITY.md`.

MVP still excludes:

- alarm disarm;
- purchases/payments;
- other high-risk physical actions unless explicitly approved later.

Read `SECURITY.md` before changing action behavior.

### Action Catalog Administration

- The initial management UI is hosted by `meta-home` at `/admin`; Android remains a catalog consumer. The same page can save a household default Echo and whether newer server builds install automatically. Android reads that default and may still choose a different Echo on the phone.
- The admin API requires a verified Cloudflare Access user token whose `email` claim matches the host-configured `META_HOME_ADMIN_EMAIL`. Service tokens are rejected.
- Catalog import/save must validate the allow-list and update the host-mounted config atomically. Provider targets never go to normal mobile clients.
- Do not claim automatic Alexa smart-home inventory discovery: the currently verified alexaproxy API lists Echo speakers only.

---

## Cloudflare Rule

Cloudflare provides remote ingress to the Meta Home application API.

Rules:

- No inbound router port forwarding for normal operation.
- Do not expose alexaproxy through the public application hostname.
- Keep Android/client credentials revocable.
- Do not commit Cloudflare credentials to source control.
- Server action authorization remains mandatory even if Cloudflare authentication succeeds.

---

## SmartThings Rule

No direct SmartThings cloud API integration in v1.

Allowed existing flow:

```text
Meta Home
    -> Alexa
       -> SmartThings-linked device already available through Alexa
```

Do not add paid/direct SmartThings API integration unless the operator explicitly changes scope.

---

## API Contract Rule

`contracts/openapi.yaml`, once present, is the authoritative Android-to-Meta-Home HTTP contract.

Expected baseline endpoints:

```text
GET  /v1/health
GET  /v1/actions
POST /v1/actions/execute
```

Do not casually introduce breaking Android/backend contract changes.

The health contract should eventually expose non-sensitive version/build metadata for operational compatibility checks.

---

## Source-of-Truth Order

Use this order when project material conflicts:

1. Current vendor documentation for vendor APIs, SDKs, runtime behavior, and service capabilities.
2. `AGENTS.md` for locked project decisions.
3. `SECURITY.md` for security rules.
4. `contracts/openapi.yaml` for the Android/backend contract when present.
5. `docs/ARCHITECTURE.md` for system architecture.
6. `docs/COMPATIBILITY.md` for validated targets/status.
7. `docs/IMPLEMENTATION_CHECKLIST.md` for execution order.
8. `docs/IMPLEMENTATION_PLAN.md` for detailed phases.
9. `docs/ALEXAPROXY.md` for provider specifics.
10. `docs/DOCKER_DEPLOYMENT.md` for host/deployment operations.
11. `docs/ACR_SETUP.md` for private ACR (the operator production example) operator setup.
12. `tests/ACCEPTANCE.md` for completion evidence.
13. `docs/DEVELOPER_HANDOFF.md` for orientation.
14. `README.md` for overview/navigation.

If a lower-priority document conflicts with a higher-priority source, correct the lower-priority document rather than silently following it.

---

## Required Reading Before Editing

At minimum, an implementation agent must read:

```text
AGENTS.md
SECURITY.md
README.md
docs/IMPLEMENTATION_CHECKLIST.md
docs/IMPLEMENTATION_PLAN.md
docs/ARCHITECTURE.md
docs/COMPATIBILITY.md
tests/ACCEPTANCE.md
```

Also read when relevant:

```text
docs/ALEXAPROXY.md       Alexa/provider work
docs/DOCKER_DEPLOYMENT.md container/host work
docs/ACR_SETUP.md         Azure registry/deployment work
contracts/openapi.yaml    API/client/backend work
```

---

## Verification Rules

Before coding vendor integrations:

- verify current documentation;
- identify the exact supported API/version;
- identify authentication and permissions requirements;
- identify relevant hardware/runtime requirements;
- identify current limitations;
- do not infer missing vendor behavior.

If current documentation cannot establish a required behavior, report the gap.

---

## Physical Validation Rules

Do not mark wearable or host compatibility as complete based only on compilation, emulation, or vendor documentation.

Physical/runtime validation must be recorded in `docs/COMPATIBILITY.md` and backed by relevant `tests/ACCEPTANCE.md` checks.

Examples include:

- wearable registration/session behavior;
- voice/audio behavior;
- real harmless home action;
- Android Wi-Fi/cellular operation;
- Windows Docker Desktop runtime behavior;
- Raspberry Pi runtime behavior;
- ACR platform selection;
- provider login persistence after container recreation.

---

## Stop Conditions

Stop implementation and report the issue if completing the current task would require any of the following without explicit approval:

- exposing alexaproxy publicly;
- weakening the action allow-list;
- allowing arbitrary shell execution;
- allowing arbitrary public Alexa-text execution;
- hard-coding secrets;
- committing credentials;
- inventing Meta SDK methods;
- inventing alexaproxy/Amazon API behavior;
- adding direct/paid SmartThings API integration;
- adding Home Assistant;
- adding Kubernetes, AKS, Docker Swarm, or another orchestrator;
- adding native Windows-container builds;
- adding an additional major application/platform solely to bypass a blocker;
- claiming wearable compatibility without required evidence;
- claiming Windows/Raspberry Pi support without runtime evidence;
- marking a failed vendor dependency as working by substituting an unapproved architecture.

---

## Required Phase Completion Report

Before advancing a phase, report:

1. Files changed.
2. Tests executed.
3. Test results.
4. Manual/physical verification completed.
5. Acceptance items passed.
6. Acceptance items still open.
7. Vendor behavior verified.
8. Vendor behavior not yet verified.
9. Remaining risks/assumptions.
10. Any stop condition encountered.

Do not mark unchecked acceptance criteria complete without evidence.

---

## Change Discipline

When modifying the project:

- preserve unrelated working behavior;
- prefer small reviewable changes;
- update documentation when architecture/operations change;
- update acceptance criteria when externally observable requirements change;
- keep examples non-secret;
- do not convert placeholders into fabricated real values;
- do not remove safety constraints for convenience;
- do not silently broaden scope.

The operator's explicit architecture decisions override prior project preferences unless they conflict with current vendor/runtime reality or security requirements; in that case, stop and report the conflict.
