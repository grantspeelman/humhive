# The end-to-end tests: Playwright (e2e/) against the e2e build of humhive,
# with the real store page built in. The work is in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/e2e"

desc "Run the Playwright end-to-end tests (e2e/) against humhive built with -tags e2e (builds the page first)"
task e2e: "page:build" do
  Humhive::E2e.new(root: File.expand_path("..", __dir__)).run
rescue Humhive::Error => e
  abort e.message
end
