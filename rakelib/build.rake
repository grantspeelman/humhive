# Builds humhive to run or install: the store page first, then the binary
# that embeds it. The work is in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/release_build"

desc "Build bin/humhive with the store page built in (runs page:build first); use this for a real binary"
task build: "page:build" do
  Humhive::ReleaseBuild.new(root: File.expand_path("..", __dir__)).run
rescue Humhive::Error => e
  abort e.message
end
