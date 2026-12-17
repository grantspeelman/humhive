# The work behind `rake e2e` (rakelib/e2e.rake): the Playwright end-to-end
# tests in e2e/, against the e2e build of humhive (`go build -tags e2e`,
# D29 in plans/first-workflow-skeleton.md), which serves on a local fake
# tailnet over HTTPS on 127.0.0.1.
#
# The task builds the store page first (rake page:build), so the binary
# embeds the real page. Then this:
#   1. checks e2e/package.json pins @playwright/test at the version
#      mise.toml pins Playwright at, so both use the same browsers;
#   2. installs e2e's packages from its package-lock.json (npm ci) when the
#      pinned version isn't installed;
#   3. builds bin/humhive-e2e;
#   4. runs `npx playwright test --trace off` in e2e/, with the binary and a
#      new, empty home directory for its data, removed after. Playwright
#      starts the binary itself (e2e/playwright.config.ts).
# The tests run in every project in the config, Chromium (the laptop) and
# WebKit (the iPhone's Safari), unless projects names some: `rake
# "e2e[chromium]"` runs Chromium only, for a machine without WebKit (like
# the sandbox). The browsers aren't installed here: CI installs both with
# `npx playwright install --with-deps chromium webkit`, and the sandbox has
# Chromium already.

require "io/console"
require "json"
require "open3"
require "tmpdir"
require_relative "error"
require_relative "mise_pins"
require_relative "streaming"

module Humhive
  class E2e
    PACKAGE = "@playwright/test"
    BINARY = "bin/humhive-e2e"
    INDEX = "internal/storepage/dist/index.html"

    # root is the repository. projects are the Playwright projects to run
    # (all when empty). Every command runs through open3 (Open3, or a fake
    # in the specs); Playwright's output goes to out as it arrives.
    def initialize(root:, projects: [], out: $stdout, open3: Open3)
      @root = root
      @projects = projects
      @out = out
      @open3 = open3
    end

    def run
      want = pinned_playwright
      fail! "the store page isn't built (no #{INDEX}); run rake page:build first" unless File.file?(path(INDEX))
      install(want)
      @out.puts "e2e: building #{BINARY} with -tags e2e"
      command!({}, "go", "build", "-tags", "e2e", "-o", BINARY, "./cmd/humhive", chdir: @root)
      Dir.mktmpdir("humhive-e2e") do |home|
        env = { "HUMHIVE_E2E_BIN" => path(BINARY), "HUMHIVE_E2E_HOME" => home }.merge(force_tty)
        projects = @projects.flat_map { |project| ["--project", project] }
        command!(env, "npx", "playwright", "test", "--trace", "off", *projects, chdir: path("e2e"), capture: false)
      end
      @out.puts "e2e: passed"
    end

    # The version of @playwright/test e2e/package.json pins, which must be
    # mise.toml's Playwright version.
    def pinned_playwright
      mise = MisePins.read(path("mise.toml"))["npm:playwright"]
      package = JSON.parse(File.read(path("e2e/package.json"))).dig("devDependencies", PACKAGE)
      unless package == mise
        fail! "e2e/package.json pins #{PACKAGE} at #{package.inspect}, but mise.toml pins npm:playwright at " \
              "#{mise.inspect}; pin both at the same exact version"
      end
      package
    end

    private

    def install(want)
      installed = path("e2e/node_modules", PACKAGE, "package.json")
      return if File.file?(installed) && JSON.parse(File.read(installed))["version"] == want

      @out.puts "e2e: installing e2e's packages (npm ci)"
      command!({}, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund", chdir: path("e2e"))
    end

    def path(*parts) = File.join(@root, *parts)

    # Playwright's output reaches out through a pipe, so on a terminal it's
    # told it has one (PLAYWRIGHT_FORCE_TTY, with the terminal's size, or "1"
    # when that can't be read), to keep its colours and live progress. A
    # PLAYWRIGHT_FORCE_TTY already set is left alone.
    def force_tty
      return {} if ENV.key?("PLAYWRIGHT_FORCE_TTY") || !(@out.respond_to?(:tty?) && @out.tty?)

      rows, cols = begin
        @out.winsize
      rescue StandardError
        nil
      end
      { "PLAYWRIGHT_FORCE_TTY" => cols.to_i.positive? && rows.to_i.positive? ? "#{cols}x#{rows}" : "1" }
    end

    def command!(env, *command, chdir:, capture: true)
      output, ok = execute(env, *command, chdir: chdir, capture: capture)
      fail! "#{command.join(' ')} failed#{":\n#{output}" unless output.empty?}" unless ok
    end

    # The command's combined output and whether it succeeded; with capture:
    # false the output goes to out as it arrives, and is "".
    def execute(env, *command, chdir:, capture:)
      if capture
        output, status = @open3.capture2e(env, *command, chdir: chdir)
        [output, status.success?]
      else
        ["", Streaming.run(@open3, @out, env, *command, chdir: chdir)]
      end
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
