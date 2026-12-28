#!/usr/bin/env bash
# Verify ACR prune keeps the newest numeric builds and leaves referenced
# multi-platform child manifests in place.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
prune="${repo_root}/scripts/Prune-AcrBuilds.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

work="$(mktemp -d)"
cleanup() {
  rm -rf "${work}"
}
trap cleanup EXIT

mock_bin="${work}/bin"
mkdir -p "${mock_bin}"
state="${work}/state"
mkdir -p "${state}"

cat > "${mock_bin}/az" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
state="${PRUNE_TEST_STATE:?}"
cmd="${1:-}"
shift || true

if [[ "$cmd" != "acr" ]]; then
  echo "unexpected az command: $cmd $*" >&2
  exit 1
fi

group="${1:-}"
shift || true
action="${1:-}"
shift || true

repository=""
image=""
name=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --repository|--name)
      if [[ "$1" == "--repository" ]]; then
        repository="$2"
      else
        name="$2"
      fi
      shift 2
      ;;
    --image)
      image="$2"
      shift 2
      ;;
    --registry|--output|--yes|--only-show-errors)
      if [[ "$1" == "--output" || "$1" == "--registry" ]]; then
        shift 2
      else
        shift
      fi
      ;;
    *)
      shift
      ;;
  esac
done

if [[ "$group" == "repository" && "$action" == "show-tags" ]]; then
  cat "${state}/${repository}.tags.json"
  exit 0
fi

if [[ "$group" == "manifest" && "$action" == "list-metadata" ]]; then
  cat "${state}/${name}.manifests.json"
  exit 0
fi

if [[ "$group" == "repository" && "$action" == "delete" ]]; then
  if [[ -f "${state}/missing.txt" ]] && grep -Fx "$image" "${state}/missing.txt" >/dev/null; then
    echo "ERROR: Error: manifest ${image#*@} is not found." >&2
    exit 1
  fi
  if [[ -f "${state}/fail-delete.txt" ]] && grep -Fx "$image" "${state}/fail-delete.txt" >/dev/null; then
    echo "ERROR: authentication required" >&2
    exit 1
  fi
  printf '%s\n' "$image" >> "${state}/deleted.txt"
  exit 0
fi

echo "unexpected az acr command: $group $action" >&2
exit 1
EOF

cat > "${mock_bin}/docker" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
state="${PRUNE_TEST_STATE:?}"
if [[ "${1:-}" != "buildx" || "${2:-}" != "imagetools" || "${3:-}" != "inspect" || "${4:-}" != "--raw" ]]; then
  echo "unexpected docker command: $*" >&2
  exit 1
fi
ref="${5:-}"
tag="${ref##*:}"
repo_path="${ref%:*}"
repository="${repo_path##*/}"
python - "$state" "$repository" "$tag" <<'PY'
import json, pathlib, sys
state, repository, tag = sys.argv[1:]
path = pathlib.Path(state) / f"{repository}.indexes.json"
indexes = json.loads(path.read_text())
print(json.dumps(indexes[tag]))
PY
EOF

chmod +x "${mock_bin}/az" "${mock_bin}/docker" "${prune}"

write_fixture() {
  local repository="$1"
  cat > "${state}/${repository}.tags.json" <<'JSON'
["latest", "880", "881", "882", "883", "884", "885", "886", "887", "888", "889", "890", "891"]
JSON
  cat > "${state}/${repository}.indexes.json" <<'JSON'
{
  "latest": {"manifests": [{"digest": "sha256:keep-latest-amd64"}, {"digest": "sha256:keep-latest-arm64"}]},
  "880": {"manifests": [{"digest": "sha256:old-880-amd64"}, {"digest": "sha256:old-880-arm64"}]},
  "881": {"manifests": [{"digest": "sha256:old-881-amd64"}, {"digest": "sha256:old-881-arm64"}]},
  "882": {"manifests": [{"digest": "sha256:keep-882-amd64"}, {"digest": "sha256:keep-882-arm64"}]},
  "883": {"manifests": [{"digest": "sha256:keep-883-amd64"}, {"digest": "sha256:keep-883-arm64"}]},
  "884": {"manifests": [{"digest": "sha256:keep-884-amd64"}, {"digest": "sha256:keep-884-arm64"}]},
  "885": {"manifests": [{"digest": "sha256:keep-885-amd64"}, {"digest": "sha256:keep-885-arm64"}]},
  "886": {"manifests": [{"digest": "sha256:keep-886-amd64"}, {"digest": "sha256:keep-886-arm64"}]},
  "887": {"manifests": [{"digest": "sha256:keep-887-amd64"}, {"digest": "sha256:keep-887-arm64"}]},
  "888": {"manifests": [{"digest": "sha256:keep-888-amd64"}, {"digest": "sha256:keep-888-arm64"}]},
  "889": {"manifests": [{"digest": "sha256:keep-889-amd64"}, {"digest": "sha256:keep-889-arm64"}]},
  "890": {"manifests": [{"digest": "sha256:keep-890-amd64"}, {"digest": "sha256:keep-890-arm64"}]},
  "891": {"manifests": [{"digest": "sha256:keep-891-amd64"}, {"digest": "sha256:keep-891-arm64"}]}
}
JSON
  cat > "${state}/${repository}.manifests.json" <<'JSON'
[
  {"digest": "sha256:keep-891-index", "tags": ["891"]},
  {"digest": "sha256:keep-891-amd64", "tags": []},
  {"digest": "sha256:keep-891-arm64", "tags": []},
  {"digest": "sha256:keep-latest-amd64", "tags": []},
  {"digest": "sha256:old-880-amd64", "tags": []},
  {"digest": "sha256:old-881-arm64", "tags": []},
  {"digest": "sha256:already-gone", "tags": []},
  {"digest": "sha256:orphan-untagged", "tags": []}
]
JSON
}

PATH="${mock_bin}:${PATH}"
export PATH
export PRUNE_TEST_STATE="${state}"

write_fixture "meta-home"
: > "${state}/deleted.txt"

bash "${prune}" --dry-run metahome registry.example.azurecr.io 10 meta-home \
  > "${work}/dry-run.out"

grep -F "Would delete meta-home:880" "${work}/dry-run.out" >/dev/null \
  || fail "dry-run did not select the oldest numeric tag"
grep -F "Would delete meta-home:881" "${work}/dry-run.out" >/dev/null \
  || fail "dry-run did not select the second-oldest numeric tag"
if grep -E "Would delete meta-home:(882|891|latest)" "${work}/dry-run.out" >/dev/null; then
  fail "dry-run selected a tag that must be kept"
fi
if [[ -s "${state}/deleted.txt" ]]; then
  fail "dry-run deleted registry content"
fi

: > "${state}/deleted.txt"
bash "${prune}" metahome registry.example.azurecr.io 10 meta-home \
  > "${work}/prune.out"

deleted="$(cat "${state}/deleted.txt")"
printf '%s\n' "$deleted" | grep -Fx "meta-home:880" >/dev/null \
  || fail "oldest numeric tag was not deleted"
printf '%s\n' "$deleted" | grep -Fx "meta-home:881" >/dev/null \
  || fail "second-oldest numeric tag was not deleted"
printf '%s\n' "$deleted" | grep -Fx "meta-home@sha256:old-880-amd64" >/dev/null \
  || fail "orphaned child manifest for a deleted build was not deleted"
printf '%s\n' "$deleted" | grep -Fx "meta-home@sha256:orphan-untagged" >/dev/null \
  || fail "unreferenced untagged manifest was not deleted"
if printf '%s\n' "$deleted" | grep -E "meta-home:(882|891|latest)$" >/dev/null; then
  fail "a kept tag was deleted"
fi
if printf '%s\n' "$deleted" | grep -F "sha256:keep-891-amd64" >/dev/null; then
  fail "a child manifest for a kept build was deleted"
fi
if printf '%s\n' "$deleted" | grep -F "sha256:keep-latest-amd64" >/dev/null; then
  fail "a child manifest for a kept non-numeric tag was deleted"
fi

write_fixture "meta-home"
printf '%s\n' "meta-home@sha256:already-gone" > "${state}/missing.txt"
: > "${state}/deleted.txt"
bash "${prune}" metahome registry.example.azurecr.io 10 meta-home \
  > "${work}/missing.out"
grep -F "Already gone meta-home@sha256:already-gone" "${work}/missing.out" >/dev/null \
  || fail "prune treated an already-deleted leftover manifest as a failure"
printf '%s\n' "$(cat "${state}/deleted.txt")" | grep -Fx "meta-home@sha256:orphan-untagged" >/dev/null \
  || fail "prune stopped before deleting remaining leftover manifests"
rm -f "${state}/missing.txt"

write_fixture "meta-home"
printf '%s\n' "meta-home:880" > "${state}/fail-delete.txt"
if bash "${prune}" metahome registry.example.azurecr.io 10 meta-home >/dev/null 2>&1; then
  fail "prune ignored a real delete failure"
fi
rm -f "${state}/fail-delete.txt"

write_fixture "meta-home-alexaproxy"
python - "${state}/meta-home-alexaproxy.tags.json" "${state}/meta-home-alexaproxy.indexes.json" "${state}/meta-home-alexaproxy.manifests.json" <<'PY'
import json, pathlib, sys
tags_path = pathlib.Path(sys.argv[1])
indexes_path = pathlib.Path(sys.argv[2])
manifests_path = pathlib.Path(sys.argv[3])
tags = ["901", "902", "903"]
tags_path.write_text(json.dumps(tags))
indexes_path.write_text(json.dumps({
    tag: {"manifests": [{"digest": f"sha256:keep-{tag}-amd64"}, {"digest": f"sha256:keep-{tag}-arm64"}]}
    for tag in tags
}))
manifests = []
for tag in tags:
    manifests.append({"digest": f"sha256:keep-{tag}-index", "tags": [tag]})
    manifests.append({"digest": f"sha256:keep-{tag}-amd64", "tags": []})
    manifests.append({"digest": f"sha256:keep-{tag}-arm64", "tags": []})
manifests_path.write_text(json.dumps(manifests))
PY
: > "${state}/deleted.txt"
bash "${prune}" metahome registry.example.azurecr.io 10 meta-home-alexaproxy \
  > "${work}/few.out"
if [[ -s "${state}/deleted.txt" ]]; then
  fail "prune deleted tags when fewer than 10 numeric builds existed"
fi

if bash "${prune}" metahome registry.example.azurecr.io 0 meta-home >/dev/null 2>&1; then
  fail "keep-count 0 was accepted"
fi

echo "ACR prune tests passed."
