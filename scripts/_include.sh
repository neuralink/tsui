#!/usr/bin/env bash

_include_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
repo=${TSUI_REPO_ROOT:-$(cd "$_include_dir/.." && pwd)}
export repo

export artifacts_dir=${TSUI_ARTIFACTS_DIR:-"$repo/artifacts"}

# Usage: clean_artifacts
function clean_artifacts {
  mkdir -p "$artifacts_dir"
  rm -f "$artifacts_dir"/*
}

# Usage: verify_artifact <artifact_path> <tsui_platform>
function verify_artifact {
  local artifact="$1"
  local platform="$2"

  if [[ ! -f "$artifact" || ! -s "$artifact" ]]; then
    echo "🚨 Build artifact is missing or empty: $artifact" >&2
    return 1
  fi

  if [[ ! -x "$artifact" ]]; then
    echo "🚨 Build artifact is not executable: $artifact" >&2
    return 1
  fi

  local magic
  magic=$(LC_ALL=C head -c 2 "$artifact")
  if [[ "$magic" == "#!" ]]; then
    echo "🚨 Build artifact is a script wrapper instead of a standalone binary: $artifact" >&2
    return 1
  fi

  local desc
  desc=$(file -b "$artifact")

  if [[ "$desc" == *"/nix/store/"* ]]; then
    echo "🚨 Build artifact still depends on /nix/store: $artifact ($desc)" >&2
    return 1
  fi

  case "$platform" in
  linux-x86_64)
    if [[ "$desc" != *"ELF 64-bit LSB"* || "$desc" != *"executable"* || "$desc" != *"x86-64"* ]]; then
      echo "🚨 Unexpected binary format for $platform: $desc" >&2
      return 1
    fi
    if [[ "$desc" != *"interpreter /lib64/ld-linux-x86-64.so.2"* ]]; then
      echo "🚨 Unexpected ELF interpreter for $platform: $desc" >&2
      return 1
    fi
    ;;
  linux-aarch64)
    if [[ "$desc" != *"ELF 64-bit LSB"* || "$desc" != *"executable"* || "$desc" != *"ARM aarch64"* ]]; then
      echo "🚨 Unexpected binary format for $platform: $desc" >&2
      return 1
    fi
    if [[ "$desc" != *"interpreter /lib/ld-linux-aarch64.so.1"* ]]; then
      echo "🚨 Unexpected ELF interpreter for $platform: $desc" >&2
      return 1
    fi
    ;;
  macos-x86_64)
    if [[ "$desc" != *"Mach-O 64-bit"* || "$desc" != *"executable"* || "$desc" != *"x86_64"* ]]; then
      echo "🚨 Unexpected binary format for $platform: $desc" >&2
      return 1
    fi
    ;;
  macos-aarch64)
    if [[ "$desc" != *"Mach-O 64-bit"* || "$desc" != *"executable"* || ( "$desc" != *"arm64"* && "$desc" != *"aarch64"* ) ]]; then
      echo "🚨 Unexpected binary format for $platform: $desc" >&2
      return 1
    fi
    ;;
  *)
    echo "🚨 Unknown target platform: $platform" >&2
    return 1
    ;;
  esac

  if command -v readelf >/dev/null 2>&1 && [[ "$platform" == linux-* ]]; then
    local dyn
    if dyn=$(readelf -d "$artifact" 2>/dev/null); then
      if [[ "$dyn" == *"/nix/store/"* ]]; then
        echo "🚨 ELF dynamic section still references /nix/store in $artifact" >&2
        return 1
      fi
    fi
  fi
}

# Usage: build_macos <nix_platform> <tsui_platform>
function build_macos {
  local nix_platform="$1"
  local tsui_platform="$2"
  local artifact="$artifacts_dir/tsui-$tsui_platform"
  local tmpdir
  tmpdir=$(mktemp -d)

  echo "🔨 Building: $tsui_platform..."
  mkdir -p "$artifacts_dir"
  rm -f "$artifact"

  if ! nix build --out-link "$tmpdir/result" "#packages.$nix_platform.tsui-portable"; then
    rm -rf "$tmpdir"
    return 1
  fi

  cp "$tmpdir/result/bin/tsui" "$artifact"
  rm -rf "$tmpdir"
  chmod 0755 "$artifact"

  if ! verify_artifact "$artifact" "$tsui_platform"; then
    rm -f "$artifact"
    return 1
  fi
}

# Usage: docker_build_linux <docker_platform> <nix_platform> <tsui_platform>
function docker_build_linux {
  local docker_platform="$1"
  local nix_platform="$2"
  local tsui_platform="$3"
  local artifact="$artifacts_dir/tsui-$tsui_platform"
  local name="tsui-linux-build-$nix_platform"

  echo "🔨 Building: $tsui_platform..."
  mkdir -p "$artifacts_dir"
  rm -f "$artifact"

  docker build \
    --platform "$docker_platform" \
    --tag "$name" \
    --file "$repo/Dockerfile.build" \
    "$repo"

  # Clean up any earlier failed containers.
  docker rm -f "$name" 2>/dev/null || true

  # Using --tty so Nix's output is prettier.
  if ! docker run \
    --tty \
    --name "$name" \
    --platform "$docker_platform" \
    -v "$repo:/opt/tsui:ro" \
    --workdir /opt/tsui \
    "$name" \
    nix build --out-link /tmp/result "#packages.$nix_platform.tsui-portable"; then
    docker rm -f "$name" 2>/dev/null || true
    return 1
  fi

  if ! docker cp \
    "$name:/tmp/result/bin/tsui" \
    "$artifact"; then
    docker rm -f "$name" 2>/dev/null || true
    rm -f "$artifact"
    return 1
  fi

  docker rm -f "$name" >/dev/null
  chmod 0755 "$artifact"

  if ! verify_artifact "$artifact" "$tsui_platform"; then
    rm -f "$artifact"
    return 1
  fi
}
