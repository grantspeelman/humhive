#!/usr/bin/env bash
# Start (or create) this repo's Docker Sandbox and attach to the agent.
#
#   .sandbox/start.sh [--reset] [--verbose|-v] [agent] [-- agent args...]
#
# agent defaults to claude. The sandbox is named humhive for claude and
# humhive-<agent> otherwise, so each agent gets its own.
#
# The first run creates the sandbox in clone mode with this repo's kits and
# published ports, then stores the GitHub token for that sandbox only. sbx
# runs a command that reads the token from the gh.env file below whenever it
# needs it, so the token never appears in argv, logs or the repo. Later runs
# attach, and say so if the kits under .sandbox/ changed since the sandbox
# was created. --reset recreates the sandbox, saving the agent's unpushed
# branches as local branches first. --verbose shows each sbx command with
# sbx's debug log (-D), how long it took, and every 15 seconds that it's
# still waiting.
#
# On Linux it first checks the desktop keyring sbx keeps its Docker login
# in, and stops with the fix if it's locked where nobody can see the unlock
# prompt (over SSH, or with no display) or doesn't answer, rather than
# letting sbx wait on that prompt.
#
# Runs on the host. It never changes host-wide sbx settings or policy.
#
# Environment:
#   SBX_GH_ENV       token file (default ~/.config/grantspeelman/humhive/gh.env), with a
#                    GH_TOKEN=... line
#   SBX_GITHUB_KIT   yes|no: force adding .sandbox/humhive-github or not
#                    (default: no for agents whose own kit declares a github
#                    credential, yes otherwise)
#   HERDR_SOCKET_PATH  if set (running under herdr), sbx runs with
#                    HERDR_AGENT=<agent> so herdr can tell which agent it is
#   SBX_KEYRING_CHECK  yes|no: check the desktop keyring first (default yes;
#                    no for a setup where sbx doesn't use it)
set -euo pipefail

slug=humhive
repo_id=grantspeelman/humhive

# Ports dev servers listen on inside the sandbox, published to an
# OS-assigned port on the host's 127.0.0.1 (see .sandbox/README.md).
# None: no dev servers are opened from the host. The spike server in
# spikes/packaging is a test rig the Playwright scripts drive inside the sandbox.
publish_ports=()

# Agents whose own kit already declares a github credential (checked
# 2026-11-26): adding .sandbox/humhive-github as well would make two.
own_github_agents=" copilot opencode docker-agent "

die() { echo "start.sh: $*" >&2; exit 1; }
say() { echo "start.sh: $*" >&2; }
interactive() { [ -t 0 ] && [ -t 1 ]; }
# yes/no question; default no, and no without a terminal.
confirm() {
    local a
    interactive || return 1
    printf 'start.sh: %s [y/N] ' "$1" >&2
    read -r a || return 1
    [ "$a" = y ] || [ "$a" = Y ]
}
sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum; else shasum -a 256; fi; }
# Single-quote a string for the host shell sbx runs the token command in.
shquote() { printf "'%s'" "$(printf '%s' "$1" | sed "s/'/'\\\\''/g")"; }

# Arguments as a readable command line; a multi-line script is summarised.
show_args() {
    local a out=
    for a in "$@"; do
        case "$a" in
            *"
"*) a="<$(printf '%s\n' "$a" | wc -l | tr -d ' ')-line script>" ;;
            ''|*[!A-Za-z0-9_./:=@%+,-]*) a="$(shquote "$a")" ;;
        esac
        out="$out $a"
    done
    printf '%s' "${out# }"
}

# Every sbx call goes through here: run_sbx [options] <sbx args...>
#   --wait      a call nobody interacts with; with --verbose, say every 15
#               seconds that it's still waiting
#   --no-stderr drop sbx's stderr (kept with --verbose)
#   --no-stdout drop sbx's stdout (sent to stderr with --verbose)
#   --no-debug  no -D even with --verbose (sbx's debug log could show a secret)
#   --exec      replace start.sh with sbx (for attaching to the agent)
# With --verbose, sbx gets -D and each call is shown with its exit status and
# how long it took.
run_sbx() {
    local wait=no quiet=no noout=no debug=yes ex=no rc=0 t0 hb=
    while :; do
        case "${1:-}" in
            --wait) wait=yes; shift ;;
            --no-stderr) quiet=yes; shift ;;
            --no-stdout) noout=yes; shift ;;
            --no-debug) debug=no; shift ;;
            --exec) ex=yes; shift ;;
            *) break ;;
        esac
    done
    if [ "$verbose" = no ]; then
        [ "$ex" = yes ] && exec sbx "$@"
        if [ "$noout" = yes ] && [ "$quiet" = yes ]; then sbx "$@" >/dev/null 2>&1
        elif [ "$noout" = yes ]; then sbx "$@" >/dev/null
        elif [ "$quiet" = yes ]; then sbx "$@" 2>/dev/null
        else sbx "$@"; fi
        return
    fi
    local cmd=(sbx)
    [ "$debug" = yes ] && cmd+=(-D)
    cmd+=("$@")
    say "$(date +%H:%M:%S) + $(show_args "${cmd[@]}")"
    [ "$ex" = yes ] && exec "${cmd[@]}"
    if [ "$wait" = yes ]; then
        # Its own stdout is stderr, so it never holds open a $(...) capture.
        (
            s=
            trap 'kill "$s" 2>/dev/null; exit 0' TERM
            n=0
            while :; do
                sleep 15 & s=$!
                wait "$s"
                n=$((n + 15))
                say "still waiting on sbx $1 (${n}s)"
            done
        ) >&2 &
        hb=$!
        # A background job ignores Ctrl-C, so stop it here before dying.
        trap 'kill "$hb" 2>/dev/null; wait "$hb" 2>/dev/null; exit 130' INT
        trap 'kill "$hb" 2>/dev/null; wait "$hb" 2>/dev/null; exit 143' TERM
    fi
    t0=$SECONDS
    if [ "$noout" = yes ]; then "${cmd[@]}" >&2 || rc=$?; else "${cmd[@]}" || rc=$?; fi
    if [ -n "$hb" ]; then
        kill "$hb" 2>/dev/null || true
        wait "$hb" 2>/dev/null || true
        trap - INT TERM
    fi
    say "$(date +%H:%M:%S) sbx $1 exited $rc after $((SECONDS - t0))s"
    return "$rc"
}

reset=no
verbose=no
agent=claude
agent_set=no
agent_args=()
while [ $# -gt 0 ]; do
    case "$1" in
        --reset) reset=yes; shift ;;
        -v|--verbose) verbose=yes; shift ;;
        -h|--help) sed -n '2,35p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        --) shift; agent_args=("$@"); break ;;
        -*) die "unknown option $1 (try --help)" ;;
        *)
            [ "$agent_set" = no ] || die "one agent only (got '$agent' and '$1')"
            agent="$1"; agent_set=yes; shift ;;
    esac
done
case "$agent" in
    ''|-*|*[!A-Za-z0-9-]*) die "agent name must be letters, digits and '-' (got '$agent')" ;;
esac

if [ "$agent" = claude ]; then name="$slug"; else name="$slug-$agent"; fi
[ ${#name} -le 63 ] || die "sandbox name $name is longer than 63 characters"

command -v sbx >/dev/null 2>&1 || die "sbx isn't on PATH; see .sandbox/README.md to install it"
root="$(git rev-parse --show-toplevel 2>/dev/null)" || die "run this from inside the repo"
# sbx runs the token command from a temporary directory, so the path must be
# absolute; resolve a relative SBX_GH_ENV against where start.sh was run.
gh_env="${SBX_GH_ENV:-$HOME/.config/$repo_id/gh.env}"
case "$gh_env" in /*) ;; *) gh_env="$PWD/$gh_env" ;; esac
cd "$root"

kit=".sandbox/$slug"
ghkit=".sandbox/$slug-github"
[ -f "$kit/$slug.yaml" ] || die "no kit at $kit"

case "${SBX_GITHUB_KIT:-}" in
    yes) use_ghkit=yes ;;
    no) use_ghkit=no ;;
    '') case "$own_github_agents" in *" $agent "*) use_ghkit=no ;; *) use_ghkit=yes ;; esac ;;
    *) die "SBX_GITHUB_KIT must be yes or no" ;;
esac
if [ "$use_ghkit" = yes ] && [ ! -f "$ghkit/$slug-github.yaml" ]; then
    die "no kit at $ghkit"
fi

state_dir="${XDG_STATE_HOME:-$HOME/.local/state}/sbx-start/$repo_id"
hash_file="$state_dir/$name.kit-hash"

# Hash of every file in both kit dirs (working tree, so an uncommitted edit
# counts too), whichever of them this agent uses.
kit_hash() {
    local dirs=("$kit")
    [ -d "$ghkit" ] && dirs+=("$ghkit")
    find "${dirs[@]}" -type f | LC_ALL=C sort | while IFS= read -r f; do
        printf '%s\n' "$f"
        sha256 < "$f"
    done | sha256 | cut -d' ' -f1
}

exists() {
    local names
    names="$(run_sbx --wait --no-stderr ls -q || true)"
    grep -qx -- "$name" <<<"$names"
}

check_token_file() {
    local how value
    how="Create a fine-grained token at https://github.com/settings/personal-access-tokens/new
  for $repo_id only, with Contents: read and write, Pull requests: read and write,
  Metadata: read (always included), and nothing else. Then run this and paste
  the token (it isn't shown, and stays out of command lines and history):
    (umask 077; mkdir -p \"$(dirname "$gh_env")\"; read -rs t; printf 'GH_TOKEN=%s\\n' \"\$t\" > \"$gh_env\"; chmod 600 \"$gh_env\")
  or write the line GH_TOKEN=<token> into $gh_env with your editor and
  chmod 600 it."
    if [ ! -f "$gh_env" ]; then
        die "no token file at $gh_env.
$how"
    fi
    value="$(sed -n '/^GH_TOKEN=/{s///p;q;}' "$gh_env")"
    if [ -z "$value" ]; then
        die "$gh_env has no GH_TOKEN=<token> line.
$how"
    fi
    case "$value" in
        *"$(printf '\r')"*) die "the GH_TOKEN line in $gh_env ends in a carriage return (Windows line ending); save it with plain newlines" ;;
        \"*|\'*) die "the GH_TOKEN value in $gh_env is quoted; write it bare, GH_TOKEN=<token>" ;;
    esac
    if [ -n "$(find "$gh_env" -prune \( -perm -040 -o -perm -004 \) -print)" ]; then
        say "warning: $gh_env can be read by other users; chmod 600 \"$gh_env\""
    fi
}

create() {
    # The first GH_TOKEN= line's value; sed, POSIX and BSD alike.
    local token_cmd
    token_cmd="sed -n '/^GH_TOKEN=/{s///p;q;}' $(shquote "$gh_env")"
    local args=(--name "$name" --clone --kit "./$kit")
    local p
    [ "$use_ghkit" = yes ] && args+=(--kit "./$ghkit")
    for p in ${publish_ports[@]+"${publish_ports[@]}"}; do args+=(--publish "$p"); done
    say "creating sandbox $name ($agent)"
    run_sbx create "${args[@]}" "$agent" "$root"
    mkdir -p "$state_dir"
    kit_hash > "$hash_file"
    # The command, not the token, is stored; sbx runs it on the host when it
    # needs the token (verified now, cached 55 minutes by default).
    if ! run_sbx --wait --no-debug secret set github --sandbox "$name" \
            --command "$token_cmd"; then
        die "sandbox created, but storing the token failed. Retry:
  sbx secret set github --sandbox $name --command $(shquote "$token_cmd")"
    fi
}

# Before removing the sandbox: keep the agent's work. `sbx rm` removes the
# sandbox-<name> remote and with it the remote-tracking branches a fetch
# leaves, so branches with commits that aren't on origin are saved as local
# branches sbx/<name>/<branch>. Inside the sandbox first, a detached HEAD
# (in any worktree) with commits on no branch gets a branch
# sbx-detached-<sha>, so the fetch brings it too. What can't be saved this
# way (uncommitted changes in any worktree, stashes) is listed and needs a
# yes.
# shellcheck disable=SC2016 # runs inside the sandbox, where $WORKSPACE_DIR is set
inspect_sandbox='
cd "$WORKSPACE_DIR" 2>/dev/null || { echo "LOST: could not open the workspace to check it"; exit 0; }
git rev-parse --git-dir >/dev/null 2>&1 || { echo "LOST: $WORKSPACE_DIR is not a git repository"; exit 0; }
wt=
git worktree list --porcelain | while read -r k v; do
    case "$k" in
        worktree) wt=$v ;;
        detached)
            if [ -n "$(git -C "$wt" rev-list -n1 HEAD --not --branches 2>/dev/null)" ]; then
                b="sbx-detached-$(git -C "$wt" rev-parse --short HEAD)"
                if git -C "$wt" branch -f "$b" HEAD >/dev/null 2>&1; then
                    echo "SAVED: detached HEAD in $wt as branch $b"
                else
                    echo "LOST: commits on a detached HEAD in $wt (could not branch them)"
                fi
            fi ;;
    esac
done
git worktree list --porcelain | sed -n "s/^worktree //p" | while IFS= read -r wt; do
    if ! st="$(git -C "$wt" status --porcelain 2>/dev/null)"; then
        echo "LOST: could not check $wt for uncommitted changes"
    elif [ -n "$st" ]; then
        echo "LOST: uncommitted changes in $wt:"
        printf "%s\n" "$st" | sed "s/^/LOST:   /"
    fi
done
n="$(git stash list | wc -l | tr -d " ")"
[ "$n" = 0 ] || echo "LOST: $n stash entries (git stash list)"
'

save_work() {
    local remote="sandbox-$name" ref branch keep report lost
    say "starting $name to save its work (--verbose shows progress)"
    run_sbx --wait --no-stdout exec "$name" true || die "couldn't start $name to save its work; not removing it.
  It may predate running its setup in the background, or its setup may still
  be running: try again in a few minutes. If it has no work worth keeping,
  run sbx rm $name and then start.sh again (its unpushed work is lost)."
    if ! report="$(run_sbx --wait --no-stderr exec "$name" sh -c "$inspect_sandbox")"; then
        report="LOST: couldn't check $name for unsaved work"
    fi
    printf '%s\n' "$report" | sed -n 's/^SAVED: /start.sh: /p' >&2
    git fetch -q "$remote" || die "git fetch $remote failed; not removing $name"
    for ref in $(git for-each-ref --format='%(refname)' "refs/remotes/$remote/"); do
        branch="${ref#refs/remotes/"$remote"/}"
        [ "$branch" = HEAD ] && continue
        [ -n "$(git rev-list -n1 "$ref" --not --remotes=origin 2>/dev/null)" ] || continue
        keep="sbx/$name/$branch"
        if git show-ref -q --verify "refs/heads/$keep"; then
            if [ "$(git rev-parse "refs/heads/$keep")" != "$(git rev-parse "$ref")" ]; then
                die "local branch $keep already exists and differs from $ref; rename or delete it first"
            fi
        else
            git branch -q "$keep" "$ref"
        fi
        say "saved $branch as local branch $keep"
    done
    lost="$(printf '%s\n' "$report" | sed -n 's/^LOST: //p')"
    if [ -n "$lost" ]; then
        say "this would be lost with $name (commit it to a branch inside first to keep it):"
        printf '%s\n' "$lost" >&2
        confirm "Remove $name anyway?" || die "not removing $name"
    fi
}

# sbx keeps its Docker login in the desktop keyring (the freedesktop Secret
# Service) on Linux. With the keyring locked, sbx waits on an unlock prompt
# that never shows over SSH, and start.sh would sit silent. Check first, with
# a timeout; anything else (no keyring, another credential store) is left to
# sbx.
keyring_locked() {
    local obj out rc
    for obj in aliases/default collection/login; do
        rc=0
        out="$(timeout 5 busctl --user call org.freedesktop.secrets \
            "/org/freedesktop/secrets/$obj" org.freedesktop.DBus.Properties \
            Get ss org.freedesktop.Secret.Collection Locked 2>/dev/null)" || rc=$?
        # 124: timed out; 143: killed by SIGTERM (timeout's signal).
        case "$rc" in 124|143) echo timeout; return ;; esac
        [ "$rc" -eq 0 ] || continue
        case "$out" in
            "v b true") echo locked ;;
            *) echo unlocked ;;
        esac
        return
    done
    echo unknown
}

# The process serving the Secret Service, e.g. gnome-keyring-d; empty if
# unknown.
keyring_provider() {
    timeout 5 busctl --user status org.freedesktop.secrets 2>/dev/null | sed -n 's/^Comm=//p' || true
}

# How to unlock the keyring from this shell: prompts on stderr, reads the
# password without echo (and so out of history), and always clears it.
# shellcheck disable=SC2016 # printed for the user to run, not expanded here
unlock_cmd='printf '\''Keyring password: '\'' >&2; read -rs KP; echo; printf '\''%s'\'' "$KP" | gnome-keyring-daemon --replace --unlock --components=secrets; unset KP'

check_keyring() {
    local state provider fix optout
    case "${SBX_KEYRING_CHECK:-yes}" in
        yes) ;;
        no) return 0 ;;
        *) die "SBX_KEYRING_CHECK must be yes or no" ;;
    esac
    [ "$(uname -s)" = Linux ] || return 0
    command -v busctl >/dev/null 2>&1 || return 0
    command -v timeout >/dev/null 2>&1 || return 0
    state="$(keyring_locked)"
    case "$state" in timeout|locked) ;; *) return 0 ;; esac
    provider="$(keyring_provider)"
    optout="(If sbx doesn't use this keyring here, SBX_KEYRING_CHECK=no skips this check.)"
    case "$provider" in
        gnome-keyring-d*)
            fix="Unlock it with your login password, from this shell:
    $unlock_cmd
  This replaces the desktop's keyring daemon with one started from this
  session (log out and back in at the desktop to get the usual one back).
  Then run start.sh again." ;;
        *)
            fix="Unlock ${provider:-the keyring} at the desktop, then run start.sh again." ;;
    esac
    if [ "$state" = timeout ]; then
        die "the desktop keyring (Secret Service on D-Bus) didn't answer within 5 seconds,
  so sbx would hang waiting for its Docker login. It may be stuck on an unlock
  prompt.
  $fix
  $optout"
    fi
    if [ -n "${SSH_CONNECTION:-}" ] || [ -n "${SSH_TTY:-}" ]; then
        die "the desktop keyring is locked, and sbx keeps its Docker login there.
  Over SSH, sbx would wait on an unlock prompt nobody can see.
  $fix
  $optout"
    fi
    if [ -z "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ]; then
        die "the desktop keyring is locked, and sbx keeps its Docker login there.
  There's no display here, so sbx would wait on an unlock prompt nobody can
  see.
  $fix
  $optout"
    fi
    case "$provider" in
        gnome-keyring-d*)
            say "the desktop keyring is locked; the desktop will ask you to unlock it.
  If you're not at the desktop, press Ctrl-C and run:
    $unlock_cmd" ;;
        *) say "the desktop keyring is locked; the desktop will ask you to unlock it" ;;
    esac
}

check_keyring

if [ "$reset" = no ] && exists && [ -f "$hash_file" ] && [ "$(kit_hash)" != "$(cat "$hash_file")" ]; then
    say "the kits under .sandbox/ changed since $name was created; it still runs the old ones"
    if confirm "Recreate $name with the new kits (saves its unpushed branches first)?"; then
        reset=yes
    elif ! interactive; then
        say "no terminal to ask on; carrying on with the old kits (.sandbox/start.sh --reset recreates)"
    fi
elif exists && [ ! -f "$hash_file" ]; then
    say "no record of the kits $name was created with; recording the current ones"
    mkdir -p "$state_dir"
    kit_hash > "$hash_file"
fi

if [ "$reset" = yes ] && exists; then
    check_token_file
    interactive || die "--reset needs a terminal (sbx rm asks to confirm)"
    save_work
    run_sbx rm "$name" || die "$name not removed"
    exists && die "$name still exists; not recreating"
    rm -f "$hash_file"
fi

if ! exists; then
    check_token_file
    create
fi

run=(run --name "$name")
[ ${#agent_args[@]} -gt 0 ] && run+=(-- "${agent_args[@]}")
[ -n "${HERDR_SOCKET_PATH:-}" ] && export HERDR_AGENT="$agent"
run_sbx --exec "${run[@]}"
