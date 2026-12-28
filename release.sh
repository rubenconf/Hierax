#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")"
out=dist/release; rm -rf "$out"; mkdir -p "$out"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
for target in windows/amd64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64; do
  os=${target%/*} arch=${target#*/}; name=hierax; [ "$os" = windows ] && name=hierax.exe
  mkdir -p "$work/$os-$arch/hierax/bin"
  GOOS=$os GOARCH=$arch ./tools.sh build -ldflags="-s -w" -o "$(cygpath -m "$work" 2>/dev/null || echo "$work")/$os-$arch/hierax/bin/$name" ./cmd/hierax
  cp .claude/skills/hierax/SKILL.md LICENSE NOTICE "$work/$os-$arch/hierax/"
  tar -czf "$out/hierax-$os-$arch.tar.gz" --mode=755 --owner=0 --group=0 -C "$work/$os-$arch" hierax
done
(cd "$out" && sha256sum ./*.tar.gz > SHA256SUMS && cat SHA256SUMS)
