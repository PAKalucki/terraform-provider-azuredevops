#!/usr/bin/env bash
set -euo pipefail

# GoReleaser includes this generated directory in every provider archive.
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"
rm -rf third-party-licenses
mkdir -p third-party-licenses
while IFS= read -r -d '' path; do
  relative="${path#vendor/}"
  mkdir -p "third-party-licenses/$(dirname "$relative")"
  cp "$path" "third-party-licenses/$relative"
done < <(find vendor -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' -o -iname 'copyright*' \) -print0)
test -n "$(find third-party-licenses -type f -print -quit)"
