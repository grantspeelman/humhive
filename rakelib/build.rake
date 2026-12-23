# Builds humhive to run or install: the store page first, then the binary
# that embeds it. rake install builds it, then runs `bin/humhive install`,
# as you, to install or upgrade it (ADR 0015). The work is in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/install"
require_relative "lib/humhive/release_build"

desc "Build bin/humhive with the store page built in (runs page:build first); use this for a real binary"
task build: "page:build" do
  Humhive::ReleaseBuild.new(root: File.expand_path("..", __dir__)).run
rescue Humhive::Error => e
  abort e.message
end

desc "Build bin/humhive (rake build), then install it for you with bin/humhive install; run it again to upgrade"
task install: :build do
  Humhive::Install.new(root: File.expand_path("..", __dir__)).run
rescue Humhive::Error => e
  abort e.message
end
