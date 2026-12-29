# The quality suite (ADR 0030): the godog scenarios in quality/, which
# check Humhive's quality requirements against the built humhive. The work
# is in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/quality"

desc "Run the quality scenarios (quality/, ADR 0030) against humhive's release and -tags e2e builds"
task :quality do
  Humhive::Quality.new(root: File.expand_path("..", __dir__)).run
rescue Humhive::Error => e
  abort e.message
end
