#!/usr/bin/env bash
set -u
cd "$(dirname "$0")/.." || exit 2
tmp=$(mktemp -d)
trap 'kill $(jobs -p) 2>/dev/null; rm -rf "$tmp" 2>/dev/null' EXIT
browser=${BROWSER:-}
for n in "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" "/c/Program Files/Google/Chrome/Application/chrome.exe" "$(command -v chromium || command -v google-chrome || true)"; do
  [ -z "$browser" ] && [ -x "$n" ] && browser=$n
done
[ -n "$browser" ] || { echo "Edge, Chrome or Chromium is missing"; exit 2; }
winpath() { cygpath -m "$1" 2>/dev/null || echo "$1"; }

./tools.sh build -o "$(winpath "$tmp/hierax.exe")" ./cmd/hierax || exit 1
[ $# -gt 0 ] || set -- internal/code/testdata/{shop,vanilla,other,notes}
failures=0
for project; do
  : > "$tmp/out"
  "$tmp/hierax.exe" -no-open "$project" > "$tmp/out" &
  for _ in $(seq 40); do grep -q "http:" "$tmp/out" 2>/dev/null && break; sleep 0.25; done
  url=$(grep -o 'http://[^ ]*' "$tmp/out" | tr -d '\r')
  for _ in $(seq 80); do
    curl -s -m 5 -H "X-Hierax: ${url#*#}" "${url%%#*}state" | grep -q '"phase":"ready"' && break; sleep 0.25
  done
  page=$(timeout 20 "$browser" --headless=new --disable-gpu --user-data-dir="$(winpath "$tmp/profile")" --window-size=1600,950 \
    --virtual-time-budget=5000 --dump-dom "$url" 2>/dev/null)
  kill $! 2>/dev/null; wait $! 2>/dev/null
  pieces=$(grep -o 'class="node ' <<<"$page" | wc -l)
  if grep -q 'id="side"' <<<"$page" && [ "$pieces" -gt 1 ]; then
    echo "OK    $project: $pieces pieces"
  else
    echo "FAIL  $project: $pieces pieces"; failures=1
  fi
done
exit $failures
