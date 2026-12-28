# Meta Home Implementation Plan

## Purpose

Build Meta Home in verified phases, proving the smallest safe end-to-end path before expanding wearable features or automation scope.

## Phase 0 - Verify Dependencies

- [ ] Review current Meta Wearables DAT Android documentation.
- [ ] Confirm the physical glasses used for testing and current firmware/app requirements.
- [ ] Verify alexaproxy's current upstream API, authentication, and persistent-state behavior.
- [ ] Verify one harmless existing Alexa device/routine can be controlled through alexaproxy.
- [ ] Confirm Windows 10/11 Pro Docker Desktop Linux-container requirements.
- [ ] Confirm Raspberry Pi is running 64-bit Linux with Docker Engine/Compose.
- [ ] Confirm private ACR configuration and access model.

**Gate:** Do not build around an unverified vendor/provider assumption.

## Phase 1 - Local Container Backend

Implement the repository-root `compose.yml` stack:

```text
cloudflared
meta-home
alexaproxy
```

Initial backend work:

- [ ] Implement `GET /v1/health`.
- [ ] Implement action configuration/allow-list.
- [ ] Implement `AlexaAdapter`.
- [ ] Implement alexaproxy client behind the adapter.
- [ ] Implement one harmless action.
- [ ] Persist alexaproxy provider/authentication state.
- [ ] Add request validation, idempotency, bounded timeouts, and normalized errors.
- [ ] Add container healthchecks once actual service health endpoints/commands exist.

**Gate:** prove `Meta Home -> AlexaAdapter -> alexaproxy -> Alexa -> harmless real device/routine` locally.

## Phase 2 - Multi-Platform Containers

Target:

```text
linux/amd64
linux/arm64
```

- [ ] Create/verify `server/Dockerfile`.
- [ ] Create/verify `alexaproxy/Dockerfile`.
- [ ] Ensure Dockerfiles work with Buildx target platforms.
- [ ] Build Meta Home for AMD64 and ARM64.
- [ ] Build alexaproxy for AMD64 and ARM64.
- [ ] Retain OCI image archives/checksums in CI.

**Gate:** both architectures build successfully. Runtime support remains unvalidated until host testing.

## Phase 3 - Private Azure Container Registry

Locked ACR:

```text
Resource group: meta-home-rg
Registry: metahome
Login server: myregistry.azurecr.io
SKU: Basic
```

- [ ] Confirm anonymous pull is disabled.
- [ ] Confirm admin account is disabled.
- [ ] Configure pipeline non-secret ACR identifiers/enable flag.
- [ ] Grant the selected ABAC-compatible repository publication permissions.
- [ ] Push versioned multi-platform `meta-home` image.
- [ ] Push versioned multi-platform `meta-home-alexaproxy` image.
- [ ] Inspect published manifests for AMD64 and ARM64.
- [ ] Keep OCI pipeline artifacts independently available.

**Gate:** private multi-platform images are published and inspection confirms both target platforms.

Follow `docs/ACR_SETUP.md`.

## Phase 4 - Runtime Host Validation

### Windows 10/11 Pro

- [ ] Docker Desktop installed/running.
- [ ] Linux containers selected.
- [ ] WSL 2 preferred/validated where used.
- [ ] Authenticate to private ACR with runtime pull access.
- [ ] `docker compose pull` selects `linux/amd64`.
- [ ] `docker compose up -d` succeeds.
- [ ] Health checks pass.
- [ ] alexaproxy provider state persists through recreation/update.
- [ ] Harmless real action succeeds.

### Raspberry Pi

- [ ] 64-bit Linux confirmed.
- [ ] Docker Engine/Compose available.
- [ ] Authenticate to private ACR with runtime pull access.
- [ ] `docker compose pull` selects `linux/arm64`.
- [ ] `docker compose up -d` succeeds.
- [ ] Health checks pass.
- [ ] provider state persists.
- [ ] harmless real action succeeds.

**Gate:** the same canonical `compose.yml` works on the intended host classes.

## Phase 5 - Cloudflare Remote Access

- [x] Configure stable named Cloudflare Tunnel.
- [x] Route only Meta Home API through cloudflared.
- [x] Keep alexaproxy private.
- [x] Configure Cloudflare authentication/access boundary.
- [x] Configure the client credential using an appropriate secure Android storage strategy.
- [x] Verify unauthenticated requests fail.
- [x] Verify authenticated remote requests succeed.
- [x] Verify cellular access.
- [x] Verify no inbound router port forwarding is required.

**Gate:** harmless action succeeds using the external authenticated path. Evidenced from the Windows host in `tests/ACCEPTANCE.md` E3 (image `:792`), the phone app in Evidence E4, cellular in Evidence E5, and home Wi-Fi in Evidence E6. Phase 5 checks are complete.

## Phase 6 - Android Without Glasses

Canonical application:

```text
com.cwhateverc.metahome
Kotlin
```

- [ ] Implement `MetaHomeApiClient` from `contracts/openapi.yaml`.
- [ ] Implement deterministic phrase-to-action normalization.
- [ ] Implement backend/provider status.
- [ ] Implement concise TTS/audio success and failure feedback.
- [x] Test Wi-Fi.
- [x] Test cellular.
- [x] Test authentication errors.
- [x] Test backend unavailable.
- [x] Test Alexa provider unavailable/authentication-required.
- [x] Configure and publish through the Google Play internal testing path.

**Gate:** Android can execute the complete harmless action path without glasses on Wi-Fi and cellular.

## Phase 7 - Meta Wearables DAT

Meta Home targets current DAT-compatible Meta AI glasses using a capability-driven model.

- [x] Re-check current Meta DAT Android docs immediately before implementation.
- [x] Implement registration/discovery/session lifecycle using current APIs.
- [x] Implement supported microphone/audio path using DAT Speech.
- [x] Route normalized commands through the existing Android API client.
- [x] Route confirmation feedback through Android text-to-speech.
- [x] Implement session pause/resume/termination behavior.
- [x] Do not hard-code generation-specific logic unless the current SDK requires it.

**Gate:** physical wearable executes the harmless end-to-end action reliably. Developer Center Beta setup and voice-triggered app launch are now evidenced; DAT stream readiness, speech, action execution, and remaining physical checks are still open.

**Current evidence (2026-12-15):** Developer Center version 6.0.0 is Ready and published to Beta. The operator reports registration succeeds and “Hey Meta, start Possum” launches the local debug APK. The latest capture then shows `voice_stream_state=STOPPED` and two `wearable_link_state=DISCONNECTED` values, with no invocation acknowledgment or Speech events. The phase gate remains open; see `tests/ACCEPTANCE.md` Evidence E13.

## Phase 8 - Physical Compatibility Validation

Track evidence in `docs/COMPATIBILITY.md`.

Priority:

- [ ] the operator's Ray-Ban Meta Gen 3: verify current vendor support requirements.
- [ ] Register/connect on physical hardware.
- [ ] Validate invocation/session behavior.
- [ ] Validate audio input/output.
- [ ] Validate phone locked/in pocket.
- [ ] Validate Wi-Fi.
- [ ] Validate cellular.
- [ ] Confirm normal Meta AI remains functional outside Meta Home.

Other DAT-compatible glasses are not marked Meta Home validated until physically tested.

## Phase 9 - Hardening

- [ ] Server-side rate-limit tests.
- [ ] Request idempotency tests.
- [ ] Unknown/ambiguous action fail-closed tests.
- [ ] Cloudflare credential rotation/revocation.
- [ ] ACR runtime credential revocation tests.
- [ ] alexaproxy authentication expiration/recovery tests.
- [ ] Container restart/recreate recovery.
- [ ] Windows host restart recovery.
- [ ] Raspberry Pi restart recovery.
- [ ] ACR rollback using a prior version.
- [ ] Audit logs exclude secrets.
- [ ] Review dependency/container vulnerabilities using an approved tool before broader use.

## Phase 10 - Optional Capabilities

Only after the voice-first baseline is stable.

### Camera

- [ ] Verify current DAT camera capability on target hardware.
- [ ] Add camera functionality behind a provider/capability boundary.
- [ ] Do not make baseline home control depend on camera availability.

### Display

- [ ] Verify current DAT Display capability and requirements.
- [ ] Add Display functionality inside the same Meta Home Android app.
- [ ] Keep voice/audio baseline operational without Display.

### Natural-language AI

If introduced later:

```text
natural language -> proposed internal actionId -> server allow-list
```

An LLM never bypasses the server allow-list.

## Later plans

These are recorded next steps. They are not current implementation work.

### Second household on its own Azure VM

Another household cannot run a server. That house gets its own copy of this stack. It does not become a multi-tenant service, and it does not share the operator's Alexa login, catalog, or tunnel.

- [ ] Provision a Linux VM on Azure with Docker Engine and Docker Compose, `linux/amd64`.
- [ ] Run the same `compose.yml` and pull the existing versioned ACR images.
- [ ] Give that VM its own `alexaproxy-state` volume and `/data/credentials.json` for his Amazon account.
- [ ] Give it its own `config/actions.json`.
- [ ] Give it its own Cloudflare tunnel and hostname. Public ingress still terminates at `meta-home`.
- [ ] Set `META_HOME_ADMIN_EMAIL` to his administrator address.
- [ ] Install the same Android app on his phone and point it at his hostname.
- [ ] Confirm his Meta account is allowed to launch Possum. That Developer Center or Play testing step is not verified yet.
- [ ] Prove one harmless action on his Echo before any other use.
- [ ] Keep Kubernetes, AKS, and a shared catalog out of this deployment.

### Lock, unlock, and garage commands

Not approved to build. Door unlock and garage or gate opening stay excluded until the operator explicitly accepts a security review. `alexaproxy` can send a fixed sentence as if spoken; this stack has no separate lock or garage API, and Alexa behavior for those sentences is unverified. The builder and phrase matcher only support on/off. Lock and garage close are unimplemented too.

### Admin provider diagnostics

The operator asked to build this after the 2026-12-23 unlock logs. The panel, redacted history 502 logging, history 429 backoff, and a Copy control for the redacted list are implemented in source. Live `/admin` verification is still open.

The 8:18 PM CT unlock on build 874 sent the unlock phrase successfully. Every following `GET /history` returned 502, so Meta Home never saw the Echo voice-code prompt and never submitted the saved code. A later Compose-network check showed the history failure is Amazon `history API error 429`, with an HTML automated-access rate-limit page. On build 874, `meta-home` logged `alexaproxy history failed` only when the history HTTP call itself failed, so those 502 responses left no Meta Home history-error line.

- [x] Keep a short list of recent provider calls in `meta-home`: time, action ID, Cloudflare client ID, call type (`command` or `history`), HTTP status, and a redacted provider error.
- [x] Persist that list in host `logs/provider-diagnostics.json` and reload it after a container recreate.
- [x] Show that list on `/admin` behind the existing administrator Cloudflare Access check.
- [x] Omit command text, Alexa replies, utterances, Echo serials, tokens, and the unlock voice code.
- [x] Keep alexaproxy private. Do not add a Cloudflare route to alexaproxy, and do not give `meta-home` the Docker socket.
- [x] Log a redacted history provider error when `GET /history` fails, using the same four-digit and digit-word redaction already used for failed commands.
- [x] Treat `history API error 429` as a rate limit and back off during unlock history reads.
- [x] Copy the redacted provider diagnostics list from `/admin`.
- [x] Show those diagnostics as a filterable, sortable table on `/admin`.
- [x] Filter that table by any column, and choose a From/To date and time range.
- [x] Keep those filters in frame on desktop and phone, with time-range presets for the last 30 minutes, last hour, today, yesterday, and this week.
- [x] Let each column filter be typed, suggest values from the current logs, and match partial text or * and ? wildcards.
- [x] Let each column filter select one or more current values, and clear one filter or every filter.

### Host log files

Container stdout is deleted when an upgrade recreates `meta-home`. Compose mounts host `./logs`, and Meta Home appends the same redacted JSON lines to `logs/meta-home.log`. `/admin` provider diagnostics are stored in `logs/provider-diagnostics.json`. The upgrader appends install lines to `logs/upgrader.log`. After a healthy `/admin` install, the upgrader replaces itself with the matching published updater tag and removes leftover previous/helper containers plus older local images. Host `meta-home.log` persistence was verified on the deployment host on 2026-12-27. Live `/admin` diagnostics persistence still needs a published build that includes the reload.

- [x] Keep Meta Home JSON logs on the host across container recreation, with size rotation.
- [x] Keep the same secret-redaction rules for those host files.
- [x] Make an `/admin` image install restore the `./logs` mount and `META_HOME_LOG_DIR` when the previous container was missing them.


## Versioning and Rollback

Before routine deployment:

- [ ] Establish an application/container version convention.
- [ ] Publish versioned image tags.
- [ ] Record image digest where useful.
- [ ] Avoid depending exclusively on `latest`.
- [ ] Keep the last 10 published numeric ACR builds for practical rollback, including the newest build.

Rollback model:

```text
select last known-good version
-> docker compose pull
-> docker compose up -d
-> /v1/health
-> harmless acceptance action
```

## Completion Discipline

At each phase boundary:

1. list files changed;
2. list tests executed;
3. record results;
4. record manual/physical validation;
5. update `docs/COMPATIBILITY.md` when applicable;
6. update `tests/ACCEPTANCE.md` evidence;
7. identify remaining assumptions/risks;
8. do not mark unchecked criteria complete without evidence.

## Current Recommended Starting Point

The Windows external path is done. Evidence is `tests/ACCEPTANCE.md` E3 (2026-12-11, images `:792`): Cloudflare Access, the named tunnel, and porch lights on/off through the public hostname. A phone browser without the service token receives Cloudflare 403. The operator ran the debug app on the phone the same day and reported that it worked (`tests/ACCEPTANCE.md` E4). Raspberry Pi runtime is still open.

The operator reports that the Play internal-testing build is installed and commands run (Evidence E10). The recorded report does not include build number, network type, or exact action. Phase 7 is in progress. Physical Beta registration and voice-triggered app launch are confirmed. Evidence E13 recorded an early stream failure. Later the same day, Evidence E15 recorded a locked phone with the screen off: “Hey Meta, start Possum,” then “turn on kitchen,” and the operator reported that it worked.

The next planned work is a second single-house Azure VM for another household, under Later plans. Do not start that deployment, and do not add lock, unlock, or garage commands, until the operator asks to begin that item.

A 2026-12-23 host diagnostic sent the unlock phrase together with the saved code as digit words. Alexa did not ask for the voice code, and Level confirmed the front door unlock. On 2026-12-24 the operator launched Meta Home from his glasses, said unlock front door and lock front door, answered yes, and watched the deadbolt unlock and lock (`tests/ACCEPTANCE.md` E18). Live `/admin` diagnostics copy is still open. The glasses model and server build number for E18 were not recorded.

The tunnel ingress service URL remains `http://meta-home:8080`. Do not target alexaproxy.
