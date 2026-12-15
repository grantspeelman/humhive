# Builds the Flutter store page (frontend/) into the humhive binary's
# embedded files. The work is in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/page_build"

namespace :page do
  desc "Build the store page for the web into internal/storepage/dist (embedded by go build)"
  task :build do
    Humhive::PageBuild.new(root: File.expand_path("..", __dir__)).run
  rescue Humhive::Error => e
    abort e.message
  end
end
