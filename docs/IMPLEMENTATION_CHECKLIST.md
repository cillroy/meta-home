# Meta Home Implementation Checklist

## Purpose

Use this as the concise execution checklist for implementing Meta Home. Detailed rationale and phase descriptions live in `docs/IMPLEMENTATION_PLAN.md`.

Do not mark an item complete without evidence. Follow `AGENTS.md`, `SECURITY.md`, `docs/COMPATIBILITY.md`, and `tests/ACCEPTANCE.md`.

## 1. Verify Dependencies

- [ ] Read current Meta Wearables DAT Android documentation.
- [ ] Verify current wearable hardware, Meta AI app, firmware, and developer requirements.
- [ ] Verify alexaproxy upstream API/authentication behavior.
- [x] Standardize alexaproxy state at `/data` using `serve --state-dir /data`; upstream stores `credentials.json` in the selected state directory.
- [ ] Verify at runtime that `/data/credentials.json` is created after authentication.
- [ ] Prove alexaproxy can execute one harmless existing Alexa action/routine.
- [ ] Confirm Windows 10/11 Pro Docker Desktop Linux-container environment.
- [ ] Confirm Raspberry Pi 64-bit Linux Docker environment.
- [ ] Confirm private ACR settings.

## 2. Repository Baseline

- [ ] `README.md` exists.
- [ ] `AGENTS.md` exists.
- [ ] `SECURITY.md` exists.
- [ ] `.env.example` exists and contains no secrets.
- [ ] `.gitignore` exists.
- [ ] `compose.yml` exists at repository root.
- [ ] `docs/ARCHITECTURE.md` exists.
- [ ] `docs/COMPATIBILITY.md` exists.
- [ ] `docs/IMPLEMENTATION_PLAN.md` exists.
- [ ] `docs/IMPLEMENTATION_CHECKLIST.md` exists.
- [ ] `docs/DOCKER_DEPLOYMENT.md` exists.
- [ ] `docs/ACR_SETUP.md` exists.
- [ ] `docs/ALEXAPROXY.md` exists.
- [ ] `docs/DEVELOPER_HANDOFF.md` exists.
- [ ] `tests/ACCEPTANCE.md` exists.

## 3. Local Backend

- [ ] Implement Meta Home server project under `server/`.
- [ ] Implement `GET /v1/health`.
- [ ] Implement `GET /v1/actions`.
- [ ] Implement `POST /v1/actions/execute`.
- [ ] Implement request schema validation.
- [ ] Implement request ID/idempotency handling.
- [ ] Implement rate limiting.
- [ ] Implement action allow-list.
- [ ] Implement deterministic action-to-provider mappings.
- [ ] Implement normalized error model.
- [ ] Implement bounded provider/network timeouts.
- [ ] Ensure unknown actions fail closed.
- [ ] Ensure provider failure cannot appear as success.

## 4. Alexa Provider

- [ ] Implement `AlexaAdapter` interface/boundary.
- [ ] Implement alexaproxy client behind `AlexaAdapter`.
- [ ] Keep alexaproxy private to the Compose network.
- [ ] Do not expose arbitrary alexaproxy execution through the public API.
- [ ] Persist alexaproxy authentication/runtime state outside the ephemeral container layer.
- [ ] Verify provider state survives container recreation.
- [ ] Implement provider health/authentication status.
- [ ] Prove one harmless real Alexa action.

## 5. Docker Compose

Canonical services:

```text
cloudflared
meta-home
alexaproxy
```

- [ ] Keep `compose.yml` at repository root.
- [ ] Validate with `docker compose config`.
- [x] Keep alexaproxy private.
- [x] Route Cloudflare only to Meta Home.
- [ ] Mount the named `alexaproxy-state` volume at `/data`.
- [ ] Mount host `./logs` so Meta Home JSON logs and `/admin` provider diagnostics survive container recreation.
- [ ] Verify `/data/credentials.json` survives container restart and recreation.
- [ ] Add service healthchecks using verified service commands/endpoints.
- [ ] Do not introduce Kubernetes, AKS, Swarm, or another orchestrator.

## 6. Multi-Platform Containers

Target platforms:

```text
linux/amd64
linux/arm64
```

- [ ] Implement `server/Dockerfile`.
- [ ] Implement `alexaproxy/Dockerfile`.
- [ ] Initialize Docker Buildx in CI.
- [ ] Build Meta Home for AMD64 and ARM64.
- [ ] Build alexaproxy for AMD64 and ARM64.
- [ ] Generate OCI archive artifacts as applicable.
- [ ] Generate SHA-256 checksum files.
- [ ] Do not claim runtime compatibility from build success alone.

## 7. Private Azure Container Registry

Locked configuration:

```text
Resource group: meta-home-rg
Registry name: metahome
Login server: myregistry.azurecr.io
SKU: Basic
```

- [ ] Complete `docs/ACR_SETUP.md`.
- [ ] Confirm anonymous pull is disabled.
- [ ] Confirm ACR admin account is disabled.
- [ ] Verify missing ACR pipeline variables fail early with a clear error.
- [ ] Configure correct ABAC-compatible repository publication permissions, including delete permission for post-publish retention.
- [ ] Publish versioned Meta Home multi-platform image.
- [ ] After ACR publication, keep only the last 10 numeric build tags in each Meta Home repository, counting the build just published.
- [ ] Publish versioned alexaproxy multi-platform image when implemented.
- [ ] Verify published manifest includes `linux/amd64`.
- [ ] Verify published manifest includes `linux/arm64`.
- [ ] Keep ACR credentials out of Git/YAML/logs/artifacts.

## 8. Windows Docker Desktop

- [ ] Validate Windows 10 Pro + Docker Desktop.
- [ ] Validate Windows 11 Pro + Docker Desktop.
- [ ] Run Linux containers.
- [ ] Prefer/validate WSL 2 backend where applicable.
- [ ] Configure private ACR runtime pull access.
- [ ] Run `docker compose pull`.
- [ ] Confirm `linux/amd64` variant is selected.
- [ ] Run `docker compose up -d`.
- [ ] Verify Meta Home health.
- [ ] Verify provider health/state.
- [ ] Execute harmless acceptance action.
- [ ] Do not create native Windows-container images for current scope.

## 9. Raspberry Pi

- [ ] Confirm 64-bit Linux.
- [ ] Install/verify Docker Engine.
- [ ] Install/verify Docker Compose.
- [ ] Configure private ACR runtime pull access.
- [ ] Run `docker compose pull`.
- [ ] Confirm `linux/arm64` variant is selected.
- [ ] Run `docker compose up -d`.
- [ ] Verify Meta Home health.
- [ ] Verify provider health/state.
- [ ] Execute harmless acceptance action.

## 10. Cloudflare

- [x] Configure named Cloudflare Tunnel.
- [x] Route tunnel to Meta Home only.
- [x] Configure authentication/access boundary.
- [x] Store client credentials securely on Android.
- [x] Verify unauthorized request fails.
- [x] Verify authorized request succeeds.
- [x] Verify operation over cellular.
- [x] Verify no inbound router port forwarding is required.
- [x] Keep alexaproxy inaccessible from public ingress.

## 11. Android Application

```text
Package: com.cwhateverc.metahome
Language: Kotlin
```

- [ ] Create/verify Android project.
- [ ] Implement API client from `contracts/openapi.yaml`.
- [ ] Implement deterministic phrase normalization.
- [ ] Implement backend status.
- [ ] Implement Alexa provider status.
- [ ] Implement concise success/failure feedback.
- [x] Test home Wi-Fi operation.
- [x] Test cellular operation.
- [x] Test authentication failure.
- [x] Test backend unavailable.
- [x] Test provider unavailable/authentication-required.
- [x] Publish the app to Google Play internal testing and verify a Play-installed build runs commands (Evidence E10).

## 12. Meta Wearables DAT

- [x] Re-read current DAT Android documentation immediately before coding.
- [x] Implement current registration flow.
- [x] Implement current discovery/session lifecycle.
- [x] Implement supported microphone/audio input using DAT Speech.
- [x] Implement supported audio feedback path using Android text-to-speech.
- [x] Handle session pause/resume/termination.
- [x] Prefer runtime capabilities over generation checks where SDK supports it.
- [x] Keep camera optional.
- [x] Keep display optional.
- [x] Use documented SDK APIs and capability names.
- [x] Physical Beta registration and voice-triggered Meta Home launch verified on Ray-Ban Meta Gen 2 (partial; Evidence E13).
- [ ] Voice-invocation stream reaches `STARTED` and the launch action is acknowledged.
- [ ] DAT Speech starts and transcribes a supported command; verify allow-listed action execution and audible response.

Meta documents DAT Speech and voice invocation as development/Beta-only; do not claim production support.

## 13. Physical Wearable Validation

- [ ] Verify the operator's Ray-Ban Meta Gen 3 against current vendor support/version requirements.
- [ ] Register/connect physical glasses.
- [ ] Validate invocation/session behavior.
- [ ] Validate microphone/audio input.
- [ ] Validate audible response.
- [ ] Validate harmless real home action.
- [ ] Validate phone locked/in pocket where applicable.
- [ ] Validate Wi-Fi.
- [ ] Validate cellular.
- [ ] Confirm normal Meta AI remains functional outside Meta Home.
- [ ] Update `docs/COMPATIBILITY.md` with evidence.

## 14. API Contract

- [ ] Create/maintain `contracts/openapi.yaml`.
- [ ] Keep action IDs allow-listed.
- [ ] Keep errors normalized.
- [ ] Keep provider details out of client contract.
- [ ] Add non-sensitive service version/build metadata to `/v1/health` when implemented.
- [ ] Validate OpenAPI in CI.

## 15. Security

- [ ] No arbitrary shell execution.
- [ ] No arbitrary URL execution.
- [ ] No public arbitrary Alexa-text execution.
- [ ] No secrets in Git.
- [ ] No secrets in images.
- [ ] No secrets in logs.
- [ ] No secrets in pipeline artifacts.
- [x] Cloudflare authentication enabled.
- [ ] Server-side action authorization enabled.
- [ ] Rate limiting enabled/tested.
- [ ] Idempotency enabled/tested.
- [x] Lock, unlock, open, and close require an enabled catalog entry and a spoken confirmation. Alarm disarm and purchases stay excluded.
- [ ] Credential rotation/revocation documented/tested.

### Remote Action Catalog Administration

- [ ] Set `META_HOME_ADMIN_EMAIL` in the host's private `.env` to the single administrator email.
- [ ] Configure Cloudflare Access to admit that browser administrator.
- [ ] Verify the admin UI and API accept only a verified Access user token for that email, and reject service tokens and other identities.
- [ ] Verify JSON import/export, validation, atomic persistence, and live catalog refresh.
- [ ] Verify normal Android requests remain restricted to allow-listed service-token clients.
- [ ] Confirm alexaproxy smart-home device discovery remains unavailable; configure explicit actions instead.


## 17. ACR Runtime Credentials

- [ ] Windows runtime access is pull-only where supported.
- [ ] Raspberry Pi runtime access is pull-only where supported.
- [ ] Prefer separately revocable host credentials/identities.
- [ ] Verify runtime host cannot perform unintended push operations.
- [ ] Test runtime credential revocation.
- [ ] Restore/reissue and re-test afterward.

## 18. Versioning and Rollback

- [ ] Define version convention.
- [ ] Publish versioned private ACR images.
- [ ] Avoid `latest` as the only deployment reference.
- [ ] Retain the last 10 published numeric ACR builds for rollback, including the newest build.
- [ ] Record deployed version.
- [ ] Test rollback to last known-good version.
- [ ] Verify `/v1/health` after rollback.
- [ ] Verify provider state remains valid.
- [ ] Execute harmless acceptance action after rollback.

## 19. CI Artifacts

- [ ] `meta-home-build` published.
- [ ] `docker-images-multiarch` published.
- [ ] `meta-home-aab` published by the Android pipeline for main-branch releases.
- [ ] OCI checksums included.
- [ ] `test-reports` published.
- [ ] Supported test results visible in CI test results.
- [ ] OCI artifacts remain usable independently of ACR publication.

## 20. Optional Features

Do not start until the voice-first baseline is stable.

### Camera

- [ ] Verify current DAT camera support on target hardware.
- [ ] Add behind capability/provider boundary.

### Display

- [ ] Verify current DAT Display support and requirements.
- [ ] Add inside the same Meta Home Android application.
- [ ] Keep baseline voice/audio experience independent of Display.

### AI/Natural Language

- [ ] If added, AI only proposes an internal action ID.
- [ ] Server allow-list remains authoritative.
- [ ] AI never becomes an arbitrary execution channel.

## 21. Later plans

Recorded next steps. Do not start them until the operator asks.

### Second household on its own Azure VM

A second house is a second Compose deployment. It is not a multi-tenant service and it does not share the first house's Alexa login, catalog, or tunnel.

- [ ] Linux VM on Azure, Docker Engine, Docker Compose, `linux/amd64`.
- [ ] Same `compose.yml` and existing versioned ACR images.
- [ ] Separate `alexaproxy-state` volume and `/data/credentials.json` for that household's Amazon account.
- [ ] Separate `config/actions.json`.
- [ ] Separate Cloudflare tunnel and hostname. Ingress still terminates at `meta-home`.
- [ ] `META_HOME_ADMIN_EMAIL` set to that household's administrator.
- [ ] Same Android app on that person's phone, pointed at that hostname.
- [ ] That person's Meta account allowed to launch the voice app. Not verified yet.
- [ ] One harmless action proved on that household's Echo.
- [ ] No Kubernetes, AKS, or shared catalog.

### Lock, unlock, open, and close

The operator approved this on 2026-12-16. The server catalog can store these actions. Each direction stays off until enabled, and Alexa runs only after a spoken yes.

- [x] Admin catalog can add lock/unlock and open/close without turning them on.
- [x] Server refuses the provider call until the same client confirms.
- [ ] `/admin` stores the Alexa unlock voice code, and Android never receives it.
- [ ] `/admin` settings can turn automatic server updates on or off. The setting stays off until enabled, persists on the host, and Android never receives it.
- [x] Alexa actually locks and unlocks the named front door. Evidence E18: the operator watched the deadbolt move after glasses unlock and lock. Open and close were not part of that run.
- [ ] A glasses session speaks the yes prompt and accepts only yes or confirm. E18 recorded a spoken yes for unlock and lock. A rejected or missing yes was not repeated.
- [ ] `/admin` shows a short redacted list of recent provider `command` and `history` calls, including HTTP status, the Cloudflare client ID that sent the command, and a redacted error, and can copy that list. The list omits command text, Alexa replies, serials, tokens, and the unlock voice code. alexaproxy stays private.

## 22. Phase Completion

Before advancing any phase:

- [ ] Files changed are listed.
- [ ] Automated tests are listed and passed or failures documented.
- [ ] Manual/physical tests are recorded.
- [ ] Relevant `tests/ACCEPTANCE.md` items pass.
- [ ] `docs/COMPATIBILITY.md` is updated when compatibility evidence changed.
- [ ] Vendor behavior is documented as verified or still unverified.
- [ ] Remaining risks/assumptions are documented.
- [ ] No stop condition from `AGENTS.md` was bypassed.
