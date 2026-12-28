# Meta Home Private Azure Container Registry Setup

## Purpose

Operator/admin checklist for creating, securing, connecting, validating, and operating the private Azure Container Registry (ACR) used by Meta Home.

This file belongs at:

```text
docs/ACR_SETUP.md
```

## Current Registry Configuration

```text
Resource group: meta-home-rg
Registry name: metahome
Registry login server: myregistry.azurecr.io
SKU: Basic
Role assignment permissions mode: RBAC Registry + ABAC Repository Permissions
```

The registry hostname and resource identifiers are not credentials.

## 1. Registry Creation

- [x] Create/select resource group `meta-home-rg`.
- [x] Create registry `metahome`.
- [x] Select Basic SKU.
- [x] Configure a private/authenticated registry rather than public image distribution.
- [x] Select `RBAC Registry + ABAC Repository Permissions` role assignment permissions mode.
- [ ] Record Azure subscription used by the registry in private operator notes.
- [ ] Record Azure region in private operator notes.

## 2. Security Configuration

- [ ] Confirm anonymous/unauthenticated pull is disabled.
- [ ] Confirm ACR admin account is disabled.
- [ ] Keep provider/registry credentials out of Git.
- [ ] Keep ACR credentials out of `.env.example`.
- [ ] Keep ACR credentials out of `compose.yml`.
- [ ] Keep ACR credentials out of Dockerfiles/image layers.
- [ ] Keep ACR credentials out of normal CI logs/artifacts.
- [ ] Use Microsoft Entra identities or approved scoped runtime credentials instead of the registry admin account.

## 3. ABAC Role Model

This registry uses:

```text
RBAC Registry + ABAC Repository Permissions
```

Microsoft documents that legacy ACR roles such as `AcrPull`, `AcrPush`, and `AcrDelete` are not honored in ABAC-enabled registries. Use the current ABAC-compatible ACR repository roles instead.

Target authorization model:

```text
CI publishing identity
    -> repository write/publish permission
    -> repository delete permission for post-publish retention

Windows Docker Desktop runtime
    -> repository read/pull permission

Raspberry Pi runtime
    -> repository read/pull permission
```

- [ ] Identify the CI publishing identity.
- [ ] Assign `Container Registry Repository Contributor` (or equivalent ABAC-compatible publish and delete permission) on `meta-home`, `meta-home-alexaproxy`, and `meta-home-upgrader`. Writer/publish permission alone cannot delete older tags.
- [ ] Add catalog/list permissions only if required by the pipeline's actual operations.
- [ ] Configure Windows runtime pull/read permission.
- [ ] Configure Raspberry Pi runtime pull/read permission.
- [ ] Prefer repository-level conditions for `meta-home` and `meta-home-alexaproxy` when practical.
- [ ] For remote install, create a per-host registry token whose scope map allows only `content/read` and `metadata/read` on `meta-home`, `meta-home-alexaproxy`, and `meta-home-upgrader`. Do not assign a writer role. See `docs/DOCKER_DEPLOYMENT.md`.
- [ ] Verify runtime identities cannot perform unintended image publication.


## 7. Image Repositories

Expected production repositories:

```text
meta-home
meta-home-alexaproxy
```

Expected versioned references:

```text
myregistry.azurecr.io/meta-home:<version>
myregistry.azurecr.io/meta-home-alexaproxy:<version>
```

- [ ] Establish the version/tag convention.
- [ ] Do not depend exclusively on `latest`.
- [ ] After each successful publish, keep only the last 10 numeric build tags in each Meta Home repository, counting the build just published.
- [ ] Record image digest where operationally useful.

## 8. Multi-Platform Publication

Required platforms:

```text
linux/amd64
linux/arm64
```

- [ ] CI initializes Docker Buildx.
- [ ] Build Meta Home for AMD64 and ARM64.
- [ ] Build alexaproxy for AMD64 and ARM64 when its Dockerfile is implemented.
- [ ] Push versioned images to private ACR.
- [ ] Inspect published Meta Home image manifest/index.
- [ ] Confirm `linux/amd64` entry.
- [ ] Confirm `linux/arm64` entry.
- [ ] Inspect alexaproxy manifest/index when implemented.
- [ ] Confirm both platforms there too.

## 9. OCI CI Artifacts

ACR is the normal deployment source, but CI should retain OCI artifacts/checksums for build evidence and offline recovery.

- [ ] `docker-images-multiarch` artifact exists.
- [ ] Meta Home OCI archive exists when built.
- [ ] alexaproxy OCI archive exists when built.
- [ ] SHA-256 checksum files exist.
- [ ] Artifact generation remains independent of whether ACR publication is enabled.

## 10. Windows 10/11 Pro Runtime

Target:

```text
Windows 10 Pro or Windows 11 Pro
Docker Desktop
Linux containers
WSL 2 preferred
linux/amd64
```

- [ ] Docker Desktop installed and running.
- [ ] Docker Desktop targets Linux containers.
- [ ] WSL 2 selected/preferred where supported.
- [ ] Create/configure runtime pull/read identity or credential.
- [ ] Authenticate Docker to private ACR using approved runtime method.
- [ ] Pull Meta Home image.
- [ ] Pull alexaproxy image.
- [ ] Confirm AMD64 platform is selected.
- [ ] Verify runtime credential cannot perform unintended push operations.
- [ ] Run `docker compose pull`.
- [ ] Run `docker compose up -d`.
- [ ] Verify `/v1/health`.
- [ ] Verify alexaproxy starts with `serve --state-dir /data`.
- [ ] Verify the named `alexaproxy-state` volume is mounted at `/data`.
- [ ] Verify `/data/credentials.json` exists after successful provider authentication.
- [ ] Verify alexaproxy starts with `serve --state-dir /data`.
- [ ] Verify the named `alexaproxy-state` volume is mounted at `/data`.
- [ ] Verify `/data/credentials.json` exists after successful provider authentication.
- [ ] Verify provider state/health.
- [ ] Execute one harmless allow-listed action.

## 11. Raspberry Pi Runtime

Target:

```text
64-bit Linux
Docker Engine
Docker Compose
linux/arm64
```

- [ ] Create/configure separate runtime pull/read identity or credential.
- [ ] Authenticate Docker to private ACR using approved runtime method.
- [ ] Pull Meta Home image.
- [ ] Pull alexaproxy image.
- [ ] Confirm ARM64 platform is selected.
- [ ] Verify runtime credential cannot perform unintended push operations.
- [ ] Run `docker compose pull`.
- [ ] Run `docker compose up -d`.
- [ ] Verify `/v1/health`.
- [ ] Verify provider state/health.
- [ ] Execute one harmless allow-listed action.

## 12. Runtime Credential Revocation Test

Perform independently for each runtime host/credential.

- [ ] Verify authorized pull succeeds.
- [ ] Revoke/disable the runtime credential or role assignment used for the test.
- [ ] Clear locally cached login/authentication state as appropriate to the selected authentication method.
- [ ] Verify a new authenticated pull no longer succeeds with the revoked access.
- [ ] Restore/reissue intended access.
- [ ] Verify pull succeeds again.
- [ ] Record recovery procedure in private operator notes.

## 13. Compose Runtime Configuration

Expected non-secret image settings:

```text
ACR_LOGIN_SERVER=myregistry.azurecr.io
META_HOME_IMAGE_VERSION=<version>
META_HOME_IMAGE_REF=${ACR_LOGIN_SERVER}/meta-home:${META_HOME_IMAGE_VERSION}
ALEXA_PROXY_IMAGE_REF=${ACR_LOGIN_SERVER}/meta-home-alexaproxy:${META_HOME_IMAGE_VERSION}
```

- [ ] Configure actual login server.
- [ ] Configure intended version.
- [ ] Keep credentials separate from image references.
- [ ] Run `docker compose config` before deployment.
- [ ] Use the same canonical Compose definition on Windows and Raspberry Pi.

## 14. Normal Deployment

After runtime ACR authentication, use the repository deployment script to select the highest common numeric ADO build tag or pin an explicit build:

```powershell
az login
.\scripts\Update-MetaHome.ps1 -DeploymentDirectory the deployment directory
.\scripts\Update-MetaHome.ps1 -DeploymentDirectory the deployment directory -Version 799
```

The script authenticates Docker to ACR, pulls the selected version of both application images, starts/recreates those services, and waits for the Meta Home health check. It then removes older local tags of those images and leaves the installed tag. It records that build in the host's private `.env`. It does not update `cloudflared`.

For manual Compose deployment, update the image references and service metadata in the runtime environment before pulling and starting containers.

Then verify:

- [ ] Verify container state.
- [ ] Verify Meta Home health.
- [ ] Verify provider authentication/health.
- [ ] Execute harmless acceptance action.
- [ ] Record deployed version.

## 15. Rollback

- [ ] Identify last known-good version/digest.
- [ ] Change deployment version to that release.
- [ ] Pull previous images.
- [ ] Recreate/update stack.
- [ ] Verify `/v1/health`.
- [ ] Verify the `alexaproxy-state` named volume persists `/data/credentials.json` across image update/recreation.
- [ ] Verify rollback to the prior alexaproxy image preserves the same provider state volume and authentication state.
- [ ] Execute harmless action.
- [ ] Record rollback result.

## 16. Cost and Capacity

Current architecture intentionally starts with ACR Basic.

- [ ] Review ACR storage periodically.
- [ ] Confirm the publish pipeline keeps only the last 10 numeric build tags, including the build just published.
- [ ] Preserve those 10 releases for practical rollback.
- [ ] Review Azure billing periodically for registry/storage/network charges.
- [ ] Upgrade ACR tier only when an actual requirement justifies it.

## 17. ACR Acceptance Gate

Do not call ACR integration complete until applicable checks pass:

- [ ] ACR Basic registry exists.
- [ ] Registry name is `metahome`.
- [ ] Login server is `myregistry.azurecr.io`.
- [ ] Anonymous pull is disabled.
- [ ] Admin account is disabled.
- [ ] ABAC-enabled role model is configured as intended.
- [ ] CI publishing identity authenticates successfully.
- [ ] CI publishes Meta Home.
- [ ] CI publishes alexaproxy when implemented.
- [ ] Meta Home manifest/index includes AMD64 and ARM64.
- [ ] alexaproxy manifest/index includes AMD64 and ARM64 when implemented.
- [ ] Windows runtime pulls but cannot perform unintended pushes.
- [ ] Raspberry Pi runtime pulls but cannot perform unintended pushes.
- [ ] Runtime credential revocation has been tested.
- [ ] OCI CI artifacts/checksums remain available.
- [ ] No ACR credentials are committed or exposed in logs/artifacts.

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
compose.yml
```
