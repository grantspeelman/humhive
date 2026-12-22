# Builds humhive to run or install: the store page first, then the binary
# that embeds it. The work is in lib/humhive/. rake install then runs the
# built binary's install subcommand, as you (ADR 0015).

require_relative "lib/humhive/error"
require_relative "lib/humhive/release_build"

desc "Build bin/humhive with the store page built in (runs page:build first); use this for a real binary"
task build: "page:build" do
  Humhive::ReleaseBuild.new(root: File.expand_path("..", __dir__)).run
rescue Humhive::Error => e
  abort e.message
end

desc "Build bin/humhive (rake build), then install it for you with bin/humhive install; run it again to upgrade"
task install: :build do
  root = File.expand_path("..", __dir__)
  binary = File.join(root, Humhive::ReleaseBuild::BINARY)
  sh(binary, "install", chdir: root) do |ok, status|
    abort "FAIL: #{Humhive::ReleaseBuild::BINARY} install failed (#{status}); see its output above" unless ok
  end
end
