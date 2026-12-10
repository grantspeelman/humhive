#!/bin/sh
# Lifecycle install hook: runs once, as root, when the sandbox is created.
# Points git at GitHub over HTTPS. The kit's credential@1 entry has the host
# proxy set the Authorization header on requests to github.com with the token
# stored by `sbx secret set github`; the credential helper set here only hands
# git the GH_TOKEN placeholder, so git never stops to prompt. SSH remotes
# (copied from the host checkout in clone mode) are rewritten to HTTPS, since
# there is no SSH agent and github.com:22 isn't allowlisted. Safe to re-run.
# A small POSIX helper rather than `gh auth git-credential`, so git push
# doesn't depend on the workload shipping gh.
set -eu

helper=/usr/local/libexec/sbx-humhive/git-credential-github

git config --system --unset-all url.https://github.com/.insteadof 2>/dev/null || true
git config --system --add url.https://github.com/.insteadOf git@github.com:
git config --system --add url.https://github.com/.insteadOf ssh://git@github.com/

# The empty helper resets any helper the workload set for github.com.
git config --system --unset-all credential.https://github.com.helper 2>/dev/null || true
git config --system --add credential.https://github.com.helper ''
git config --system --add credential.https://github.com.helper "$helper"

# `git push` of a new branch works without -u.
git config --system push.default current
