# Meta Home Security

## Purpose

This document defines the security model and non-negotiable security requirements for Meta Home.

Meta Home controls physical devices. Security is part of MVP design, not a later enhancement.

## Core Principles

- authenticate external callers;
- authorize every action server-side;
- expose only allow-listed actions;
- keep provider credentials private;
- use least privilege for Azure/ACR access;
- fail closed;
- keep secrets out of source control and artifacts;
- keep alexaproxy private;
- preserve auditable boundaries between client, application, provider, and registry.

## Trust Model

```text
wearable
   |
Android client
   |
Cloudflare authentication
   |
Meta Home request validation
   |
rate limit / idempotency
   |
server action allow-list
   |
AlexaAdapter
   |
private alexaproxy
   |
Amazon Alexa
```

Cloudflare authentication does not replace server action authorization.

## Public Attack Surface

The intended public application surface is the Meta Home API through Cloudflare.

Allowed external endpoints are narrowly defined by `contracts/openapi.yaml`.

alexaproxy must not be directly exposed to:

- Internet clients;
- Android;
- wearables;
- the public Cloudflare application route.

## Action Authorization

Clients submit normalized action IDs, not arbitrary provider commands.

```text
spoken request
-> deterministic normalization
-> actionId
-> server allow-list
-> fixed provider mapping
```

Requirements:

- unknown action IDs fail closed;
- ambiguous commands do not become arbitrary Alexa text;
- action mappings are explicit/auditable;
- imported or browser-edited catalogs are validated before an atomic save;
- admin tools may enable lock, unlock, open, and close only as high-risk actions that require a spoken confirmation; normal clients still submit action IDs only;
- provider APIs cannot bypass the Meta Home allow-list;
- provider failure cannot be reported as success.

## High-Risk Actions

The operator approved lock, unlock, open, and close for the next app version on 2026-12-16. They are not on by default.

- An administrator adds each one in the server catalog at `/admin`.
- The action stays off until that direction is enabled. The phone only shows enabled actions.
- The action is `risk: high`, its id ends with `_lock`, `_unlock`, `_open`, or `_close`, and its fixed Alexa text starts with that same word.
- The first execute does not call Alexa. The server returns `confirmation_required` and a single-use id that expires in 30 seconds.
- The glasses or the phone must answer yes, or the same action must be chosen again, before Alexa receives the command.
- A lost, expired, or reused confirmation does not run the action.
- A confirmed unlock sends the catalog unlock text together with the four-digit code saved on `/admin`, spoken as digit words, in one provider command. That code stays in host `config/settings.json`, is never returned to Android or to the admin page, and is never written to logs. A missing code, a remaining voice-code prompt, or a lock that does not respond fails closed.

These actions remain excluded:

- disarming alarms;
- purchases/payments;
- other irreversible physical actions that are not lock, unlock, open, or close.

Adding any of those still requires an explicit security review rather than another phrase mapping.

## Request Validation

Meta Home should validate:

- supported content type;
- request schema;
- request ID;
- action ID;
- applicable source/client fields;
- size limits where appropriate;
- authentication boundary;
- rate limit;
- idempotency.

Malformed or unauthorized requests fail without provider execution.

## Idempotency

Action execution must account for network retries.

Use `requestId` or the contract-defined equivalent so a retry does not unintentionally duplicate an action.

Test duplicate-request behavior in `tests/ACCEPTANCE.md`.

## Rate Limiting

Apply practical rate limiting at the Meta Home application boundary even when Cloudflare protection exists.

Rate limiting should prevent accidental/abusive command floods without making ordinary home control unreliable.

A second command that arrives while Alexa is still handling the first one waits for that provider conversation to finish. Amazon `429` means the call was not accepted, so Meta Home may retry that same call. Waiting and retrying must not skip authentication, the allow-list, or confirmation.

Exact thresholds should be chosen and tested during implementation rather than fabricated in this document.

## Secrets

Secrets include, as applicable:

- Cloudflare client/service credentials;
- Cloudflare tunnel credentials/tokens;
- Amazon/alexaproxy authentication data;
- API keys;
- passwords;
- client secrets;
- private keys;
- certificates containing private keys;
- registry passwords/tokens;
- other provider credentials.

Do not store secrets in:

- Git;
- `README.md`;
- `AGENTS.md`;
- `.env.example`;
- `compose.yml`;
- Dockerfiles;
- container layers;
- screenshots committed to the repo;
- normal logs;
- CI artifacts.

## `.env.example`

`.env.example` contains variable names and safe non-secret identifiers/examples only.

`.env.example` may document non-secret registry variable names and placeholder hosts. It must not embed a required public default to one operator's private registry. The operator's ACR identifiers remain documentation examples in `docs/ACR_SETUP.md`, not secrets.

Do not put actual passwords/tokens/secrets in `.env.example`.

## Runtime Environment Files

Local runtime `.env` files containing secrets must be excluded by `.gitignore`.

Treat all real secret-bearing runtime configuration as private even if the repository itself is private.

## Android Secrets

The Android application must not receive:

- Amazon/alexaproxy provider authentication state;
- CI credentials;
- ACR publication credentials;
- host runtime ACR credentials.

Client-side Cloudflare/application access credentials, when required by the selected architecture, must use an appropriate secure Android storage strategy and be independently revocable.

Do not hard-code secrets in Kotlin resources/source.

## Cloudflare Security

Target boundary:

```text
Internet/cellular
-> Cloudflare authentication
-> Cloudflare Tunnel
-> cloudflared
-> meta-home
```

Requirements:

- no inbound home-router port forwarding for normal operation;
- named/stable tunnel for intended daily deployment;
- authentication/access boundary enabled;
- client credential can be rotated/revoked;
- Meta Home still performs request/action authorization;
- when Access is configured, the origin verifies `Cf-Access-Jwt-Assertion` and allow-lists the service-token client id from the `common_name` claim;
- Access signing keys are a host-refreshed JWKS file, and meta-home does not receive Internet access to download them;
- the raw `CF-Access-Client-Id` header is not trusted once that JWT check is configured;
- alexaproxy remains private.

The remote action-catalog editor requires a verified Cloudflare Access user token whose `email` claim matches the host-configured `META_HOME_ADMIN_EMAIL`. Cloudflare application tokens use `type: app` for both browser users and service tokens; service tokens are rejected because they carry `common_name` and are not an administrator. The browser does not send a separate admin credential. The same administrator identity can save the household default Echo, the Alexa unlock voice code, and whether newer server builds install automatically. GET `/v1/admin/settings` reports only whether a code is saved. GET `/v1/admin/diagnostics` returns recent redacted provider command and history results, including the Cloudflare service-token client ID that sent the command, and omits command text, Alexa replies, serials, tokens, and the unlock voice code. The admin page can filter, sort, and copy that same redacted table, including selecting one or more current values and clearing those filters. When host `./logs` is mounted, that redacted list is stored in `logs/provider-diagnostics.json` and reloaded after a container recreate. Ordinary action endpoints, including reading the default Echo ID, continue to require their server-allow-listed service-token client identity. Android cannot write household settings and never receives the unlock voice code.

The same administrator identity can install a published build from `/admin`, and can turn automatic updates on or off in `/admin` settings. Automatic updates stay off until that setting is saved in host `config/settings.json`. meta-home does not receive the Docker socket, registry credentials, or outbound network access. It forwards an install request, including an automatic latest-build install, to the opt-in `upgrader` service on the internal `control` network. That service accepts only a shared host token, installs a numeric tag present in both `meta-home` and `meta-home-alexaproxy`, and restores the previous containers if Meta Home does not become healthy. After Meta Home is healthy, it updates itself to the matching `meta-home-upgrader` tag when that tag is published. After a healthy install, and when the upgrader starts, it deletes leftover previous/helper containers and older local copies of the Meta Home, alexaproxy, and upgrader images and leaves the tags the running containers are using. Published registry tags are unchanged. `cloudflared` is not updated. An empty upgrader token leaves remote install and automatic updates off. Android cannot read or write the automatic-update setting.

## Alexa/alexaproxy Security

alexaproxy uses unofficial/private Amazon interfaces and provider authentication material.

Requirements:

- provider auth state is server-side only;
- Meta Home starts alexaproxy with `serve --state-dir /data`;
- the named Docker volume `alexaproxy-state` is mounted at `/data`;
- the expected credential file `/data/credentials.json` is sensitive provider authentication state;
- persistent state is stored outside ephemeral image layers;
- provider state is never committed;
- provider state is never copied into CI artifacts;
- provider errors are normalized before returning to clients;
- sensitive raw provider responses are not logged;
- expired/broken login fails closed.

See `docs/ALEXAPROXY.md`.

## Container Registry

Operators choose the image source: local builds, private ACR, GHCR, Docker Hub, or another OCI registry. Registry host and credentials stay in the host `.env`. `/admin` must not change the registry host, image source, or credentials; it may only install shared numeric tags from the preconfigured registry through the opt-in upgrader, including automatic installs of the newest shared tag when that setting is on.

When using a private registry:

- prefer pull-only runtime credentials;
- prefer independently revocable host credentials/identities;
- do not store registry passwords/tokens in Git, Compose, `.env.example`, images, or logs;
- test credential revocation for the chosen registry.

The operator's private ACR production example and checklist remain in `docs/ACR_SETUP.md` (anonymous pull disabled, admin account disabled, least-privilege publish/pull identities).

## Registry Supply-Chain Boundary

Treat the operator-chosen image source as trusted software-supply-chain infrastructure.

Requirements:

- restrict who may publish images (or rebuild only from a trusted checkout for build-yourself mode);
- publish or build traceable/versioned images;
- keep the last 10 published numeric ACR builds for rollback, including the newest published build;
- retain CI build evidence/checksums when a registry publish path is used;
- test images on applicable host architectures before claiming compatibility;
- review dependency/container vulnerabilities using an approved tool before broader use.


## ACR Permissions

Because Meta Home selected `RBAC Registry + ABAC Repository Permissions`, use the current ABAC-compatible ACR repository permissions rather than assuming legacy `AcrPull`/`AcrPush` behavior.

Follow current Microsoft ACR role documentation at configuration time.

## Runtime ACR Credentials

Windows Docker Desktop and Raspberry Pi runtime access should be limited to reading/pulling the required repositories where supported.

Runtime hosts should not need CI publishing permission.

Credential/identity revocation must be tested before ACR integration is marked complete.

## Container Security

Container requirements:

- do not bake secrets into images;
- avoid unnecessary privileges;
- expose only required network paths;
- keep alexaproxy on the internal Compose network;
- use persistent volumes only for data that needs persistence;
- treat persistent provider-auth storage as sensitive; specifically, `/data/credentials.json` in the alexaproxy container must never be copied into Git, container image layers, ordinary logs, or CI artifacts;
- prefer explicit versioned image references for deployment;
- review base image/dependency security periodically.

## Windows Docker Desktop

Windows targets are Windows 10 Pro and Windows 11 Pro using Docker Desktop Linux containers.

Native Windows containers are out of scope.

Protect ACR/runtime credentials independently from the project files stored on Windows/OneDrive.

Do not commit Docker authentication files, local `.env` files, or provider data directories.

## Raspberry Pi

Treat the Pi as a privileged home-control host.

Requirements:

- keep OS/Docker reasonably maintained;
- restrict login/admin access;
- do not expose Meta Home through router port forwarding;
- protect runtime ACR credentials;
- protect provider persistent state, including the `alexaproxy-state` volume containing `/data/credentials.json`;
- remove/revoke access if the host is retired or compromised.

## Logging

Allowed operational logging may include:

```text
timestamp
requestId
actionId
normalized outcome
normalized error code
latency
service version/build metadata
```

Do not log:

- Cloudflare secrets;
- Amazon cookies/tokens;
- ACR credentials;
- access tokens;
- passwords;
- the Alexa unlock voice code;
- authentication headers;
- complete secret-bearing environment dumps.

Host log files under `logs/`, including `provider-diagnostics.json`, use the same rules. Keep that directory on the deployment host, out of Git, and readable only by the host administrator.

## Error Responses

Client errors should be concise and normalized.

Do not return:

- stack traces containing secrets;
- environment dumps;
- provider tokens/cookies;
- internal credentials;
- unnecessary infrastructure details.

## Wearable Privacy

Wearable integrations must follow current Meta DAT permission/lifecycle requirements.

Only access microphone/camera/display capabilities required for the active Meta Home interaction.

Do not add background capture or recording behavior that is not required by the approved feature.

Camera/display features remain optional and require their own validation/security review when implemented.

## Dependency Risk

alexaproxy is explicitly an unofficial provider dependency.

Do not interpret a working integration today as assurance of future availability.

Keep the provider behind `AlexaAdapter` so provider replacement does not require weakening the public API/security model.

## Credential Rotation and Revocation

Document/test rotation or revocation for applicable credentials:

- Cloudflare client/application credential;
- Cloudflare tunnel credential as applicable;
- ACR runtime access;
- CI publishing identity;
- provider authentication recovery.

If a phone/host credential is believed compromised, revoke access before trying to preserve convenience.

## Backup and Recovery

Recovery material may include:

- source control;
- versioned private ACR images;
- CI OCI image archives/checksums;
- non-secret configuration documentation;
- protected provider state backup only if an approved secure backup method is explicitly implemented.

Never place sensitive provider/auth state in ordinary CI artifacts just for convenience.

## Security Testing

Before MVP completion test:

- [ ] unauthenticated external request fails;
- [ ] invalid authentication fails;
- [ ] unknown action fails;
- [ ] malformed action fails;
- [ ] duplicate request does not unintentionally repeat action;
- [ ] rate limiting behaves as intended;
- [ ] provider-auth-required fails closed;
- [ ] provider unavailable does not report success;
- [ ] alexaproxy is not publicly reachable;
- [ ] no secrets appear in Git;
- [ ] no secrets appear in built images;
- [ ] no secrets appear in normal CI artifacts/logs;
- [ ] Windows runtime ACR access cannot perform unintended push;
- [ ] Pi runtime ACR access cannot perform unintended push;
- [ ] ACR credential/role revocation test succeeds.

## Incident Response

If a client or host is lost/compromised:

1. revoke applicable external/application credential;
2. revoke applicable ACR runtime access;
3. rotate any credential that may have been exposed;
4. inspect relevant logs for unusual action IDs/outcomes;
5. verify provider account state;
6. reissue only the minimum access needed;
7. re-run applicable acceptance tests.

Do not rely on obscurity of the hostname or repository as protection.

## Security Stop Conditions

Stop implementation and report the issue if the requested design would require:

- public direct alexaproxy access;
- arbitrary shell execution;
- arbitrary public provider-text execution;
- committing secrets;
- disablement of the server allow-list;
- use of ACR admin credentials as the normal deployment model;
- broad CI permissions when narrower permissions are sufficient;
- high-risk physical actions without explicit security review;
- bypassing authentication because setup is inconvenient.

## Related Documents

```text
README.md
AGENTS.md
docs/ARCHITECTURE.md
docs/COMPATIBILITY.md
docs/DOCKER_DEPLOYMENT.md
docs/ACR_SETUP.md
docs/ALEXAPROXY.md
docs/IMPLEMENTATION_PLAN.md
docs/IMPLEMENTATION_CHECKLIST.md
tests/ACCEPTANCE.md
contracts/openapi.yaml
compose.yml
```
