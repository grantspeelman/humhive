# The end-to-end tests: Playwright (e2e/) against the e2e build of humhive,
# with the real store page built in. The work is in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/e2e"

desc "Run the Playwright end-to-end tests (e2e/) in Chromium and WebKit, or the browsers given " \
     "(rake \"e2e[chromium]\"), against humhive built with -tags e2e (builds the page first)"
task :e2e, [:projects] => "page:build" do |_task, args|
  projects = [args[:projects], *args.extras].compact
  Humhive::E2e.new(root: File.expand_path("..", __dir__), projects: projects).run
rescue Humhive::Error => e
  abort e.message
end
