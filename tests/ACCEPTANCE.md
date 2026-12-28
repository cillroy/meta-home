# Meta Home Acceptance Criteria

## Purpose

This document defines the evidence required before Meta Home phases, integrations, deployment targets, or compatibility claims can be considered complete.

Do not check an item merely because code compiles. Record actual automated, runtime, or physical evidence.

Evidence for checked items is summarized in [Evidence Log](#evidence-log) at the end of this file.

## 1. Repository and Documentation

- [ ] `README.md` describes the current architecture.
- [ ] `AGENTS.md` contains current locked decisions and stop conditions.
- [ ] `SECURITY.md` contains current security rules.
- [ ] `docs/ARCHITECTURE.md` matches the implemented design.
- [x] `docs/COMPATIBILITY.md` separates vendor support, project targets, and validated targets.
- [ ] `docs/IMPLEMENTATION_PLAN.md` reflects the current phased plan.
- [ ] `docs/IMPLEMENTATION_CHECKLIST.md` reflects current implementation tasks.
- [ ] `docs/DOCKER_DEPLOYMENT.md` reflects Windows 10/11 Pro and Raspberry Pi deployment.
- [ ] `docs/ACR_SETUP.md` contains current ACR settings and operator tasks.
- [ ] `docs/ALEXAPROXY.md` reflects verified upstream provider behavior.
- [ ] `docs/DEVELOPER_HANDOFF.md` provides accurate current orientation.
- [x] `.env.example` has no real secrets.
- [ ] `.gitignore` excludes local secret/state material.

## 2. Meta Home API

- [x] `GET /v1/health` returns successful health response.
- [x] `GET /v1/actions` lists only enabled actions and exposes their accepted phrases without provider targets.
- [x] Android maps speech only to phrases from the fetched server catalog.
- [x] Server rejects blank or duplicate normalized action phrases.
- [x] Authenticated `GET /v1/devices` lists alexaproxy Echo speakers without exposing provider serial numbers.
- [x] Action execution accepts only a currently online Echo ID returned by `GET /v1/devices`.
- [x] A selected Echo ID is included in idempotency matching.
- [x] Alexa smart-home devices and groups are not represented as discoverable; current alexaproxy documents Echo discovery only.
- [ ] `/admin` can save a household default Echo, and `GET /v1/devices` returns that opaque ID without serial numbers.
- [ ] `/admin` can save a four-digit Alexa unlock voice code, `GET /v1/admin/settings` reports only whether a code is saved, and Android endpoints never return that code.
- [ ] `/admin` settings can turn automatic server updates on or off, the setting persists in host `config/settings.json`, and Android endpoints never return that setting.
- [ ] When automatic updates are on and the private upgrader is running, a newer shared numeric build is installed through that upgrader. The setting stays off until an administrator enables it.
- [ ] After a healthy `/admin` install, the upgrader moves to the same published build when that updater tag exists, leftover previous/helper containers are removed, and older local images for the unused tags are removed.
- [x] A confirmed unlock sends the catalog unlock text together with the stored voice code as digit words in one provider command, then reads Alexa's spoken reply. A missing code, a remaining voice-code prompt, or a lock that is not responding fails closed and is not reported as success. A rate-limited combined command may be retried; a rate-limited history read may be retried with a longer pause; a validation rejection is not retried. Evidence E18 covers the live glasses unlock. Fail-closed and retry cases are covered by the server unlock tests.
- [ ] Android uses the household default Echo when the phone has no saved selection, and a phone selection still overrides that default.
- [ ] Android displays online Echo speakers, allows selection, and retains the selection after refresh.
- [ ] The Android home screen groups enabled actions by device, See all can pin, reorder, run, and reset that view, and voice still matches unpinned enabled actions.
- [ ] The Android home screen lists commands and pinned commands above recent commands. Jump controls move to Commands or Recent commands. Scrolling shrinks the header, jump bar, and command rows. Commands and recent commands show icons. A glasses or typed command appears as the newest recent entry, the screen scrolls that list into view, and the command text is not shown as a floating overlay.
- [ ] The glasses section sits above Commands on the home screen and disappears as the home list is scrolled down. Scrolling back to the top shows the glasses section again.
- [ ] Android targets the selected Echo and handles stale/offline selections without reporting success.
- [x] `POST /v1/actions/execute` accepts a valid allow-listed action.
- [ ] Invalid schema fails without provider execution.
- [x] Unknown action ID fails closed.
- [x] Ambiguous/unrecognized commands are not forwarded as arbitrary Alexa text.
- [x] Errors follow `contracts/openapi.yaml` when the contract is implemented.
- [x] Health/version metadata contains no secrets.

## 3. Action Authorization

- [x] Client sends a normalized internal `actionId`.
- [x] Server independently validates that action ID.
- [x] Action mapping to provider is deterministic.
- [x] Provider API cannot bypass the server allow-list.
- [x] Lock, unlock, open, and close stay disabled until an administrator enables that action, and Alexa is not called until the same client confirms.
- [x] Provider failure cannot be reported as success.

## 3a. Remote Action Catalog Administration

- [ ] Admin page is reachable only through the intended Cloudflare Access policy.
- [ ] Admin API rejects requests without a valid Cloudflare Access assertion.
- [ ] Admin API rejects a verified identity whose email is not `META_HOME_ADMIN_EMAIL`.
- [ ] Admin API rejects service tokens, including a service token that carries the administrator email.
- [ ] Admin API ignores a caller-supplied email header that is not inside a verified Access assertion.
- [ ] `META_HOME_ADMIN_EMAIL` is configured outside Git and is not logged.
- [ ] JSON import rejects malformed, oversized, duplicate-phrase, placeholder-target, and high-risk configurations that skip confirmation, without changing the saved or live catalog.
- [ ] Valid catalog save atomically updates the host-mounted `config/actions.json` and the live action catalog.
- [ ] Android fetches the updated enabled actions on refresh without an image/app rebuild.
- [ ] JSON export/import round-trip preserves enabled and disabled configured actions.
- [ ] Visual builder creates fixed on/off actions from a friendly name and Alexa-recognized target, while preserving actions it cannot group.
- [ ] Visual builder row toggles include on, off, lock, unlock, open, and close, the expanded phrase row shows only the directions that are turned on, and a newer server build is shown on the main admin screen.
- [ ] Admin UI clearly identifies device-status answers as unsupported until the provider returns verified smart-home state.
- [ ] Browser admin cannot execute arbitrary Alexa text or bypass the server action allow-list.
- [ ] `/admin` shows recent redacted provider command and history results, including HTTP 502, a redacted error, and the Cloudflare client ID that sent the command, can copy that list, and omits command text, Alexa replies, serials, tokens, and the unlock voice code.
- [ ] Cloudflare browser access does not authorize ordinary action execution without an allow-listed service-token client identity.
- [ ] Alexa smart-home devices/groups are not claimed as auto-discovered by the editor.

## 4. Idempotency

- [x] First valid request executes the action.
- [x] Retry using the same request ID does not unintentionally duplicate the action.
- [ ] Idempotency behavior is documented/tested for the implemented storage lifetime.

## 5. Rate Limiting

- [x] Ordinary use succeeds under expected command rate.
- [ ] A second command sent while the first is still running waits and then returns its own result, instead of failing as unreachable.
- [ ] While a command is being sent or retried, Haven says "Sending". If a second phone command is waiting, Haven says "One moment".
- [ ] An ordinary command that Amazon rate-limits is retried, and a persistent rate limit still fails closed.
- [ ] Excessive requests trigger the configured rate limit.
- [ ] Rate limiting does not bypass authentication/action authorization.
- [ ] Rate-limit response follows the public error contract.

## 6. alexaproxy Provider Proof

- [x] Current upstream README/code/API documentation reviewed.
- [x] Current alexaproxy route/request format used by Meta Home is verified.
- [x] Amazon authentication succeeds through the current upstream-supported flow.
- [x] State-directory convention is resolved: Meta Home starts alexaproxy with `serve --state-dir /data`, and upstream stores `credentials.json` in the selected state directory.
- [ ] Successful runtime authentication creates `/data/credentials.json`.
- [x] Meta Home can execute one harmless real Alexa action through alexaproxy.
- [x] Provider response is normalized through `AlexaAdapter`.
- [x] Android/public clients do not call alexaproxy directly.

## 7. alexaproxy Persistence

- [x] Provider authentication in `/data/credentials.json` survives alexaproxy process/container restart.
- [x] Provider authentication in the `alexaproxy-state` volume survives container recreation.
- [x] Provider authentication survives normal image update/redeployment.
- [x] Provider state is not baked into the image.
- [x] Provider state is not committed to Git.
- [x] Provider state is not published in CI artifacts.

## 8. Provider Failure

- [ ] Broken/expired provider authentication is detected.
- [ ] Authentication-required state fails closed.
- [x] Provider unavailable state fails closed.
- [ ] Provider timeout is bounded.
- [x] Sensitive provider responses/tokens are not returned to clients.
- [ ] Re-authentication/recovery followed by a harmless action succeeds.

## 9. Docker Compose

Canonical services:

```text
cloudflared
meta-home
alexaproxy
```

- [x] `compose.yml` lives at repository root.
- [x] `docker compose config` succeeds.
- [x] `meta-home` reaches alexaproxy only through the intended private network.
- [x] alexaproxy is not exposed as the public application endpoint.
- [x] alexaproxy starts with `serve --state-dir /data`.
- [x] Named volume `alexaproxy-state` is mounted at `/data`.
- [ ] `/data/credentials.json` exists after successful authentication.
- [x] `/data/credentials.json` remains available after alexaproxy container recreation.
- [x] After Compose mounts host `./logs`, `logs/meta-home.log` still contains earlier Meta Home JSON lines following a container upgrade or recreation.
- [ ] After Compose mounts host `./logs`, `/admin` provider diagnostics still show earlier rows following a container upgrade or recreation.
- [ ] Implemented healthchecks reflect actual verified application/provider behavior.
- [ ] Same canonical Compose model is usable across current host targets.
- [x] Update script selects the highest common numeric ACR build tag, supports an explicit build override, and rejects tags missing from either repository.
- [ ] Update script deploys the selected images to a real host and verifies runtime health.
- [x] Admin page shows the running build.
- [ ] Admin install switches a real host to a selected shared build and the page reports that build after restart.
- [ ] alexaproxy authentication state survives an update performed by the script.

## 10. Multi-Platform Containers

Required:

```text
linux/amd64
linux/arm64
```

- [x] Meta Home image builds for AMD64.
- [x] Meta Home image builds for ARM64.
- [x] alexaproxy image builds for AMD64 when implemented.
- [x] alexaproxy image builds for ARM64 when implemented.
- [x] OCI artifacts/checksums are generated in CI where configured.
- [x] Build success is not used alone as a runtime compatibility claim.

## 11. Image Distribution / Private Azure Container Registry

Hosts may build images locally or pull from an operator-chosen registry (ACR, GHCR, Docker Hub, or other). Compose defaults are local tags. The operator's private ACR production example:

```text
Resource group: meta-home-rg
Registry: metahome
Login server: myregistry.azurecr.io
SKU: Basic
```

- [x] Registry exists (the operator ACR example).
- [ ] Anonymous pull is disabled.
- [ ] Registry admin account is disabled.
- [x] ABAC-enabled permission mode is configured as intended.
- [x] No registry credentials are stored in repository files.
- [x] Compose/image defaults do not require the operator's ACR login server.
- [x] Upgrader accepts a host-configured registry login server (ACR or OCI).

## 12. CI ACR Publication

- [x] CI publishing identity authenticates successfully.
- [ ] Publishing identity uses the configured least-privilege publication permissions.
- [x] No manually stored registry password is required when the configured secretless identity approach is used.
- [x] Meta Home image push succeeds.
- [x] alexaproxy image push succeeds when implemented.
- [ ] After a successful ACR publish, each Meta Home repository keeps only the last 10 numeric build tags, counting the build just published.
- [ ] Published Meta Home manifest/index includes `linux/amd64`.
- [ ] Published Meta Home manifest/index includes `linux/arm64`.
- [ ] Published alexaproxy manifest/index includes both platforms when implemented.
- [x] Image version is traceable.

## 13. Windows 10 Pro Runtime

- [x] Windows 10 Pro host is used for the test.
- [x] Docker Desktop runs successfully.
- [x] Docker Desktop is using Linux containers.
- [x] WSL 2 is used/preferred where selected for the test environment.
- [x] Private ACR authentication succeeds.
- [x] `docker compose pull` succeeds.
- [x] `linux/amd64` variant is used.
- [x] `docker compose up -d` succeeds.
- [x] Meta Home health succeeds.
- [x] Provider health/authentication succeeds.
- [x] One harmless real action succeeds.
- [x] Result recorded in `docs/COMPATIBILITY.md`.

> Sections 13 and 14 are both checked from one Windows Pro test host (build 788, 2026-12-11) at the operator's direction; the exact edition was not separately recorded. Re-test on the other edition if a difference is suspected.

## 14. Windows 11 Pro Runtime

- [x] Windows 11 Pro host is used for the test.
- [x] Docker Desktop runs successfully.
- [x] Docker Desktop is using Linux containers.
- [x] WSL 2 is used/preferred where selected for the test environment.
- [x] Private ACR authentication succeeds.
- [x] `docker compose pull` succeeds.
- [x] `linux/amd64` variant is used.
- [x] `docker compose up -d` succeeds.
- [x] Meta Home health succeeds.
- [x] Provider health/authentication succeeds.
- [x] One harmless real action succeeds.
- [x] Result recorded in `docs/COMPATIBILITY.md`.

## 15. Raspberry Pi Runtime

- [ ] Raspberry Pi runs 64-bit Linux.
- [ ] Docker Engine runs successfully.
- [ ] Docker Compose is available.
- [ ] Private ACR authentication succeeds.
- [ ] `docker compose pull` succeeds.
- [ ] `linux/arm64` variant is used.
- [ ] `docker compose up -d` succeeds.
- [ ] Meta Home health succeeds.
- [ ] Provider health/authentication succeeds.
- [ ] One harmless real action succeeds.
- [ ] Result recorded in `docs/COMPATIBILITY.md`.

## 16. ACR Runtime Least Privilege

- [x] Windows runtime identity/credential can pull required images.
- [ ] Windows runtime cannot perform unintended image publication.
- [ ] Raspberry Pi runtime identity/credential can pull required images.
- [ ] Raspberry Pi runtime cannot perform unintended image publication.
- [x] Host credentials/identities are separately revocable where implemented.

## 17. ACR Credential Revocation

For each runtime access path:

- [ ] Authorized pull succeeds before revocation.
- [ ] Runtime access is revoked/disabled.
- [ ] Cached credentials are handled appropriately for the test method.
- [ ] New authenticated pull fails after revocation.
- [ ] Intended access is restored/reissued.
- [ ] Pull succeeds again.

## 18. Cloudflare External Path

- [x] Stable named tunnel is configured for intended daily deployment.
- [x] Cloudflare path routes to Meta Home.
- [x] alexaproxy is not a public tunnel target.
- [x] Valid authenticated request succeeds.
- [x] Missing authentication fails.
- [x] Invalid authentication fails.
- [x] External cellular request succeeds.
- [x] No inbound home-router port forwarding is required.

## 19. Android Without Glasses

- [x] Application package is `com.cwhateverc.metahome`.
- [x] App builds successfully using the current project toolchain.
- [ ] Installed app version is visible in Settings for review.
- [ ] The Meta Home title stays visible while main-screen content scrolls, and shrinks slightly to give the list more room. The collapsed header uses a solid background so list content stays readable behind it.
- [ ] The installed app shows the Meta Home launcher icon on the phone.
- [ ] After glasses registration, Meta Home tells the wearer to say "Hey Meta, open Haven".
- [ ] The command dock shows only an iconized Send button. Tapping it opens the Say a home command section, and a tap outside that section collapses it back to the iconized Send button.
- [ ] A glasses voice command leaves the Say a home command field empty and scrolls the main screen to the latest command sent.
- [ ] Server connection status appears as a dot on the Meta Home header row. Tapping that status opens Settings and shows the service details.
- [ ] Routine service details, including app version and refresh, live in Settings. The main screen shows service information when the server is offline.
- [ ] Settings can turn the glasses ready greeting on or off, and the choice stays after the app is reopened.
- [ ] When a Play update is available or in progress, a full-screen modal covers Meta Home, shows a spinner and rotating cheeky comments during the update, and blocks other app activity until the update finishes.
- [ ] Connection settings are reachable from the top-right settings icon.
- [ ] Main-screen content clears the system bars, and long action lists show a persistent scrollbar and can scroll to every action.
- [ ] Deterministic phrase-to-action mapping works.
- [x] Valid action succeeds over home Wi-Fi.
- [x] Valid action succeeds over cellular.
- [x] Authentication failure produces concise failure feedback.
- [x] Backend unavailable produces concise failure feedback.
- [x] Provider unavailable/login-required produces concise failure feedback.
- [ ] Provider credentials are not present in Android app storage/config.

## 20. Meta Wearables DAT Integration

Before marking complete:

- [x] Current Meta DAT Android documentation reviewed on 2026-12-12.
- [x] SDK 1.1.1 registration/session and voice-command integration uses documented APIs.
- [x] Android minimum is API 29, as required by the DAT Speech artifact.
- [x] Voice commands remain limited to `PhraseNormalizer`'s allow-listed actions.
- [x] DAT analytics and crash reporting are opted out in the app manifest.
- [ ] Release AAB build receives DAT identifiers from protected pipeline variables and fails without valid non-default values; credentials are not logged.
- [x] Developer Center version 6.0.0 is Ready and published to the Beta channel; physical voice-triggered launch evidence is recorded in E13.
- [ ] Current Meta requirements for developer-account verification and designated test account met.
- [x] Voice Invocation is enabled in the Developer Center project configuration; the physical voice-triggered app launch is recorded in E13.
- [ ] Beta Speech and microphone permission grant verified through the Meta AI app.
- [ ] Device/app version dependencies verified for the physical test device.
- [x] Current registration flow reaches `REGISTERED` on the physical test device (E13).
- [ ] Voice-invocation stream reaches `STARTED` and the `LaunchApp` callback is acknowledged.
- [ ] DAT Speech starts, transcribes a supported phrase, and returns a final transcription.
- [ ] After "Hey Meta, open Haven", Haven says "Ready" when the greeting is on, then listens for a command. With the greeting off, listening starts without that prompt.
- [x] A harmless allow-listed home action succeeds through the full wearable-to-backend path (E15: locked phone, screen off, "turn on kitchen").
- [ ] Session lifecycle works.
- [ ] Supported microphone/audio input works.
- [ ] Supported audio feedback path works.
- [ ] Pause/resume/stop lifecycle behavior tested.
- [x] Implementation does not rely on invented SDK methods; the documented SDK APIs compile.
- [x] Capability handling is used instead of unnecessary hard-coded generation branching where current SDK permits.

Meta's current documentation marks Voice Invocation as experimental and Speech as development/Beta only; neither is supported in production release channels.

## 21. The operator's Ray-Ban Meta Gen 3

This is an explicit physical-validation target, not an automatic vendor-support claim.

- [ ] Current Meta documentation/version dependencies reviewed for the exact hardware.
- [ ] Physical device registered/connected.
- [ ] Meta Home session/invocation path works.
- [ ] Microphone/audio input works.
- [ ] Audible feedback works.
- [ ] One harmless real action succeeds.
- [ ] Phone can remain locked/in pocket where applicable to the intended interaction.
- [ ] Wi-Fi path verified.
- [ ] Cellular path verified.
- [ ] Normal Meta AI functionality remains usable outside Meta Home.
- [ ] `docs/COMPATIBILITY.md` updated with evidence/date/notes.

## 22. Other Wearables

For any additional wearable marked Meta Home validated:

- [ ] Current vendor documentation supports the device/capabilities used.
- [ ] Required firmware/app dependencies checked.
- [ ] Physical device used for validation.
- [ ] Baseline voice/audio path tested.
- [ ] Harmless real action succeeds.
- [ ] Device-specific limitations recorded.
- [ ] Compatibility evidence recorded.

Do not copy validation status from another model.

## 23. Optional Camera Capability

Only applicable after implemented:

- [ ] Current DAT camera requirements verified.
- [ ] Permission flow works.
- [ ] Capability is gated to supported hardware.
- [ ] Baseline voice control remains usable without camera.
- [ ] Privacy/security review completed.
- [ ] Physical capability test recorded.

## 24. Optional Display Capability

Only applicable after implemented:

- [ ] Current DAT Display requirements verified.
- [ ] Capability is gated to supported display hardware.
- [ ] Baseline voice/audio control remains usable without display.
- [ ] Physical display behavior tested.
- [ ] Device-specific limitations recorded.

## 25. Secret Handling

- [ ] Repository secret scan finds no real credentials.
- [x] `.env.example` contains no real secrets.
- [x] Dockerfiles contain no real secrets.
- [ ] Built images contain no intended credentials.
- [ ] Normal logs contain no credentials.
- [ ] Host `logs/meta-home.log`, `logs/provider-diagnostics.json`, and `logs/upgrader.log` contain no credentials and stay out of Git.
- [ ] CI artifacts contain no credentials.
- [x] Provider state is excluded from Git/artifacts.
- [ ] Docker/ACR local authentication state is excluded from Git.


## 27. CI Artifacts

- [x] `meta-home-build` exists for applicable run.
- [x] `docker-images-multiarch` exists for applicable run.
- [ ] OCI archives correspond to the build.
- [ ] SHA-256 checksums correspond to the archives.
- [x] `test-reports` exists when tests generated reports.
- [ ] Artifacts do not contain intended secrets/provider state.

## 28. Versioning

- [ ] Application/container version convention documented.
- [x] ACR images use versioned tags.
- [x] Deployment version can be identified from operations/health metadata as designed.
- [x] Release does not depend solely on `latest`.
- [ ] Known-good previous version is retained for rollback.
- [ ] ACR retains the last 10 numeric builds for rollback, including the newest published build.

## 29. Rollback

- [ ] Select previous known-good version.
- [ ] `docker compose pull` succeeds.
- [ ] `docker compose up -d` succeeds.
- [ ] `/v1/health` succeeds.
- [ ] Provider authentication/state remains valid or documented recovery performed.
- [ ] Harmless real action succeeds after rollback.
- [ ] Rollback result is recorded.

## 30. Restart/Recovery

- [x] Meta Home container restart recovers.
- [x] Meta Home container recreation recovers.
- [x] alexaproxy restart recovers.
- [x] alexaproxy recreation preserves intended state.
- [ ] Docker/host restart recovers on validated runtime target.
- [ ] Cloudflare reconnects after applicable restart/network recovery.
- [x] Harmless action succeeds after recovery.

## 31. Security-Sensitive Actions

Verify the public action surface:

- [x] Lock, unlock, open, and close are absent until an administrator enables that direction.
- [x] An enabled lock, unlock, open, or close action does not call Alexa until the same client returns the server's single-use confirmation.
- [ ] A spoken yes on the glasses completes one enabled lock or open action, and a missing yes does not.
- [ ] A confirmed lock or unlock attempt leaves Android logcat lines for `action_execute` / `action_result` and meta-home logs for confirmation and the alexaproxy command outcome, without tokens, serials, confirmation IDs, or the unlock voice code. A failed provider command or history read may include a redacted provider error with four-digit runs and four spoken digit words removed.
- [x] alarm disarm;
- [x] purchase/payment;
- [x] arbitrary shell command;
- [x] arbitrary URL execution;
- [x] arbitrary provider text/action bypassing server authorization.

The checked confirmation item is covered by the server test `TestHighRiskLockRequiresSpokenConfirmation`. Evidence E18 records the operator's 2026-12-24 glasses run: spoken yes completed front-door unlock and lock, and he watched the deadbolt move. The glasses yes/no item stays open because a missing or declined yes was not repeated in that run.

## 32. Release Gate

A release/phase is ready only when:

- [ ] relevant automated tests pass;
- [ ] relevant runtime/physical tests pass;
- [ ] documentation reflects actual implementation;
- [ ] compatibility claims match evidence;
- [ ] known blockers/risks are documented;
- [ ] no required security acceptance item is knowingly bypassed;
- [ ] no `AGENTS.md` stop condition was silently overridden.

## Evidence Record Template

Use this for important manual validation:

```text
Date:
Tester:
Target/device/host:
Software/image version:
Test performed:
Expected result:
Actual result:
Pass/fail:
Evidence/notes:
Known limitations:
```

## Evidence Log

### E1 - Pipeline build and ACR publication

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: CI hosted agent (ubuntu-latest), private ACR metahome
Software/image version: builds 787 and 788
Test performed: Full backend/container build with ACR_PUBLISH_ENABLED=true
Expected result: Go vet + tests pass, amd64/arm64 images build, both images push to ACR
Actual result: Pipeline succeeded; meta-home:788 and meta-home-alexaproxy:788 present in ACR
Pass/fail: Pass
Evidence/notes: Go 1.25.0 via GoTool@0 (exact version required); gotestsum@latest (v1.12.0 fails to build on Go 1.25). Manifest platform inspection not yet recorded.
Known limitations: OpenAPI validator not yet configured; no Android project yet.
```

This evidence predates the pipeline split. It establishes the backend/container build and ACR behavior only; a post-split server-pipeline run and the new Android-pipeline run remain open above.

### E2 - Windows Docker Desktop runtime

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: Windows Pro PC, Docker Desktop, WSL 2 engine, Linux containers (deployment folder the deployment directory)
Software/image version: meta-home:788, meta-home-alexaproxy:788
Test performed:
  - ACR login with dedicated service principal meta-home-pull-windows
    (role: Container Registry Repository Reader); docker compose pull; up -d
  - Check 1: containers running; alexaproxy args include --state-dir /data --allow-all
  - Check 2: alexaproxy /status auth.state ok (via API key on private network)
  - Check 3: meta-home /v1/health status ok, version 788, provider ok
  - Check 4: alexaproxy /command succeeds
  - Check 5: POST /v1/actions/execute porch_lights_on and porch_lights_off ->
    accepted:true, light physically switched on and off
  - Check 6a: same requestId re-sent after manually switching light off ->
    same response returned, light stayed off (no duplicate execution)
  - Check 6b: unknown_action for unlock_front_door
  - Check 6c: unauthorized for unknown CF-Access-Client-Id
  - Check 6d: action_blocked for disabled good_night
  - Check 7: docker compose down / up -d -> alexaproxy auth.state still ok
Expected result: All checks pass
Actual result: All checks pass
Pass/fail: Pass
Evidence/notes:
  - Amazon sign-in performed with a temporary alexaproxy:787 container writing to the
    alexaproxy-state volume, exposed to the Windows browser at 127.0.0.1:8788 through an
    alpine/socat relay; sign-in persisted into the 788 containers (image update).
  - alexaproxy /command needs a target device; each action sets "device" in config/actions.json.
  - Server-side allow-list used test client id (Cloudflare not yet configured).
  - Windows edition not separately recorded; sections 13 and 14 both checked at the operator's direction.
Known limitations: push-denial test, credential revocation, host reboot,
  rollback, and auth-expiry handling not yet tested.
  Cloudflare external path is covered later by Evidence E3.
```

### E3 - Cloudflare external path

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: Windows deployment the deployment directory, public hostname the public Meta Home hostname, phone browser
Software/image version: meta-home:792 and meta-home-alexaproxy:792
Test performed:
  - Named tunnel ingress is the public Meta Home hostname -> http://meta-home:8080. No host ports are published.
  - validation-scripts/cloudflare-tunnels.ps1 at 16:25 local time
  - Test A: no service token, GET /v1/health -> Cloudflare 403
  - Test B: valid service token, GET /v1/health -> 200
  - Test C: valid service token, GET /v1/actions -> 200, porch_lights_on and porch_lights_off listed
  - Test D: wrong service-token secret -> Cloudflare 401
  - Test E1: porch_lights_on -> 200, accepted true
  - Test E2: porch_lights_off -> 200, accepted true
  - Phone browser, Wi-Fi off, GET /v1/health -> Cloudflare 403, App AUD matches the Meta Home Access application
Expected result: strangers are blocked, a valid token can run the porch-light actions, and the phone is blocked without the service token
Actual result: All of those results occurred
Pass/fail: Pass for the checked items in section 18
Evidence/notes:
  - Log: validation-scripts/meta-home-test-2026-12-11_162528.txt
  - Cloudflare strips CF-Access-Client-Id. meta-home:792 verifies Cf-Access-Jwt-Assertion and allow-lists the common_name claim.
  - Signing keys are a host file mounted into meta-home. meta-home is not on the egress network.
  - An earlier 16:24 run failed E1/E2 with invalid_request because PowerShell passed a broken JSON body to curl.exe. The script now sends the body from a file.
Known limitations: the phone browser cannot send the service token. The authenticated phone app run is Evidence E4. Cellular is Evidence E5. Home Wi-Fi is Evidence E6.
```

### E4 - Phone app

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: the operator's phone, debug build of com.cwhateverc.metahome, public hostname the public Meta Home hostname
Software/image version: local debug app against meta-home:792
Test performed: the operator installed the debug app from Android Studio and reported that it worked
Expected result: the phone stores the Cloudflare service token and completes an authenticated Meta Home call
Actual result: the operator reported the app worked
Pass/fail: Pass for package, local debug build, and secure storage of the service token (sections 10 and 19). Cellular is Evidence E5.
Evidence/notes:
  - The app keeps the service token in EncryptedSharedPreferences. A successful authorized call is the evidence that storage was used. No request log was captured for this run.
  - This report does not name the action or the network. Cellular was reported afterward.
Known limitations: home Wi-Fi is Evidence E6. Authentication-failure, backend-down, and provider-down feedback were not part of this report. Google Play internal testing was not used.
```

### E5 - Phone app on cellular

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: the operator's phone, debug build of com.cwhateverc.metahome, Wi-Fi off, public hostname the public Meta Home hostname
Software/image version: local debug app against meta-home:792
Test performed: the operator reported the app works with Wi-Fi off
Expected result: an authenticated Meta Home call succeeds on cellular
Actual result: the operator reported it works with Wi-Fi off
Pass/fail: Pass for external cellular access (sections 18 and 19, Phase 5 cellular check, Phase 6 cellular check)
Evidence/notes:
  - This is the follow-up to E4. No request log was captured. The action name was not repeated.
Known limitations: home Wi-Fi is Evidence E6. Wearable Wi-Fi and cellular checks stay open.
```

### E6 - Phone app on home Wi-Fi

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: the operator's phone, debug build of com.cwhateverc.metahome, Wi-Fi on, public hostname the public Meta Home hostname
Software/image version: local debug app against meta-home:792
Test performed: the operator reported Wi-Fi on also worked
Expected result: an authenticated Meta Home call succeeds on home Wi-Fi
Actual result: the operator reported Wi-Fi on also worked
Pass/fail: Pass for home Wi-Fi (section 19, Phase 6 Wi-Fi check)
Evidence/notes:
  - Follow-up to E4 and E5. No request log was captured. The action name was not repeated.
Known limitations: authentication-failure and provider-down feedback are still open. Backend-down feedback is Evidence E7. Google Play internal testing was not used. Wearable Wi-Fi and cellular checks stay open.
```

### E7 - Server stopped

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: the operator's phone, debug build of com.cwhateverc.metahome, Meta Home server stopped
Software/image version: local debug app
Test performed: the operator stopped the server and opened the app
Expected result: concise failure feedback, no command list presented as available
Actual result: the app showed and spoke "Can't reach Meta Home"
Pass/fail: Pass for backend unavailable (section 19, Phase 6)
Evidence/notes: the operator confirmed the message after the command area was updated to state it. No request log was captured.
Known limitations: a bad service token is Evidence E8. Alexa unavailable is still open.
```

### E8 - Bad service token

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: the operator's phone, debug build of com.cwhateverc.metahome, wrong Cloudflare client secret
Software/image version: local debug app
Test performed: the operator replaced the client secret with a wrong value
Expected result: concise not-authorized feedback
Actual result: "Not authorized" occurred
Pass/fail: Pass for authentication failure (section 19, Phase 6)
Evidence/notes: the operator confirmed the message. The real secret must be restored from notes.local.txt. No request log was captured.
Known limitations: Alexa unavailable is Evidence E9.
```

### E9 - alexaproxy stopped

```text
Date: 2026-12-11
Tester: the operator
Target/device/host: the operator's phone, debug build of com.cwhateverc.metahome, alexaproxy container stopped
Software/image version: local debug app
Test performed: the operator stopped alexaproxy and used the app
Expected result: concise failure feedback, not a success
Actual result: the app said "Can't reach Meta Home"
Pass/fail: Pass for provider unavailable (section 19, Phase 6). The operator accepted that sentence.
Evidence/notes: The same sentence is used when the Meta Home server is stopped. alexaproxy should be started again after this test.
Known limitations: Google Play internal testing was not used.
```

### E10 - Google Play internal-testing build

```text
Date: 2026-12-12
Tester: the operator
Target/device/host: Android phone, Google Play internal-testing track
Software/image version: Not recorded
Test performed: the operator reported that the Play-installed app was installed and commands run
Expected result: the Play-delivered app installs and can execute home commands
Actual result: the operator reports commands run successfully
Pass/fail: Pass for Play delivery and command execution
Known limitations: exact build, action, and network type were not recorded; this is not DAT/glasses validation
```

### E16 - Play internal-testing build with Meta AI (2026-12-15)

```text
Date: 2026-12-15
Tester: the operator
Target/device/host: Google Play internal-testing build of com.cwhateverc.metahome
Test performed:
  - Meta AI Developer Mode was on.
  - Opened Meta Home and followed its prompts.
Expected result: the Play-installed app can connect through Meta AI.
Actual result: the operator reports that it worked.
Pass/fail: Pass for this Play build connecting with Meta AI Developer Mode on.
Known limitations: Play version code was not recorded. A spoken home command and locked-screen behavior were not repeated on this build. In Meta AI the app is Possum, under App connections > Developer mode apps.
```

### E17 - Glasses command, phone locked and unlocked (2026-12-15)

```text
Date: 2026-12-15
Tester: the operator
Target/device/host: the operator's phone and Meta glasses, after the containers were moved to the deployment host
Test performed: a glasses command with the phone unlocked, and a glasses command with the phone locked
Expected result: both succeed
Actual result: the operator reports both succeeded
Pass/fail: Pass for a glasses command in both phone states
Known limitations: the spoken phrase, app build, and whether the screen was off were not recorded for this report
```

### E11 - Dynamic Echo inventory automated verification

```text
Target: backend and Android source/tests
Test performed:
  - Backend: `go test ./...` in the Go 1.25 container
  - Android: `gradlew --rerun-tasks test :app:assembleDebug`
Expected result: inventory is authenticated, serials stay private, only current online Echoes can be targeted, idempotency distinguishes targets, and Android request/parsing tests pass
Actual result: all backend tests passed; Android unit tests and debug build passed
Pass/fail: Pass for the automated API/client cases listed in section 2
Known limitations: no live alexaproxy inventory request or physical Android UI/device-selection test was performed
```

### E12 - ACR update script mocked verification

```text
Target: scripts/Update-MetaHome.ps1 with mocked Azure CLI and Docker commands
Test performed: default latest-common-build selection, explicit build override, missing-peer-tag rejection, and mocked deploy/health verification
Expected result: only a build present in both ACR repositories is selected, and deployment verifies the selected image and Meta Home health
Actual result: all mocked cases passed
Pass/fail: Pass for tag selection and script control flow
Known limitations: no live Azure authentication, ACR pull, host update, or alexaproxy volume-persistence test was performed
```

### E13 - DAT Beta registration and voice-triggered app launch (partial)

```text
Date: 2026-12-15
Tester: the operator
Target/device/host: local debug APK com.cwhateverc.metahome on the operator's Ray-Ban Meta Gen 2
Developer Center version: 6.0.0, Ready, published to Beta
Test performed:
  - Registered Meta Home with the Developer Center/Beta configuration.
  - Said "Hey Meta, start Possum"; Meta Home opened.
  - Captured Logcat beginning before the voice-triggered launch.
Expected result: registration succeeds, the voice-invocation stream becomes ready, Meta Home acknowledges the invocation, DAT Speech starts, and a harmless allow-listed command is processed.
Actual result:
  - PASS: registration_state=REGISTERED and the activity received a voice-origin intent (voice_invocation=true).
  - FAIL / blocked: voice_stream_state=STOPPED; two known devices reported wearable_link_state=DISCONNECTED.
  - No launch_app_invocation_received, invocation acknowledgment, device-session start, microphone permission result, speech_state=STARTED, transcription, phrase match, or action result was logged.
  - Phone UI remained at "Connecting to your glasses..."; Meta AI reported it could not send the command.
Pass/fail: Partial pass for registration and voice-triggered app launch only; DAT stream, Speech, and action execution remain unvalidated.
Known limitations: The log establishes DAT LinkState=DISCONNECTED, not that Meta AI's own glasses connection is down. No backend/action request was observed. Previously reported device context was Ray-Ban Meta Gen 2 Wayfarer, firmware 131, Meta AI 302.0.0.22.166; those versions were not reconfirmed in this capture.
Next step: investigate why the DAT voice stream has no active device link while Meta AI can launch the app; do not change backend/action mapping until a transcription is observed.
```

### E14 - Missing Bluetooth connect permission blocked the DAT link

```text
Date: 2026-12-15
Tester: the operator, with a follow-up permission check on the connected phone
Target/device/host: installed local debug APK com.cwhateverc.metahome
Test performed:
  - Reviewed the 09:45 voice-launch Logcat after "Hey Meta, start Possum".
  - Checked runtime permission state.
  - Granted android.permission.BLUETOOTH_CONNECT, force-stopped the app, and launched it again.
Expected result: the DAT link can become active and the voice-invocation stream can start.
Actual result:
  - At 09:45 the voice intent arrived, the stream stayed STOPPED, and both device links stayed DISCONNECTED. No LaunchApp callback was logged.
  - DAT logged SecurityException: Need android.permission.BLUETOOTH_CONNECT permission during Wearables.initialize. dumpsys showed that permission granted=false.
  - After the grant and a normal relaunch, wearable_link_state=CONNECTED and voice_stream_state=STARTED.
Pass/fail: Pass for identifying the missing runtime permission and restoring the DAT link and voice stream. Fail remains for voice acknowledgment, Speech, and action execution; the successful relaunch was not a voice command.
Known limitations: device identifiers from the DAT log are omitted. Meta AI's spoken result after the grant was not captured.
```

### E15 - Locked phone, screen off, kitchen on (2026-12-15)

```text
Date: 2026-12-15
Tester: the operator
Target/device/host: local debug APK com.cwhateverc.metahome on the operator's Ray-Ban Meta Gen 2
Test performed:
  - Phone locked, screen off.
  - Said "Hey Meta, start Possum," then "turn on kitchen."
Expected result: Possum accepts the launch and runs the allow-listed kitchen-on action without the phone being unlocked.
Actual result: the operator reports that it worked.
Pass/fail: Pass for this locked, screen-off command. Logcat was not captured, so stream, speech, and acknowledgment states were not recorded separately.
Known limitations: one command, one report. Does not by itself validate every phrase, audio feedback, or a second wearable.
```

### E16 - Household default Echo automated and admin-page verification

```text
Date: 2026-12-17
Tester: agent
Target/device/host: backend tests, Android unit tests, and a local /admin mock of the new Default Echo panel
Test performed:
  - Backend: `go test ./...` in the Go 1.25 container
  - Android: `gradlew --rerun-tasks test :app:assembleDebug`
  - Browser: opened the admin page, selected Garage Echo, saved it, reloaded, and checked a 390px-wide layout
Expected result: the administrator can save a household default Echo, GET /v1/devices returns that opaque ID without serials, a request Echo still overrides the default, and Android uses a saved phone Echo before the household default
Actual result: backend tests passed; Android unit tests and debug build passed; the mocked admin page listed Kitchen Echo and Garage Echo, saved Garage Echo, and kept that selection after reload
Pass/fail: Pass for the automated API/client cases and the mocked admin-page flow
Known limitations: no live Cloudflare Access /admin session, live alexaproxy inventory, or physical Android phone/glasses check was performed
```

### E18 - Glasses front-door unlock and lock (2026-12-24)

```text
Date: 2026-12-24
Tester: the operator
Target/device/host: the operator's glasses and the Meta Home phone/server path after the combined unlock command
Software/image version: not recorded
Test performed:
  - Launched Meta Home from the glasses. The operator reported the wake/open phrase as "hey meta open, open have".
  - Said "unlock front door", then yes when prompted.
  - Said "lock front door", then yes when prompted.
  - Watched the deadbolt.
Expected result: after a spoken yes, the Level front door unlocks and locks. Unlock does not wait for the operator to answer an Echo voice-code prompt.
Actual result: the operator reports both commands worked. He visually watched the deadbolt unlock and lock.
Pass/fail: Pass for this glasses unlock and lock with spoken confirmation and a visible deadbolt change.
Known limitations: glasses model, phone lock state, network type, server build number, Logcat, and server logs were not recorded. Alexa spoken replies were not separately reported. A missing yes, walking-home use, and `/admin` diagnostics copy were not part of this report. Fail-closed unlock cases remain covered by server tests.
```

### E19 - Host Meta Home logs survive container recreation (2026-12-27)

```text
Date: 2026-12-27
Tester: operator report from the deployment host
Target/device/host: the deployment host, Compose folder C:\Users\culle\meta-home, meta-home build 894
Test performed:
  - The running meta-home container was missing ./logs:/app/logs and META_HOME_LOG_DIR because the host compose.yml was stale.
  - Host compose.yml was updated with the logs mount and log-directory environment, the logs directory was created, and meta-home was recreated with Compose.
  - meta-home was recreated a second time, then logs/meta-home.log was read.
Expected result: earlier JSON lines remain in logs/meta-home.log after container recreation.
Actual result: after the first recreate, the host file contained file logging enabled and meta-home listening for version 894. After the second recreate, those earlier lines remained and later stop/start lines were appended. The container then had C:\Users\culle\meta-home\logs mounted at /app/logs and META_HOME_LOG_DIR=/app/logs.
Pass/fail: Pass for host meta-home.log persistence across Compose recreation on this host.
Known limitations: /admin provider diagnostics were still in-memory on build 894 and cleared on recreate. This evidence does not cover an /admin image install or the later diagnostics persistence change.
```

## Related Documents

```text
README.md
AGENTS.md
SECURITY.md
docs/ARCHITECTURE.md
docs/COMPATIBILITY.md
docs/IMPLEMENTATION_PLAN.md
docs/IMPLEMENTATION_CHECKLIST.md
docs/DOCKER_DEPLOYMENT.md
docs/ACR_SETUP.md
docs/ALEXAPROXY.md
docs/DEVELOPER_HANDOFF.md
contracts/openapi.yaml
compose.yml
```
