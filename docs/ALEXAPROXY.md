# Meta Home alexaproxy Integration

## Purpose

This document defines how Meta Home integrates the community `alexaproxy` project as the initial Amazon Alexa provider.

alexaproxy is a replaceable provider dependency behind Meta Home's `AlexaAdapter`. It is not the public Meta Home API and must not become a direct Internet-facing execution endpoint.

Upstream project:

```text
https://github.com/akhilcacharya/alexaproxy
```

## Current Upstream Facts to Verify Before Implementation

The current upstream README describes alexaproxy as:

- a small Go binary;
- an HTTP API for controlling Amazon Echo devices;
- `GET /devices` for listing Echo devices (not Alexa smart-home devices or groups);
- supporting browser-based Amazon sign-in;
- saving/reusing the authentication token across restarts;
- exposing self-documentation at `/`, `/agent`, and `/openapi.json`;
- reporting authentication state via `X-Alexa-Auth` and a `login_required` error when authentication is broken;
- using an unofficial/private Alexa API through alexa-cli;
- potentially breaking if Amazon changes that private API.

Meta Home implementation must inspect current upstream documentation/code at implementation time rather than assuming these details never change.

---

## Architecture Position

```text
Meta Home Android
      |
      v
Meta Home HTTP API
      |
server-side action authorization
      |
      v
AlexaAdapter
      |
      v
AlexaproxyClient
      |
private Docker network
      |
      v
alexaproxy
      |
      v
Amazon Alexa
```

The Android application never talks directly to alexaproxy.

Cloudflare never routes directly to alexaproxy.

---

## Why the Adapter Boundary Matters

alexaproxy depends on unofficial Amazon interfaces. That dependency must be isolated.

Meta Home's public API communicates in stable internal concepts such as:

```text
porch_lights_on
good_night
```

The provider implementation converts approved internal action IDs into the provider operations supported by the verified alexaproxy API.

If alexaproxy stops working in the future, replace the `AlexaAdapter` implementation rather than redesigning:

- Android;
- wearable integration;
- Cloudflare;
- Meta Home public HTTP contract;
- action authorization.

---

## Upstream API Discovery

Before coding alexaproxy calls:

- [ ] Read current upstream `README.md`.
- [ ] Inspect current `/openapi.json` behavior/specification.
- [ ] Inspect current `/agent` documentation if useful.
- [ ] Identify the exact route needed for one harmless proof action.
- [ ] Identify request format.
- [ ] Identify response format.
- [ ] Identify authentication-required behavior.
- [x] Confirm upstream supports selecting the state directory with `--state-dir` and stores `credentials.json` in that selected directory.
- [x] Meta Home standardizes the alexaproxy container state directory as `/data`.
- [ ] Do not invent route names or request fields.

Verified against the current upstream README and route implementation on 2026-12-12, and `/ask`, `/command`, and `/history` again on 2026-12-23:

- `GET /devices` returns Echo entries with `name`, `serial`, `family`, `type`, and `online`.
- `POST /command` sends a voice command and does not return Alexa's spoken reply.
- `POST /ask` sends a voice command and returns Alexa's spoken reply. Parameters are `text`, optional `device`, and optional `timeout` in seconds (upstream default 15, max 60). The JSON success body includes `ok`, `device`, `question`, and `response`. `/ask` matches history by requiring the recorded utterance to contain the first 20 characters of the sent text.
- `GET /history` returns recent voice activity. Optional `limit` defaults to 10. Each record includes `timestamp`, `device`, `recordKey`, `customerUtterance`, and `alexaResponse`. Upstream documents `device` as the serial from `recordKey`.
- No documented endpoint lists Alexa smart-home devices or groups.
- Meta Home exposes only the Echo name and safe metadata; it hashes serials into opaque selection IDs and never returns serial numbers to Android.
- Meta Home sends one alexaproxy conversation at a time. A later command, device-list read, or admin Echo lookup waits until the current command or unlock history check finishes. `GET /v1/health` does not wait on that queue.
- If Amazon rate-limits an ordinary command or the Echo list, Meta Home retries that same call up to two more times. A non-429 provider rejection is not retried.
- Unlock sends the catalog's fixed unlock text together with the admin-stored four-digit code, spoken as digit words with `0` as `zero`, in one `/command`. A bare four-digit follow-up was rejected by Amazon with `Input failed to validate`. A later live check on 2026-12-23 accepted the combined digit-word command, and Level recorded the front door unlock. History is read about every 2 seconds. If Amazon rate-limits that combined command, Meta Home retries the same text up to two more times. If Amazon rate-limits `/history`, Meta Home backs off and keeps reading history. If Alexa asks for the voice code, or later says the lock is not responding, the unlock fails closed. Any other provider rejection, including `Input failed to validate`, fails closed without a retry. The reply and the code are not written to Meta Home logs, and the code is never returned to Android.
- A failed `/command` or `/history` logs the alexaproxy status and a redacted provider error, including alexaproxy HTTP 502 responses. Runs of four or more digits, and four spoken digit words in a row, are replaced before that error is written, so a voice code cannot land in the log. `/admin` shows a short list of those recent command and history results and can copy that redacted list. When host `./logs` is mounted, Meta Home keeps that list in `logs/provider-diagnostics.json` and reloads it after a container recreate.

The Meta Home repository may document verified details after inspection, but upstream behavior wins if it changes.

---

## Authentication

Upstream documentation describes browser-based Amazon sign-in that saves and reuses a token across restarts.

Meta Home needs the provider authentication state to survive container recreation and upgrades.

### Meta Home container convention

```text
alexaproxy serve --state-dir /data
alexaproxy-state:/data
/data/credentials.json
```

`/data` is Meta Home's explicit container convention. The upstream-supported behavior is the `--state-dir` option and storage of `credentials.json` in the selected state directory.

Requirements:

- [x] Start alexaproxy with `serve --state-dir /data`.
- [x] Mount the named Docker volume `alexaproxy-state` at `/data`.
- [ ] Verify at runtime that successful authentication creates `/data/credentials.json`.
- [ ] Confirm authentication survives container restart.
- [ ] Confirm authentication survives container recreation.
- [ ] Confirm authentication survives image update.
- [ ] Confirm broken/expired provider authentication is detectable.
- [ ] Never send Amazon authentication material to Android.
- [ ] Never commit Amazon authentication state to Git.
- [ ] Never put provider auth state inside a published container image.

---

## Authentication Failure Model

Upstream documentation says alexaproxy re-checks login state and uses an `X-Alexa-Auth` response header, with a clear `login_required` error when authentication must be repaired.

Meta Home should normalize verified provider authentication failures into its own provider-status/error model.

Conceptually:

```text
alexaproxy login required
        |
        v
AlexaAdapter normalized provider state
        |
        v
Meta Home API response/status
        |
        v
Android concise user feedback
```

Do not leak provider tokens/cookies or internal sensitive values in client errors.

---

## Private Network Requirement

alexaproxy remains internal to the Compose application.

Allowed:

```text
meta-home -> alexaproxy
```

Not allowed:

```text
Internet -> alexaproxy
Cloudflare -> alexaproxy
Android -> alexaproxy
wearable -> alexaproxy
```

The existing upstream project can have its own recommended network patterns, but Meta Home's architecture intentionally places alexaproxy behind Meta Home's action-authorization boundary.

---

## Docker Packaging

Meta Home packages alexaproxy as a service in the canonical root `compose.yml`.

Expected repository area:

```text
alexaproxy/
  Dockerfile
  packaging/wrapper files if required
```

Requirements:

- [ ] Container packaging remains thin and close to upstream.
- [ ] Do not fork provider behavior unnecessarily.
- [ ] Pin or otherwise make the upstream/version source traceable.
- [ ] Record the upstream revision/version used for a build where practical.
- [x] Use `/data` as the Meta Home container state directory and persist it with the `alexaproxy-state` named volume.
- [ ] Verify `/data/credentials.json` survives container restart/recreation.
- [ ] Keep service off public host ports unless a local-only debugging requirement is explicitly approved.
- [ ] Add a healthcheck only after verifying a suitable upstream endpoint/command.

---

## Multi-Platform Images

Meta Home targets:

```text
linux/amd64
linux/arm64
```

The alexaproxy container must be built/tested for both if the upstream dependencies support both architectures.

Expected private ACR image:

```text
myregistry.azurecr.io/meta-home-alexaproxy:<version>
```

Required validation:

- [ ] Build `linux/amd64`.
- [ ] Build `linux/arm64`.
- [ ] Publish multi-platform image to private ACR.
- [ ] Inspect manifest/index for both platforms.
- [ ] Runtime test on Windows Docker Desktop (`linux/amd64`).
- [ ] Runtime test on Raspberry Pi (`linux/arm64`).

Build success does not count as runtime validation.

---

## AlexaAdapter Contract

The internal interface should be minimal and provider-neutral.

Conceptual interface:

```text
AlexaAdapter
  execute(actionId) -> AlexaResult
  listEchoDevices() -> EchoDevice[]
  health() -> ProviderHealth
```

Conceptual result:

```text
AlexaResult
  accepted
  message
  providerRequestId?   optional, only if actually available
```

Do not force alexaproxy's raw API response directly into the public Meta Home API.

---

## Action Mapping

The public Meta Home client sends an approved action ID.

Example:

```text
porch_lights_on
        |
server allow-list
        |
provider mapping
        |
AlexaAdapter
        |
alexaproxy operation
```

Requirements:

- [ ] Mapping is deterministic.
- [ ] Mapping is auditable/configurable.
- [ ] Unknown action fails before provider execution.
- [ ] No arbitrary public Alexa-text passthrough.
- [ ] Provider API is not used to bypass Meta Home's high-risk-action restrictions.

---

## MVP Provider Proof

Before expanding provider functionality, prove one harmless action end to end.

Preferred categories:

- light on/off;
- harmless existing routine;
- another reversible low-risk action.

Do not use the first integration proof for:

- door unlock;
- alarm disarm;
- garage/gate opening;
- purchases/payments.

---

## Provider Health

Meta Home should distinguish at least these conceptual states if they can be determined reliably from verified provider behavior:

```text
usable/authenticated
authentication required
provider unavailable
request failed
```

Do not invent provider health signals that upstream does not actually provide.

The public health/status response should expose only what the client/operator needs and must not expose authentication material.

---

## Error Handling

Normalize provider failures.

Examples of categories Meta Home may expose after verified mapping:

```text
provider_auth_required
provider_unavailable
provider_timeout
action_failed
```

Exact public codes should be defined in `contracts/openapi.yaml`.

Rules:

- provider timeout is bounded;
- provider failure never returns false success;
- upstream internals are not blindly returned to the mobile client;
- secrets/cookies/tokens are removed from logs/errors.

---

## Logging

Meta Home can log non-sensitive provider operation metadata such as:

```text
timestamp
requestId
actionId
fixed Alexa target text
provider HTTP status
provider outcome
latency
normalized error code
confirmation issued, accepted, or rejected
```

Do not log:

- Amazon cookies/tokens;
- authentication headers;
- passwords;
- the Alexa unlock voice code;
- Alexa spoken reply text from `/ask` or `/history`;
- browser login data;
- ACR credentials;
- Cloudflare credentials;
- other sensitive provider responses.

---

## Recovery Procedure

When provider authentication breaks:

1. Meta Home identifies provider-auth-required from verified alexaproxy behavior.
2. Meta Home stops action execution through the failed provider session.
3. Operator follows the current alexaproxy sign-in/recovery flow.
4. Provider state is saved in the persistent location.
5. Health/authentication status is rechecked.
6. A harmless action is executed.
7. Meta Home resumes normal operation only after provider recovery is proven.

The exact login commands/URLs must come from current upstream documentation.

---

## Upgrade Procedure

Before upgrading alexaproxy:

- [ ] Review upstream changes.
- [ ] Check for API/OpenAPI changes.
- [ ] Check authentication/state-storage changes.
- [ ] Check dependency/platform changes.
- [ ] Build AMD64/ARM64 image.
- [ ] Run automated tests.
- [ ] Test provider state migration/persistence.
- [ ] Test one harmless real action.
- [ ] Publish versioned image.
- [ ] Keep a rollback image available.

Do not overwrite the only known-good provider image without a rollback option.

---

## Rollback

If a provider image update fails:

```text
select prior meta-home-alexaproxy version
-> docker compose pull
-> docker compose up -d
-> provider health
-> harmless action
```

Persistent provider state must be preserved unless upstream migration requirements explicitly say otherwise.

---

## Stop Conditions

Stop provider work and report the issue rather than silently changing architecture if:

- current alexaproxy cannot authenticate;
- provider state cannot be safely persisted;
- required provider action cannot be executed;
- current upstream API behavior is unclear;
- implementation would require exposing alexaproxy publicly;
- implementation would require arbitrary client-controlled Alexa commands;
- implementation would require storing Amazon credentials in Git/images;
- an incompatible upstream change prevents supported AMD64/ARM64 deployment.

A provider blocker does not authorize adding Home Assistant, direct SmartThings API integration, or another automation platform.

---

## Acceptance

alexaproxy integration is not complete until applicable checks pass in `tests/ACCEPTANCE.md`, including:

- provider authentication established;
- one harmless real action succeeds;
- provider state survives restart/recreation;
- authentication-required failure is correctly detected/normalized;
- service remains private to the backend network;
- multi-platform image works on intended runtime targets;
- no provider secrets appear in Git/logs/images/artifacts.

---

## Related Documents

```text
README.md
AGENTS.md
SECURITY.md
docs/ARCHITECTURE.md
docs/COMPATIBILITY.md
docs/DOCKER_DEPLOYMENT.md
docs/IMPLEMENTATION_PLAN.md
docs/IMPLEMENTATION_CHECKLIST.md
tests/ACCEPTANCE.md
contracts/openapi.yaml
compose.yml
```
