# Checks for the Go module at the repository root (not the spikes, which are
# their own modules). The checks are in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/go_cover"

namespace :go do
  desc "Check the Go tests cover 100% of statements and branches (gobco), with and without -tags e2e"
  task :cover do
    Humhive::GoCover.new(root: File.expand_path("..", __dir__)).run
  rescue Humhive::Error => e
    abort e.message
  end
end
