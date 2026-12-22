# Humhive's project scripts, as Rake tasks. Rake loads every rakelib/*.rake
# file on its own; `rake -T` lists the tasks. The .rake files are thin: each
# task calls a class in rakelib/lib/humhive/, loaded with require_relative.
#
# Scripts are Ruby (stdlib only). Bash is kept for what runs before mise has
# installed Ruby (the sandbox kit's hooks, .claude/hooks/session-start.sh and
# .cursor/install-mise.sh), for the Grok Build cloud setup in `.cursor/`
# (`.cursor/install.sh` continues after mise install), and for scripts that
# run on the host, like .sandbox/start.sh.

# The tasks are written for the Ruby that mise.toml pins. An older Ruby (say
# macOS's /usr/bin/rake, Ruby 2.6) can't even parse them, so say what's wrong
# before rake loads rakelib/. Keep this file parseable by old Rubies.
if RUBY_VERSION.to_i < 4
  abort "These Rake tasks need the Ruby pinned in mise.toml, but rake is running " \
        "Ruby #{RUBY_VERSION} (#{RbConfig.ruby}). Put mise's shims on PATH " \
        "(mise activate), or run `mise exec -- rake ...`."
end

# Write output straight away, so it stays in order with the output of the
# commands the tasks run and with messages on stderr.
$stdout.sync = true
