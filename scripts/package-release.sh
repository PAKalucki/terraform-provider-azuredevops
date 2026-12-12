#!/usr/bin/env bash
set -euo pipefail

# Build unsigned Terraform Registry assets. Signing/publishing is
# performed separately by the release workflow using this fork's own GPG key.
tag="${1:?Usage: package-release.sh vX.Y.Z [goos_goarch ...]}"
if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([+-][A-Za-z0-9.-]+)?$ ]]; then
  echo "Expected a semantic version tag beginning with v" >&2
  exit 1
fi
shift
if (( $# == 0 )); then set -- linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64; fi
version="${tag#v}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"
release_dir="${RELEASE_DIR:-$repo_root/dist/$tag}"
mkdir -p "$release_dir"
release_dir="$(cd "$release_dir" && pwd)"
staging="$(mktemp -d)"
trap 'rm -rf "$staging"' EXIT
cp LICENSE NOTICE THIRD_PARTY_NOTICES.md "$staging/"
mkdir -p "$staging/third-party-licenses"
while IFS= read -r -d '' path; do
  relative="${path#vendor/}"
  mkdir -p "$staging/third-party-licenses/$(dirname "$relative")"
  cp "$path" "$staging/third-party-licenses/$relative"
done < <(find vendor -type f \( -iname 'license*' -o -iname 'notice*' -o -iname 'copying*' -o -iname 'copyright*' \) -print0)
for target in "$@"; do
  target_os="${target%_*}"
  target_arch="${target#*_}"
  binary="terraform-provider-azuredevops_${tag}"
  if [[ "$target_os" == windows ]]; then binary+='.exe'; fi
  CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build -trimpath -ldflags "-X github.com/PAKalucki/terraform-provider-azuredevops/version.ProviderVersion=$version" -o "$staging/$binary" .
  archive="$release_dir/terraform-provider-azuredevops_${version}_${target_os}_${target_arch}.zip"
  if [[ -e "$archive" ]]; then echo "Refusing to overwrite release asset $archive" >&2; exit 1; fi
  (cd "$staging" && zip -q -r "$archive" "$binary" LICENSE NOTICE THIRD_PARTY_NOTICES.md third-party-licenses)
  rm "$staging/$binary"
done
manifest="terraform-provider-azuredevops_${version}_manifest.json"
printf '%s\n' '{"version":1,"metadata":{"protocol_versions":["5.0"]}}' > "$release_dir/$manifest"
(cd "$release_dir" && sha256sum *.zip "$manifest" > "terraform-provider-azuredevops_${version}_SHA256SUMS")
echo "Unsigned release assets prepared in $release_dir"
