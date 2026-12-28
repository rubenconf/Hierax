#!/usr/bin/env bash
set -u
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp" 2>/dev/null' EXIT
browser=${BROWSER:-}
for n in "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe" "/c/Program Files/Google/Chrome/Application/chrome.exe" "$(command -v chromium || command -v google-chrome || true)"; do
  [ -z "$browser" ] && [ -x "$n" ] && browser=$n
done
[ -n "$browser" ] || { echo "Edge, Chrome or Chromium is missing"; exit 2; }
winpath() { cygpath -m "$1" 2>/dev/null || echo "$1"; }

cp "$root"/internal/panel/page/* "$root/tests/page.test.js" "$tmp/"
sed -i 's|<script src="layout.js">|<script src="page.test.js"></script>&|' "$tmp/index.html"
address=$(winpath "$tmp"); address="file:///${address#/}/index.html#key"
output=$(timeout 60 "$browser" --headless=new --disable-gpu --user-data-dir="$(winpath "$tmp/profile")" --window-size=1600,950 \
  --virtual-time-budget=60000 --dump-dom "$address" 2>/dev/null | sed -n '/<pre id="result">/,/<\/pre>/p' | sed 's/<[^>]*>//g')
echo "${output:-FAIL the test gave no result: open $address and look at the console}"
[ -n "$output" ] && ! grep -q '^FAIL' <<<"$output"
