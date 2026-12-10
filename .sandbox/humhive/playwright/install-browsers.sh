#!/bin/bash
# Run by setup.sh at sandbox start, with mise's node and playwright on PATH
# (`mise exec -- install-browsers.sh ...`); baked into the overlay by
# humhive.dockerfile beside browsers-<arch>.sha256.
#   install-browsers.sh <arch> <browsers-dir>   (arch: amd64 or arm64)
# Downloads the zips listed in browsers-<arch>.sha256 from cdn.playwright.dev,
# checks each SHA-256, serves them from a throwaway local server and has
# `playwright install chromium` fetch them from there, so what gets unpacked
# is exactly what was checked. Needs node, curl and playwright on PATH.
set -euo pipefail

arch=$1 browsers=$2
here="$(cd "$(dirname "$0")" && pwd)"
srv="$(mktemp -d)"
server=""
trap '[ -z "$server" ] || kill "$server" 2>/dev/null || true; rm -rf "$srv"' EXIT

# Each listed path is fetched from cdn.playwright.dev as written (the ffmpeg
# ones sit under a longer CDN prefix). With PLAYWRIGHT_DOWNLOAD_HOST set,
# Playwright asks the host for plain builds/... paths, so each zip is stored
# under everything from the first builds/ component onward, whatever comes
# before it. A path with no builds/ component stops the script.
while read -r sum path; do
    case "$path" in
        builds/*) local_path="$path" ;;
        */builds/*) local_path="builds/${path#*/builds/}" ;;
        *) echo "no builds/ component in listed path: $path" >&2; exit 1 ;;
    esac
    mkdir -p "$srv/$(dirname "$local_path")"
    curl -fsSL --retry 5 -o "$srv/$local_path" "https://cdn.playwright.dev/$path"
    echo "$sum  $srv/$local_path" | sha256sum -c -
done < "$here/browsers-$arch.sha256"

node -e '
const fs = require("fs"), http = require("http"), path = require("path");
const root = path.resolve(process.argv[1]);
http.createServer((req, res) => {
  const f = path.join(root, path.posix.normalize("/" + req.url.split("?")[0]));
  let body;
  try {
    if (!f.startsWith(root + path.sep) || !fs.statSync(f).isFile()) throw new Error("not a file");
    body = fs.readFileSync(f);
  } catch (e) { res.statusCode = 404; return res.end(); }
  res.end(body);
}).listen(0, "127.0.0.1", function () {
  fs.writeFileSync(process.argv[2], String(this.address().port));
});
' "$srv" "$srv.port" &
server=$!
trap '[ -z "$server" ] || kill "$server" 2>/dev/null || true; rm -rf "$srv" "$srv.port"' EXIT
for _ in $(seq 1 50); do
    [ -s "$srv.port" ] && break
    sleep 0.2
done
[ -s "$srv.port" ] || { echo "local server didn't start" >&2; exit 1; }
port="$(cat "$srv.port")"

# Any request that isn't in the checked set fails with a 404 rather than
# going to the internet. NO_PROXY keeps loopback off any build-environment proxy.
NO_PROXY=127.0.0.1,localhost no_proxy=127.0.0.1,localhost \
PLAYWRIGHT_DOWNLOAD_HOST="http://127.0.0.1:$port" PLAYWRIGHT_BROWSERS_PATH="$browsers" \
    playwright install chromium
