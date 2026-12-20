#!/bin/bash
# Playwright's browser zips, in two halves that share this file so the path
# checks and hash checks have one source of truth. Baked into the overlay by
# humhive.dockerfile beside browsers-<arch>.sha256 (arch: amd64 or arm64).
#   install-browsers.sh fetch   <arch> <cache-dir> [hash-file...]
#       Image build, on the builder's network: downloads each zip listed in
#       browsers-<arch>.sha256 (and any extra hash files) from
#       cdn.playwright.dev (following its redirects), keeps it only once its
#       SHA-256 matches, and lays the zips out under <cache-dir> as
#       Playwright's download host serves them (builds/cft/...,
#       builds/ffmpeg/...). Needs curl and sha256sum.
#   install-browsers.sh install <arch> <cache-dir> <browsers-dir> [hash-file...] [browser...]
#       Sandbox start, offline: re-checks every zip in <cache-dir> against the
#       same hashes, serves them from a throwaway local server and has
#       `playwright install` fetch them from there into <browsers-dir>, so
#       what gets unpacked is exactly what was checked. Default browser is
#       chromium. Run by setup.sh through `mise exec`; needs node and
#       playwright on PATH. Extra hash files and browsers are for the Grok
#       Build install, which also fetches WebKit.
set -euo pipefail

usage() {
    echo "usage: $0 fetch <arch> <cache-dir> [hash-file...] | install <arch> <cache-dir> <browsers-dir> [hash-file...] [browser...]" >&2
    exit 2
}
[ $# -ge 3 ] || usage
mode=$1 arch=$2 cache=$3
shift 3
case "$mode" in
    fetch) ;;
    install) [ $# -ge 1 ] || usage; browsers=$1; shift ;;
    *) usage ;;
esac
case "$arch" in
    amd64|arm64) ;;
    *) echo "unsupported arch '$arch' (want amd64 or arm64)" >&2; exit 1 ;;
esac
here="$(cd "$(dirname "$0")" && pwd)"

hash_files=("$here/browsers-$arch.sha256")
browser_list=()
for arg in "$@"; do
    case "$arg" in
        *.sha256) hash_files+=("$arg") ;;
        *)
            [ "$mode" = install ] || usage
            browser_list+=("$arg")
            ;;
    esac
done
if [ "$mode" = install ] && [ ${#browser_list[@]} -eq 0 ]; then
    browser_list=(chromium)
fi

# Each listed path is fetched from cdn.playwright.dev as written (the ffmpeg
# ones sit under a longer CDN prefix). With PLAYWRIGHT_DOWNLOAD_HOST set,
# Playwright asks the host for plain builds/... paths, so each zip is stored
# under everything from the first builds/ component onward, whatever comes
# before it. A path with no builds/ component stops the script.
# Listed paths are checked before anything is created or fetched: only
# [A-Za-z0-9._/+-], no leading /, no .. component and no trailing / (so the
# result is always a file name under $cache). `|| [ -n "$sum" ]` processes a
# final line with no trailing newline. Blank lines are not skipped: they fail
# loudly (fail closed), as does any line without both a hash and a path.
sums=() paths=() locals=()
for hash_file in "${hash_files[@]}"; do
    [ -f "$hash_file" ] || { echo "cannot read $hash_file" >&2; exit 1; }
    listed=0
    while read -r sum path || [ -n "$sum" ]; do
        if [ -z "$sum" ] || [ -z "$path" ]; then
            echo "malformed line in $hash_file (want '<sha>  <path>')" >&2; exit 1
        fi
        case "$path" in
            *[!A-Za-z0-9._/+-]*) echo "unsafe character in listed path: $path" >&2; exit 1 ;;
            /*|..|../*|*/..|*/../*) echo "absolute or .. path not allowed: $path" >&2; exit 1 ;;
            */) echo "listed path has no file name: $path" >&2; exit 1 ;;
        esac
        case "$path" in
            builds/*) local_path="$path" ;;
            */builds/*) local_path="builds/${path#*/builds/}" ;;
            *) echo "no builds/ component in listed path: $path" >&2; exit 1 ;;
        esac
        sums+=("$sum") paths+=("$path") locals+=("$local_path")
        listed=$((listed + 1))
    done < "$hash_file" || { echo "cannot read $hash_file" >&2; exit 1; }
    [ "$listed" -gt 0 ] || { echo "$hash_file lists no zips" >&2; exit 1; }
done
[ ${#sums[@]} -gt 0 ] || { echo "browsers-$arch.sha256 lists no zips" >&2; exit 1; }

if [ "$mode" = fetch ]; then
    for i in "${!sums[@]}"; do
        dest="$cache/${locals[$i]}"
        mkdir -p "$(dirname "$dest")"
        # Downloaded beside its final name and moved into place only after
        # the hash matches, so an unchecked zip is never left under it.
        rm -f "$dest" "$dest.part"
        curl -fL --proto '=https' --proto-redir '=https' --tlsv1.2 \
            --retry 5 --retry-delay 3 --connect-timeout 30 --max-time 900 \
            -o "$dest.part" "https://cdn.playwright.dev/${paths[$i]}" \
            || { rm -f "$dest.part"; echo "download failed: ${paths[$i]}" >&2; exit 1; }
        echo "${sums[$i]}  $dest.part" | sha256sum -c - \
            || { rm -f "$dest.part"; echo "SHA-256 mismatch: ${paths[$i]}" >&2; exit 1; }
        mv "$dest.part" "$dest"
    done
    exit 0
fi

# ---- install: offline ------------------------------------------------------
[ -d "$cache" ] || {
    echo "the baked browser cache $cache is missing: the overlay image wasn't built with it. Rebuild the kit image (.sandbox/start.sh --reset)." >&2
    exit 1
}
for i in "${!sums[@]}"; do
    f="$cache/${locals[$i]}"
    [ -f "$f" ] || { echo "baked browser zip missing: $f. Rebuild the kit image (.sandbox/start.sh --reset)." >&2; exit 1; }
    echo "${sums[$i]}  $f" | sha256sum -c - >&2 \
        || { echo "SHA-256 mismatch for baked browser zip $f. Rebuild the kit image (.sandbox/start.sh --reset)." >&2; exit 1; }
done

srv="$(mktemp -d)"
server=""
trap '[ -z "$server" ] || kill "$server" 2>/dev/null || true; rm -rf "$srv"' EXIT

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
' "$cache" "$srv/port" &
server=$!
for _ in $(seq 1 50); do
    [ -s "$srv/port" ] && break
    sleep 0.2
done
[ -s "$srv/port" ] || { echo "local server didn't start" >&2; exit 1; }
port="$(cat "$srv/port")"

# The installer only talks to the local server, which serves the baked cache;
# a request for anything else gets a 404. NO_PROXY keeps loopback off any build-environment proxy.
NO_PROXY=127.0.0.1,localhost no_proxy=127.0.0.1,localhost \
PLAYWRIGHT_DOWNLOAD_HOST="http://127.0.0.1:$port" PLAYWRIGHT_BROWSERS_PATH="$browsers" \
    playwright install "${browser_list[@]}"
