# Meta Home Compatibility

## Purpose

This document tracks compatibility evidence for Meta Home across wearables, Android, container hosts, container architectures, and private Azure Container Registry deployment.

Compatibility is intentionally separated into three states:

1. **Vendor documented** - current vendor documentation explicitly lists/supports the relevant platform or capability.
2. **Meta Home target** - the Meta Home architecture intentionally targets that platform or capability.
3. **Meta Home validated** - Meta Home has passed the applicable physical/runtime acceptance tests on that target.

A vendor-supported device or platform is not automatically Meta Home validated.

Validation evidence belongs in this file and `tests/ACCEPTANCE.md`.

---

## Wearable Strategy

Meta Home targets current Meta Wearables Device Access Toolkit (DAT)-compatible Meta AI glasses.

The Android integration should prefer capability detection over hard-coded product generation checks wherever current DAT APIs expose the required information.

Conceptual capabilities include:

```text
voice/session interaction
audio input
audio output
camera
display
```

Exact SDK APIs and capability names must come from current Meta documentation.

---

## Wearable Compatibility Matrix

| Wearable | Current vendor documentation | Meta Home target | Meta Home validated |
|---|---|---:|---:|
| Ray-Ban Meta Gen 1 | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes | Not yet |
| Ray-Ban Meta Gen 2 | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes | Not yet |
| the operator's Ray-Ban Meta Gen 3 | Not specifically listed in current DAT hardware requirements (checked 2026-12-12); vendor support unverified | Yes, explicit physical-validation target | Not yet |
| Ray-Ban Meta Optics | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes by compatible capabilities | Not yet |
| Meta glasses | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes by compatible capabilities | Not yet |
| Meta Ray-Ban Display | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes by compatible capabilities | Not yet |
| Oakley Meta HSTN | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes by compatible capabilities | Not yet |
| Oakley Meta Vanguard | Listed in current Meta DAT hardware requirements; verify current version dependencies before testing | Yes by compatible capabilities | Not yet |

Do not convert `Not yet` to validated without physical evidence required by `tests/ACCEPTANCE.md`.

---

## Wearable Baseline Capabilities

Meta Home's baseline experience should remain independent of optional display features.

Target model:

```text
wearable
   |
   +-- session/registration
   |
   +-- voice/audio interaction
   |
   +-- camera              optional
   |
   `-- display             optional
```

Current Meta DAT documentation describes session-based integrations and supported access to microphones/speakers and camera functionality. Current Meta documentation also identifies Display functionality for supported display hardware.

Implementation must verify the exact APIs, permissions, firmware requirements, and Meta AI app dependencies in current vendor documentation.

---

## Physical Wearable Validation

For a wearable to be marked **Meta Home validated**, record evidence for applicable items such as:

- app/device registration;
- session creation;
- intended invocation flow;
- microphone/audio input;
- server command round trip;
- audible feedback;
- phone locked/in-pocket behavior where applicable;
- home Wi-Fi operation;
- cellular operation;
- graceful pause/resume/termination behavior;
- optional camera capability when implemented;
- optional display capability when implemented;
- normal Meta AI use outside Meta Home.

Do not infer one model's validation from another model.

### Partial Ray-Ban Meta Gen 2 Beta smoke test (2026-12-15)

```text
Target: the operator's Ray-Ban Meta Gen 2, local debug APK com.cwhateverc.metahome
Developer Center version: 6.0.0, Ready, published to Beta
DAT mode: Developer Center (dat_dev_mode=false)
Physical/runtime test performed: yes
Passed: registration reaches REGISTERED; "Hey Meta, start Possum" launches/foregrounds Meta Home
Not passed: voice-invocation stream readiness/acknowledgment, DAT Speech, transcription, action execution, audible action result
Observed Logcat: activity receives voice-origin intent; voice_stream_state=STOPPED; two known devices; both wearable_link_state=DISCONNECTED; no invocation callback or speech events
Observed UI: remains at "Connecting to your glasses..."
Observed Meta AI feedback: cannot send the command; a later attempt was reported as Possum not responding
Interpretation: partial launch validation only; DAT speech/action path is blocked before transcription
Later same-day check: BLUETOOTH_CONNECT was denied. DAT logged a security exception while checking bonded devices, which left the link DISCONNECTED and the voice stream STOPPED. After the permission was granted and the app relaunched, the link reached CONNECTED and the voice stream reached STARTED. That relaunch was not a voice command, so acknowledgment and speech remain open.
Acceptance evidence: tests/ACCEPTANCE.md Evidence E13
Date validated: 2026-12-15
Tester/device notes: the operator. Ray-Ban Meta Gen 2 Wayfarer, firmware 131 and Meta AI 302.0.0.22.166 were reported earlier in this session and were not reconfirmed in the 09:29 capture.
```

This is not full Meta Home wearable validation. `DISCONNECTED` reports the DAT app-to-wearable link state and must not be used alone to claim that Meta AI's own glasses connection is down. Keep the Gen 2 row in the compatibility matrix as `Not yet` until the remaining stream, speech, and audio checks are recorded. The later locked-screen check below is a separate result.

### Locked screen, screen off (2026-12-15)

```text
Target: the operator's Ray-Ban Meta Gen 2, local debug APK com.cwhateverc.metahome
Physical/runtime test performed: yes
Test: phone locked and screen off; "Hey Meta, start Possum"; then "turn on kitchen"
Passed: the operator reports the command worked
Not recorded: Logcat for this run, whether the screen stayed off for the whole exchange, audible reply
Acceptance evidence: tests/ACCEPTANCE.md Evidence E15
Date validated: 2026-12-15
Tester: the operator
```

### Glasses front-door unlock and lock (2026-12-24)

```text
Target: the operator's glasses and com.cwhateverc.metahome
Physical/runtime test performed: yes
Test: launched Meta Home from the glasses; "unlock front door" then yes; "lock front door" then yes; watched the deadbolt
Passed: the operator reports both commands worked, and he visually watched the deadbolt unlock and lock
Not recorded: glasses model, firmware, Play or debug build, phone lock state, network type, server build, Logcat, audible result
Acceptance evidence: tests/ACCEPTANCE.md Evidence E18
Date validated: 2026-12-24
Tester: the operator
```

This is not full wearable validation and does not change the matrix rows. The glasses model was not named, so Gen 2 and Gen 3 stay `Not yet`.

### Play internal testing with Meta AI (2026-12-15)

```text
Target: Google Play internal-testing build of com.cwhateverc.metahome
Physical/runtime test performed: yes
Test: Meta AI Developer Mode on; open Meta Home and follow its prompts
Passed: the operator reports it worked
Not recorded: Play version code, a spoken home command, locked-screen behavior on this build
Acceptance evidence: tests/ACCEPTANCE.md Evidence E16
Date validated: 2026-12-15
Tester: the operator
```

---

## Android Compatibility

Canonical application:

```text
Package: com.cwhateverc.metahome
Language: Kotlin
```

The Android build must follow current Meta DAT Android requirements rather than relying on this document for SDK/compiler version numbers.

Current Android minimum: Android 10 (API 29), required by the Meta DAT Speech 1.1.1 artifact. This replaces the previous API 26 minimum.

The operator's Android phone is a primary physical Android validation device for the project.

### Phone evidence (2026-12-11)

```text
Target: debug build of com.cwhateverc.metahome on the operator's phone, calling the public Meta Home hostname
Runtime/physical test performed: yes - the operator reported the app worked (tests/ACCEPTANCE.md Evidence E4), Wi-Fi off (Evidence E5), and Wi-Fi on (Evidence E6)
Capabilities tested:
  - debug build installed from Android Studio
  - Cloudflare service token stored in the app and used for an authenticated call
  - authenticated call with Wi-Fi off
  - authenticated call with Wi-Fi on
Known limitations:
  - The reports do not name the action
  - Backend-down feedback is Evidence E7. A bad service token is Evidence E8. Alexa unavailable is Evidence E9 and uses the same "Can't reach Meta Home" sentence as server-down
Acceptance evidence: tests/ACCEPTANCE.md sections 18 and 19, Evidence E4, E5, and E6
Date validated: 2026-12-11
Tester/device notes: the operator
```

### Google Play internal-testing evidence (2026-12-12)

```text
Target: Android phone, Meta Home installed from Google Play internal testing
Runtime/physical test performed: yes - the operator reports that commands run
Build version, network type, and exact action: not recorded
Acceptance evidence: tests/ACCEPTANCE.md Evidence E10
Limitations: this does not validate Meta Wearables DAT, voice invocation, or glasses audio
```

Android validation should include:

- app startup;
- Meta registration/session flow;
- network access on Wi-Fi;
- network access on cellular;
- authentication failures;
- backend unavailable behavior;
- provider unavailable/authentication-required behavior;
- audible success/failure feedback.

---

## Container Host Compatibility

Current deployment targets:

| Host | Runtime | Target image | Meta Home target | Runtime validated |
|---|---|---|---:|---:|
| Windows 10 Pro | Docker Desktop, Linux containers, WSL 2 preferred | `linux/amd64` | Yes | **Yes** - build 788, 2026-12-11 (see Windows evidence; edition not separately recorded) |
| Windows 11 Pro | Docker Desktop, Linux containers, WSL 2 preferred | `linux/amd64` | Yes | **Yes** - build 788, 2026-12-11 (see Windows evidence; edition not separately recorded) |
| Raspberry Pi 64-bit Linux | Docker Engine + Docker Compose | `linux/arm64` | Yes | Not yet |

Windows Server is not a current Meta Home deployment target.

Native Windows-container images are not a current requirement.

---

## Windows Docker Desktop Validation

A Windows host is not considered validated merely because the `linux/amd64` image builds successfully.

Applicable validation includes:

- Windows 10 Pro or Windows 11 Pro host;
- Docker Desktop starts successfully;
- Docker Desktop targets Linux containers;
- WSL 2 backend is selected/preferred where applicable;
- authentication to private ACR succeeds;
- `docker compose pull` succeeds;
- `linux/amd64` variant is selected;
- `docker compose up -d` succeeds;
- Meta Home health succeeds;
- alexaproxy state survives an intended recreate/update test;
- one harmless allow-listed action succeeds.

Windows 10 Pro and Windows 11 Pro are tracked separately for validation.

### Windows evidence (2026-12-11)

```text
Target: Windows Pro PC, Docker Desktop (WSL 2 engine, Linux containers)
Vendor/platform documentation checked: Docker Desktop Linux containers / WSL 2
Meta Home target: yes
Build verified: yes - pipeline builds 787/788
Runtime/physical test performed: yes - local Compose stack, checks 1-7 (tests/ACCEPTANCE.md Evidence E2)
Capabilities tested:
  - ACR pull with dedicated pull-only service principal (Container Registry Repository Reader)
  - meta-home health, version metadata, provider status
  - alexaproxy private-network access with --allow-all + API key
  - real harmless action: front porch light on/off via Echo Dot 5th Garage
  - idempotent replay, unknown action, unauthorized client, disabled action
  - provider sign-in survives docker compose down/up and image update 787 -> 788
Known limitations:
  - Exact Windows edition not separately recorded; both rows marked at the operator's direction
  - Host reboot, rollback, push-denial and credential revocation not yet tested
  - Cloudflare external path is covered by the later Cloudflare evidence (image 792)
Acceptance evidence: tests/ACCEPTANCE.md sections 13, 14 and Evidence E2
Date validated: 2026-12-11
Tester/device notes: the operator; deployment folder the deployment directory
```

---

## Raspberry Pi Validation

A Raspberry Pi host is not considered validated merely because the `linux/arm64` image builds successfully.

Applicable validation includes:

- 64-bit Linux host;
- Docker Engine and Docker Compose available;
- private ACR authentication succeeds;
- `docker compose pull` succeeds;
- `linux/arm64` variant is selected;
- `docker compose up -d` succeeds;
- Meta Home health succeeds;
- provider authentication/runtime state persists across intended recreate/update behavior;
- one harmless allow-listed action succeeds.

---

## Portable Compose Requirement

The target is one canonical repository-root `compose.yml` across Windows Docker Desktop and Raspberry Pi.

```text
same compose.yml
same logical image references
        |
        +-- Windows -> linux/amd64
        `-- Pi      -> linux/arm64
```

Do not create host-specific Compose files unless an actual technical difference requires them.

If a host-specific difference becomes necessary, document the reason before adding a profile or override.

---

## Image Architecture Compatibility

Required production container platforms:

```text
linux/amd64
linux/arm64
```

Expected private ACR images:

```text
myregistry.azurecr.io/meta-home:<version>
myregistry.azurecr.io/meta-home-alexaproxy:<version>
```

Each published production version should expose the intended platform variants before that release is considered complete.

Docker documents multi-platform images as manifest lists/indexes containing platform-specific variants and describes clients selecting the matching architecture when pulling the image.

---

## Private ACR Compatibility

Locked registry configuration:

```text
Resource group: meta-home-rg
Registry name: metahome
Login server: myregistry.azurecr.io
SKU: Basic
```

| ACR requirement | Target | Validated |
|---|---:|---:|
| Registry exists | Yes | Yes |
| Private/authenticated access | Yes | Yes - unauthenticated pull refused with "authentication required" (2026-12-11) |
| Anonymous pull disabled | Required | Verify setting |
| Admin account disabled | Required | Verify setting |
| CI publication identity | Required | Yes - scoped publishing identity published builds 787/788 |
| Multi-platform Meta Home image | Required | Built and pushed; manifest platform inspection not yet recorded |
| Multi-platform alexaproxy image | Required when implemented | Built and pushed; manifest platform inspection not yet recorded |
| Windows pull-only runtime access | Required | Pull works with `meta-home-pull-windows` (Container Registry Repository Reader); push denial not yet tested |
| Raspberry Pi pull-only runtime access | Required | Not yet |
| Runtime credential revocation test | Required | Not yet |

See `docs/ACR_SETUP.md` for the operator checklist.

Note: the registry uses `RBAC Registry + ABAC Repository Permissions`, so legacy `AcrPull` is not honored; runtime hosts use `Container Registry Repository Reader`.

---

## ACR Publication Validation

Registry publication is considered validated only when applicable checks pass:

- CI authenticates using the configured publishing identity;
- Meta Home image push succeeds;
- alexaproxy image push succeeds when its container image is implemented;
- published image inspection confirms `linux/amd64`;
- published image inspection confirms `linux/arm64`;
- Windows runtime can authenticate and pull;
- Raspberry Pi runtime can authenticate and pull;
- runtime credentials do not have unintended publishing rights;
- credential revocation has been exercised;
- OCI pipeline backup artifacts remain available independently of ACR.

---


---

## Cloudflare Compatibility

External operation is validated only when:

- Meta Home API is reachable through the intended Cloudflare hostname/path;
- authenticated external requests succeed;
- missing/invalid authentication fails;
- cellular phone access succeeds;
- no inbound home-router port forwarding is required;
- alexaproxy is not publicly reachable through the Meta Home ingress architecture.

### Windows host evidence (2026-12-11)

```text
Target: public hostname to the Windows Compose host, image 792
Runtime/physical test performed: yes - validation script and phone browser (tests/ACCEPTANCE.md Evidence E3)
Capabilities tested:
  - named tunnel route http://meta-home:8080
  - Access service token required
  - origin verifies Cf-Access-Jwt-Assertion and allow-lists common_name
  - porch lights on and off through the public hostname
  - missing token and wrong secret blocked by Cloudflare
  - phone browser without the service token receives 403
Known limitations:
  - Authenticated phone-app call is Evidence E4. Cellular is Evidence E5. Home Wi-Fi is Evidence E6
  - Phone browser without the service token remains a 403, which is expected
Acceptance evidence: tests/ACCEPTANCE.md section 18 and Evidence E3
Date validated: 2026-12-11
Tester/device notes: the operator; deployment folder the deployment directory
```

---

## Alexa Provider Compatibility

The initial provider is alexaproxy behind `AlexaAdapter`.

Because alexaproxy uses unofficial/private Amazon interfaces, provider compatibility must be verified rather than assumed.

Validation includes:

- current upstream API behavior identified;
- provider authentication established;
- one harmless real Alexa action executed;
- authentication/runtime state survives intended container recreation;
- expired/lost provider authentication produces a clear failure;
- provider failure does not appear as a successful Meta Home action.

Provider compatibility is independent from Android or wearable compatibility.

### Verified upstream behavior (2026-12-11)

| Item | Verified |
|---|---|
| Upstream API used | `POST /command` (`text`, `device`), `GET /status` (`auth.state`), `POST /auth/token`, `POST /settings/default-device` |
| Network access model | Refuses non-tailnet callers by default ("only reachable from the tailnet or localhost"); Meta Home runs `serve --state-dir /data --allow-all`, which then requires an API key from every caller (`ALEXAPROXY_API_KEY`, sent by meta-home as a Bearer token) |
| Device targeting | `/command` needs a device; each action sets `device` in `config/actions.json` |
| Sign-in on Docker Desktop | Upstream helper binds the `--login-host` address only; worked via a temporary alexaproxy container plus an `alpine/socat` relay, browser at `http://127.0.0.1:8788/` |
| Authentication established | Yes |
| One harmless real action | Yes - front porch light on/off |
| State survives recreation | Yes - `docker compose down` / `up -d`, and image update 787 -> 788 |
| Expired/lost auth clear failure | Not yet tested at runtime (unit-tested in adapter) |
| Provider failure not reported as success | Yes - refused/failed calls returned `alexa_unavailable` |

---

## SmartThings Compatibility

Meta Home does not directly target the SmartThings cloud API in v1.

Existing SmartThings-linked devices can be used if they are already controllable through the Alexa path selected for Meta Home.

```text
Meta Home -> Alexa -> existing SmartThings-linked device
```

Do not mark direct SmartThings API compatibility because it is not part of the current implementation scope.

---

## Capability Status Template

When adding a new wearable or host, use this evidence pattern:

```text
Target:
Vendor/platform documentation checked:
Meta Home target: yes/no
Build verified: yes/no/not applicable
Runtime/physical test performed:
Capabilities tested:
Known limitations:
Acceptance evidence:
Date validated:
Tester/device notes:
```

Do not fill fields with guesses.

---

## Current Validation Priorities

Recommended evidence order:

1. ~~alexaproxy can execute one harmless real Alexa action;~~ done 2026-12-11
2. ~~provider state survives container recreation;~~ done 2026-12-11
3. ~~Meta Home backend container works locally;~~ done 2026-12-11
4. private ACR multi-platform publishing works; (published; manifest inspection pending)
5. ~~Windows 10/11 Docker Desktop runtime works;~~ done 2026-12-11
6. Raspberry Pi ARM64 runtime works;
7. ~~Cloudflare authenticated external path works from the Windows host;~~ done 2026-12-11. Cellular phone access is Evidence E5.
8. Android works on Wi-Fi and cellular without glasses; cellular is E5, home Wi-Fi is E6, server-stopped is E7, bad token is E8, Alexa-down is E9. Play internal testing remains.
9. current DAT integration works with physical glasses;
10. The operator's Gen 3 is physically validated before being marked supported;
11. optional camera/display capabilities are validated independently.

---

## Related Documents

```text
README.md
AGENTS.md
SECURITY.md
docs/ARCHITECTURE.md
docs/IMPLEMENTATION_PLAN.md
docs/IMPLEMENTATION_CHECKLIST.md
docs/DOCKER_DEPLOYMENT.md
docs/ACR_SETUP.md
docs/ALEXAPROXY.md
tests/ACCEPTANCE.md
```
