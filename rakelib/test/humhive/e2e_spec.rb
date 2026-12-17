require_relative "../spec_helper"
require_relative "../../lib/humhive/e2e"
require "json"
require "stringio"

describe Humhive::E2e do
  let(:out) { StringIO.new }
  # Whether Playwright's home existed while it ran. npm ci installs the
  # pinned package.
  let(:home_existed) { [] }
  let(:open3) do
    FakeOpen3.new
      .on("npm", "ci") do
        installed("1.63.0")
        "added 3 packages\n"
      end
      .on("npx") do |call|
        home_existed << File.directory?(call.env["HUMHIVE_E2E_HOME"])
        "  ok 1 [chromium] apps.spec.ts\n"
      end
  end
  let(:e2e) { Humhive::E2e.new(root: dir, out: out, open3: open3) }

  def pin(mise: "1.63.0", package: "1.63.0")
    write("mise.toml", %([tools]\ngo = "1.27.4"\n"npm:playwright" = "#{mise}"\n))
    write("e2e/package.json", JSON.generate("devDependencies" => { "@playwright/test" => package }))
  end

  def installed(version)
    write("e2e/node_modules/@playwright/test/package.json", JSON.generate("version" => version))
  end

  before do
    pin
    write("internal/storepage/dist/index.html", "<html>")
  end

  it "installs the packages, builds the e2e binary and runs Playwright with it and a fresh home" do
    e2e.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:capture2e, %w[npm ci --ignore-scripts --no-audit --no-fund], { chdir: File.join(dir, "e2e") }],
      [:capture2e, %w[go build -tags e2e -o bin/humhive-e2e ./cmd/humhive], { chdir: dir }],
      [:popen2e, %w[npx playwright test --trace off], { chdir: File.join(dir, "e2e") }]
    ]
    _(open3.calls.first(2).map(&:env)).must_equal [{}, {}]
    playwright = open3.calls.last
    _(playwright.env["HUMHIVE_E2E_BIN"]).must_equal File.join(dir, "bin/humhive-e2e")
    _(home_existed).must_equal [true]
    _(File.exist?(playwright.env["HUMHIVE_E2E_HOME"])).must_equal false
    # Playwright's output goes to out; npm's and go's only on failure.
    _(out.string).must_equal "e2e: installing e2e's packages (npm ci)\n" \
                             "e2e: building bin/humhive-e2e with -tags e2e\n" \
                             "  ok 1 [chromium] apps.spec.ts\n" \
                             "e2e: passed\n"
  end

  it "runs only the projects it's given" do
    installed("1.63.0")

    Humhive::E2e.new(root: dir, projects: %w[chromium webkit], out: out, open3: open3).run

    _(open3.commands.last).must_equal %w[npx playwright test --trace off --project chromium --project webkit]
  end

  it "doesn't reinstall the pinned version" do
    installed("1.63.0")

    e2e.run

    _(open3.commands.map(&:first)).must_equal %w[go npx]
  end

  it "reinstalls another version" do
    installed("1.62.0")

    e2e.run

    _(open3.commands.first.first(2)).must_equal %w[npm ci]
  end

  it "fails when the pins differ, before running anything" do
    pin(package: "^1.63.0")

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_include 'pins @playwright/test at "^1.63.0"'
    _(error.message).must_include '"1.63.0"'
    _(open3.calls).must_be_empty
  end

  it "fails when the page isn't built" do
    FileUtils.rm(File.join(dir, "internal/storepage/dist/index.html"))

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_include "rake page:build"
    _(open3.calls).must_be_empty
  end

  it "fails when a command fails, with its output" do
    open3.on("go", output: "go broke", status: 1)

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: go build -tags e2e -o bin/humhive-e2e ./cmd/humhive failed:\ngo broke"
  end

  it "fails when npm ci fails, with its output" do
    open3.on("npm", output: "npm ERR! lockfile", status: 1)

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: npm ci --ignore-scripts --no-audit --no-fund failed:\nnpm ERR! lockfile"
  end

  it "fails when Playwright fails" do
    installed("1.63.0")
    open3.on("npx", output: "  1 failed\n", status: 1)

    error = _ { e2e.run }.must_raise Humhive::Error
    # Its output went to out as it ran, so the message doesn't repeat it.
    _(error.message).must_equal "FAIL: npx playwright test --trace off failed"
    _(out.string).must_include "  1 failed\n"
    _(out.string).wont_include "e2e: passed"
  end

  it "fails when Playwright can't be started" do
    installed("1.63.0")
    open3.on("npx") { raise Errno::ENOENT, "npx" }

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: npx playwright test --trace off failed"
  end

  describe "on a terminal" do
    # An out that says it's a terminal of size (rows, cols), or one whose
    # size can't be read when size is nil.
    class TerminalOut < StringIO
      def initialize(size) = super().tap { @size = size }
      def tty? = true
      def winsize = @size || raise(Errno::ENOTTY)
    end

    # Playwright's environment from a run with out, with
    # PLAYWRIGHT_FORCE_TTY set to set in ENV (unset when nil) meanwhile.
    def playwright_env(out, set: nil)
      saved = ENV.fetch("PLAYWRIGHT_FORCE_TTY", nil)
      ENV["PLAYWRIGHT_FORCE_TTY"] = set
      installed("1.63.0")
      Humhive::E2e.new(root: dir, out: out, open3: open3).run
      open3.calls.last.env
    ensure
      ENV["PLAYWRIGHT_FORCE_TTY"] = saved
    end

    it "tells Playwright it has a terminal, of the terminal's size" do
      _(playwright_env(TerminalOut.new([24, 80]))["PLAYWRIGHT_FORCE_TTY"]).must_equal "80x24"
    end

    it "tells Playwright it has a terminal when its size can't be read" do
      _(playwright_env(TerminalOut.new(nil))["PLAYWRIGHT_FORCE_TTY"]).must_equal "1"
    end

    it "doesn't when out isn't a terminal" do
      _(playwright_env(StringIO.new)).wont_include "PLAYWRIGHT_FORCE_TTY"
    end

    it "leaves a PLAYWRIGHT_FORCE_TTY already set alone" do
      _(playwright_env(TerminalOut.new([24, 80]), set: "0")).wont_include "PLAYWRIGHT_FORCE_TTY"
    end
  end
end
