#!/usr/bin/env bash
# Keep only the newest numeric build tags in the named ACR repositories.
# The keep count includes the build that was just published.
set -euo pipefail

usage() {
  echo "Usage: $0 [--dry-run] <acr-name> <login-server> <keep-count> <repository>..." >&2
  exit 2
}

dry_run="false"
if [[ "${1:-}" == "--dry-run" ]]; then
  dry_run="true"
  shift
fi

if [[ $# -lt 4 ]]; then
  usage
fi

acr_name="$1"
login_server="$2"
keep_count="$3"
shift 3
repositories=("$@")

if [[ -z "$acr_name" || -z "$login_server" ]]; then
  usage
fi

if ! [[ "$keep_count" =~ ^[1-9][0-9]*$ ]]; then
  echo "keep-count must be a positive integer; got: $keep_count" >&2
  exit 1
fi

python_bin=""
if command -v python3 >/dev/null 2>&1; then
  python_bin="python3"
elif command -v python >/dev/null 2>&1; then
  python_bin="python"
else
  echo "Python is required to parse ACR tag and manifest JSON." >&2
  exit 1
fi

prune_tmp="$(mktemp -d)"
trap 'rm -rf "$prune_tmp"' EXIT

json_query() {
  local code="$1"
  shift
  "$python_bin" -c "
import sys
if hasattr(sys.stdout, 'reconfigure'):
    sys.stdout.reconfigure(newline='\n')
$code
" "$@"
}

strip_cr() {
  local value="${1%$'\r'}"
  printf '%s' "$value"
}

read_lines() {
  local line
  REPLY_LINES=()
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="$(strip_cr "$line")"
    [[ -n "$line" ]] || continue
    REPLY_LINES+=("$line")
  done
}

list_tags() {
  local repository="$1"
  az acr repository show-tags \
    --name "$acr_name" \
    --repository "$repository" \
    --output json
}

numeric_tags_desc() {
  json_query '
import json, sys
tags = json.load(sys.stdin)
numeric = [tag.strip() for tag in tags if isinstance(tag, str) and tag.strip().isdigit()]
for tag in sorted(numeric, key=lambda value: int(value), reverse=True):
    print(tag)
'
}

referenced_child_digests() {
  local repository="$1"
  shift
  local tag
  for tag in "$@"; do
    docker buildx imagetools inspect --raw "${login_server}/${repository}:${tag}" \
      | json_query '
import json, sys
manifest = json.load(sys.stdin)
for child in manifest.get("manifests") or []:
    digest = child.get("digest")
    if digest:
        print(digest)
'
  done
}

list_untagged_digests() {
  local repository="$1"
  az acr manifest list-metadata \
    --registry "$acr_name" \
    --name "$repository" \
    --output json \
    | json_query '
import json, sys
for item in json.load(sys.stdin):
    tags = item.get("tags") or []
    digest = item.get("digest")
    if digest and not tags:
        print(digest)
'
}

delete_image() {
  local image="$1"
  local err
  if [[ "$dry_run" == "true" ]]; then
    echo "Would delete ${image}"
    return
  fi
  echo "Deleting ${image}"
  # Multi-platform tag deletes can also remove child manifests. A later digest
  # delete may then fail because that leftover manifest is already gone.
  if err="$(az acr repository delete --name "$acr_name" --image "$image" --yes --only-show-errors 2>&1)"; then
    return
  fi
  if printf '%s\n' "$err" | grep -qiE 'is not found|manifest unknown|was not found'; then
    echo "Already gone ${image}"
    return
  fi
  printf '%s\n' "$err" >&2
  return 1
}

prune_repository() {
  local repository="$1"
  local tags_json
  tags_json="$(list_tags "$repository")"

  local numeric_desc=()
  printf '%s\n' "$tags_json" | numeric_tags_desc >"${prune_tmp}/numeric"
  read_lines < "${prune_tmp}/numeric"
  numeric_desc=("${REPLY_LINES[@]}")

  local total="${#numeric_desc[@]}"
  if [[ "$total" -eq 0 ]]; then
    echo "${repository}: no numeric build tags found."
    return
  fi

  local keep=()
  local drop=()
  local index
  for index in "${!numeric_desc[@]}"; do
    if [[ "$index" -lt "$keep_count" ]]; then
      keep+=("${numeric_desc[$index]}")
    else
      drop+=("${numeric_desc[$index]}")
    fi
  done

  echo "${repository}: keeping ${#keep[@]} of ${total} numeric build tags: ${keep[*]}"

  local remaining_tags=()
  printf '%s\n' "$tags_json" | json_query '
import json, sys
keep = set(sys.argv[1:])
for tag in json.load(sys.stdin):
    if not isinstance(tag, str):
        continue
    tag = tag.strip()
    if tag.isdigit() and tag not in keep:
        continue
    print(tag)
' "${keep[@]}" >"${prune_tmp}/remaining"
  read_lines < "${prune_tmp}/remaining"
  remaining_tags=("${REPLY_LINES[@]}")

  local referenced=()
  if [[ "${#remaining_tags[@]}" -gt 0 ]]; then
    referenced_child_digests "$repository" "${remaining_tags[@]}" >"${prune_tmp}/referenced"
    read_lines < "${prune_tmp}/referenced"
    referenced=("${REPLY_LINES[@]}")
  fi

  local old_tag
  for old_tag in "${drop[@]}"; do
    delete_image "${repository}:${old_tag}"
  done

  local referenced_lookup=" "
  local digest
  for digest in "${referenced[@]}"; do
    referenced_lookup+="${digest} "
  done

  list_untagged_digests "$repository" >"${prune_tmp}/untagged"
  local untagged=()
  read_lines < "${prune_tmp}/untagged"
  untagged=("${REPLY_LINES[@]}")

  for digest in "${untagged[@]}"; do
    if [[ "$referenced_lookup" == *" ${digest} "* ]]; then
      continue
    fi
    delete_image "${repository}@${digest}"
  done
}

for repository in "${repositories[@]}"; do
  prune_repository "$repository"
done
