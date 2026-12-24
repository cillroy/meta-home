# Meta Home Developer Handoff

## Purpose

This is the fast orientation guide for a developer or AI coding agent entering the Meta Home repository.

Before implementing anything, read:

```text
AGENTS.md
SECURITY.md
README.md
docs/ARCHITECTURE.md
docs/COMPATIBILITY.md
docs/IMPLEMENTATION_CHECKLIST.md
docs/IMPLEMENTATION_PLAN.md
tests/ACCEPTANCE.md
```

For provider work also read `docs/ALEXAPROXY.md`.
For container/host work read `docs/DOCKER_DEPLOYMENT.md`.
For Azure registry work read `docs/ACR_SETUP.md`.

## Objective

Meta Home gives the operator hands-free control of existing Alexa-connected home devices/routines from DAT-compatible Meta AI glasses through a Kotlin Android application and a small containerized backend.

Target interaction:

```text
Meta AI glasses
-> Android Meta Home
-> authenticated HTTPS
-> Cloudflare
-> Meta Home API
-> AlexaAdapter
-> alexaproxy
-> Amazon Alexa
-> existing device/routine
```

The client sends normalized action IDs rather than unrestricted provider commands.

## Locked Product Decisions

```text
Product: Meta Home
Android package: com.cwhateverc.metahome
Android language: Kotlin
Distribution target: Google Play internal testing
```

Meta Home is one Android app. Optional camera/display behavior belongs behind capability checks rather than separate applications.

## Wearable Strategy

Target current Meta Wearables DAT-compatible glasses.

Prefer capability-driven logic over hard-coded generation checks wherever current DAT APIs support that design.

Baseline:

```text
voice/session
audio input
audio output
```

Optional:

```text
camera
display
```

Do not claim Meta Home validation from a vendor support list alone.

The operator's Ray-Ban Meta Gen 3 is an explicit physical-validation target, but current vendor support/version requirements must be verified before implementation/claims.

## Backend Architecture

Canonical root Compose services:

```text
cloudflared
meta-home
alexaproxy
```

Rules:

- `compose.yml` is the canonical architecture.
- Cloudflare reaches `meta-home`, not alexaproxy.
- alexaproxy is private.
- provider behavior is behind `AlexaAdapter`.
- provider state persists outside ephemeral container layers;
- alexaproxy starts with `serve --state-dir /data`;
- named volume `alexaproxy-state` mounts at `/data`;
- expected persisted credential path is `/data/credentials.json`.
- Docker Compose is the only current orchestrator.
- no Kubernetes/AKS/Swarm.

## Alexa Provider

Initial provider:

```text
alexaproxy
```

Upstream:

```text
https://github.com/akhilcacharya/alexaproxy
```

Treat it as unofficial and replaceable.

Before coding provider calls:

- inspect current upstream README;
- inspect current OpenAPI/self-documentation;
- verify login flow;
- use the Meta Home container convention `serve --state-dir /data`;
- persist `/data` with the named `alexaproxy-state` Docker volume;
- expect the saved provider credential file at `/data/credentials.json`;
- prove one harmless real action.

Do not invent provider endpoints or request formats. The state-directory convention is resolved; runtime persistence still must be tested.

## SmartThings Position

No direct SmartThings cloud API in v1.

Existing path is acceptable:

```text
Meta Home -> Alexa -> existing SmartThings-linked device
```

Do not add another automation platform just to bypass a blocker.

## Public API

Baseline contract:

```text
GET  /v1/health
GET  /v1/actions
POST /v1/actions/execute
```

When present, `contracts/openapi.yaml` is authoritative for the Android/backend contract.

Critical rule:

```text
natural language
-> normalized actionId
-> server allow-list
-> fixed provider mapping
```

No unrestricted public Alexa command execution.

## Security Baseline

- no arbitrary shell execution;
- no arbitrary URL execution;
- no secrets in Git;
- no provider credentials sent to Android;
- Cloudflare authentication plus server action authorization;
- rate limiting;
- request idempotency;
- unknown actions fail closed;
- high-risk actions excluded from MVP;
- alexaproxy private to the backend network.

Read `SECURITY.md` before modifying security behavior.

## Container Platforms

Required production platforms:

```text
linux/amd64
linux/arm64
```

Use Docker Buildx in CI.

Expected images:

```text
meta-home:<version>
meta-home-alexaproxy:<version>
```

Each should expose AMD64 and ARM64 variants when implemented.

## Windows Runtime

Current Windows targets:

```text
Windows 10 Pro
Windows 11 Pro
Docker Desktop
Linux containers
WSL 2 preferred
linux/amd64
```

Do not add native Windows-container builds.

Windows Server is not a current target.

## Raspberry Pi Runtime

```text
64-bit Linux
Docker Engine
Docker Compose
linux/arm64
```

Target one canonical `compose.yml` across Windows and Raspberry Pi.

## Private Azure Container Registry

```text
Resource group: meta-home-rg
Registry name: metahome
Login server: myregistry.azurecr.io
SKU: Basic
Role mode: RBAC Registry + ABAC Repository Permissions
```

Production references:

```text
myregistry.azurecr.io/meta-home:<version>
myregistry.azurecr.io/meta-home-alexaproxy:<version>
```

Requirements:

- anonymous pull disabled;
- registry admin account disabled;
- CI uses a scoped publishing identity;
- runtime hosts use pull-only access where supported;
- no registry credentials in source/images/logs/artifacts.

Follow `docs/ACR_SETUP.md`.


## CI Artifacts

Expected logical artifacts:

```text
meta-home-build
docker-images-multiarch
test-reports
```

Private ACR is the normal deployment source.

OCI archives/checksums remain build evidence/offline recovery material.

## Cloudflare

Expected boundary:

```text
Internet/cellular
-> Cloudflare authentication
-> Cloudflare Tunnel
-> cloudflared
-> meta-home
```

No inbound router port forwarding is part of normal operation.

Never expose alexaproxy through the public application route.

## Implementation Order

Use `docs/IMPLEMENTATION_PLAN.md`; condensed order:

1. Verify vendor/provider/runtime assumptions.
2. Prove alexaproxy authentication and one harmless real action locally.
3. Build local Meta Home backend/Compose stack.
4. Produce AMD64/ARM64 images.
5. Configure/publish to private ACR.
6. Validate Windows Docker Desktop and Raspberry Pi runtimes.
7. Add Cloudflare authenticated external path.
8. Build/test Android without glasses.
9. Integrate current Meta DAT.
10. Physically validate wearables.
11. Harden/recovery/rollback.
12. Add optional camera/display features only after baseline is stable.

## Current DAT Handoff (2026-12-15)

The external path is evidenced in `tests/ACCEPTANCE.md` E3 (2026-12-11, images `:792`): the public hostname, Cloudflare Access, and porch lights on/off from the Windows host. A phone browser without the service token is blocked. Evidence E4 records the debug app on the phone. Evidence E5 is Wi-Fi off. Evidence E6 is Wi-Fi on.

Backend-down feedback is Evidence E7. A bad service token is Evidence E8. Alexa unavailable is Evidence E9. The Play internal-testing build ran commands (Evidence E10), which is separate from the DAT Beta release.

### Confirmed state

- The local debug APK uses `com.cwhateverc.metahome` and Developer Center configuration (`dat_dev_mode=false`).
- The operator reports successful DAT registration and that **“Hey Meta, start Possum”** launches Meta Home.
- Developer Center integration `6.0.0` is **Ready** and published to the **Beta** channel; Voice Invocation is enabled in the project configuration.
- The latest physical log shows `activity_created; voice_invocation=true`, `registration_state=REGISTERED`, and two known devices.
- The same log shows `voice_stream_state=STOPPED` and both `wearable_link_state` values as `DISCONNECTED`. It has no `launch_app_invocation_received`, acknowledgment, device-session start, microphone permission result, Speech start, transcription, phrase match, or action result.
- Meta Home remains at “Connecting to your glasses...”; the operator reports that Meta AI says it cannot send the command. The app never displays “Listening for a supported home command...”.

This is partial physical evidence: DAT registration and voice-triggered app launch work, but invocation handling, Speech, and a harmless action do not yet pass. The DAT `DISCONNECTED` link state means there is no active DAT app-to-wearable link for SDK operations; it does not by itself prove the glasses are disconnected in Meta AI. Do not change backend/action mapping or create a separate Android app based on this evidence.

This interpretation follows Meta DAT Android v1.1 documentation checked 2026-12-15: the [Voice Invocation guide](https://wearables.developer.meta.com/docs/develop/dat/voice-invocations) describes the stream lifecycle; [`SessionState`](https://wearables.developer.meta.com/docs/reference/android/dat/1.1/com_meta_wearable_dat_core_voiceinvocations_types_sessionstate) defines `STOPPED`; [`LinkState`](https://wearables.developer.meta.com/docs/reference/android/dat/1.1/com_meta_wearable_dat_core_types_linkstate) defines `DISCONNECTED`.

### Next diagnostic

The 09:45 capture showed the same stopped stream, and DAT logged `Need android.permission.BLUETOOTH_CONNECT permission` while checking bonded devices. The installed debug APK had that runtime permission denied. After granting it and relaunching, the glasses link reached `CONNECTED` and the voice stream reached `STARTED`. Say **“Hey Meta, start Possum”** again on that same install before rebuilding. A new install must be allowed Nearby devices access before DAT initialization. Keep the current Beta configuration. A successful path should progress through:

```text
voice_stream_state=STARTED
launch_app_invocation_received
launch_app_invocation_acknowledged=true
device_session_state=STARTED
speech_state=STARTED
final_transcription_received
phrase_action_match=true
action_result=accepted
```

Use `docs/META_DAT.md` for the diagnostic interpretation and `tests/ACCEPTANCE.md` Evidence E13 for the recorded test. Do not include the local DAT client token in logs or support requests. If the DAT stream remains stopped while Meta AI reports the glasses connected, provide the sanitized Logcat, Wearables Application ID, DAT SDK version, phone/Meta AI versions, glasses model/firmware, and Beta version to Meta DAT support.

Do not route the tunnel to alexaproxy. Keep optional camera/display work deferred until the voice-first wearable path passes its acceptance checks.

## Testing Discipline

Before advancing a phase:

- run automated tests;
- perform applicable manual/runtime tests;
- update `docs/COMPATIBILITY.md`;
- evaluate `tests/ACCEPTANCE.md`;
- document unresolved assumptions;
- do not mark unchecked criteria complete without evidence.

Compilation alone does not prove compatibility.

## Stop and Escalate

Stop rather than silently redesign if work would require:

- exposing alexaproxy publicly;
- weakening the action allow-list;
- arbitrary public provider commands;
- credentials committed to source;
- invented Meta SDK behavior;
- invented alexaproxy behavior;
- direct SmartThings API integration;
- Home Assistant;
- Kubernetes/AKS/Swarm;
- native Windows containers;
- an unapproved major platform change.

## Key Files

```text
README.md                         project overview/navigation
AGENTS.md                         locked project rules
SECURITY.md                       security policy
compose.yml                       canonical runtime stack
.env.example                      non-secret config examples
.gitignore                        local/secret/generated exclusions

docs/ARCHITECTURE.md             system architecture
docs/COMPATIBILITY.md            evidence/compatibility matrix
docs/IMPLEMENTATION_PLAN.md      detailed phased plan
docs/IMPLEMENTATION_CHECKLIST.md concise implementation checklist
docs/DOCKER_DEPLOYMENT.md        runtime operations
docs/ACR_SETUP.md                ACR operator setup
docs/ALEXAPROXY.md               Alexa provider integration
docs/DEVELOPER_HANDOFF.md        this orientation

contracts/openapi.yaml            authoritative API contract when present
tests/ACCEPTANCE.md              completion evidence
```

## Handoff Completion Format

When handing work back to the operator or another agent, provide:

1. files changed;
2. tests run;
3. results;
4. physical/manual verification;
5. acceptance criteria completed;
6. acceptance criteria still open;
7. vendor behavior verified;
8. remaining risks/assumptions;
9. next recommended step.
