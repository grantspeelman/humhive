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
      .on("npx", "playwright", "install", "--dry-run") { |call| dry_run(call.command.last) }
  end
  let(:e2e) { Humhive::E2e.new(root: dir, out: out, open3: open3) }

  def pin(mise: "1.63.0", package: "1.63.0")
    write("mise.toml", %([tools]\ngo = "1.27.4"\n"npm:playwright" = "#{mise}"\n))
    write("e2e/package.json", JSON.generate("devDependencies" => { "@playwright/test" => package }))
  end

  # Where the --only-shell dry run says each browser's parts go, under
  # dir/browsers: for Chromium its headless shell, not the full browser.
  def locations(browser)
    parts = { "chromium" => %w[chromium_headless_shell-1243 ffmpeg-1011],
              "webkit" => %w[webkit-2359 ffmpeg-1011] }.fetch(browser)
    parts.map { |part| File.join(dir, "browsers", part) }
  end

  # Output like Playwright 1.63's `npx playwright install --dry-run browser`.
  def dry_run(browser)
    locations(browser).map do |location|
      "Some Browser 1.0 (playwright #{File.basename(location)})\n" \
        "  Install location:    #{location}\n" \
        "  Download url:        https://cdn.playwright.dev/builds/#{File.basename(location)}.zip\n\n"
    end.join
  end

  # Installs just browsers' parts as Playwright does, but for the ones in
  # except.
  def browsers_installed(*browsers, except: [])
    FileUtils.rm_rf(File.join(dir, "browsers"))
    browsers.flat_map { |browser| locations(browser) }.each do |location|
      FileUtils.mkdir_p(location)
      File.write(File.join(location, "INSTALLATION_COMPLETE"), "") unless except.include?(File.basename(location))
    end
  end

  def installed(version)
    write("e2e/node_modules/@playwright/test/package.json", JSON.generate("version" => version))
  end

  before do
    pin
    write("internal/storepage/dist/index.html", "<html>")
    write("e2e/playwright.config.ts", <<~TS)
      export default defineConfig({
        projects: [
          { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
          { name: 'webkit', use: { ...devices['iPhone 15'] }, testIgnore: 'login.spec.ts' },
        ],
      });
    TS
    browsers_installed("chromium", "webkit")
  end

  it "installs the packages, checks the browsers, builds the e2e binary and runs Playwright with it and a fresh home" do
    e2e.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:capture2e, %w[npm ci --ignore-scripts --no-audit --no-fund], { chdir: File.join(dir, "e2e") }],
      [:capture2e, %w[npx playwright install --dry-run --only-shell chromium], { chdir: File.join(dir, "e2e") }],
      [:capture2e, %w[npx playwright install --dry-run --only-shell webkit], { chdir: File.join(dir, "e2e") }],
      [:capture2e, %w[go build -tags e2e -o bin/humhive-e2e ./cmd/humhive], { chdir: dir }],
      [:popen2e, %w[npx playwright test --trace off], { chdir: File.join(dir, "e2e") }]
    ]
    _(open3.calls.first(4).map(&:env)).must_equal [{}, {}, {}, {}]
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

    _(open3.commands.map(&:first)).must_equal %w[npx npx go npx]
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
    open3.on("npx", "playwright", "test", output: "  1 failed\n", status: 1)

    error = _ { e2e.run }.must_raise Humhive::Error
    # Its output went to out as it ran, so the message doesn't repeat it.
    _(error.message).must_equal "FAIL: npx playwright test --trace off failed"
    _(out.string).must_include "  1 failed\n"
    _(out.string).wont_include "e2e: passed"
  end

  it "fails when Playwright can't be started" do
    installed("1.63.0")
    open3.on("npx", "playwright", "test") { raise Errno::ENOENT, "npx" }

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: npx playwright test --trace off failed"
  end

  describe "checking the browsers" do
    before { installed("1.63.0") }

    it "stops before building when one is missing, naming it and the command that installs it" do
      browsers_installed("chromium", "webkit", except: %w[webkit-2359])

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: Playwright's webkit isn't installed; run `cd e2e && npx playwright install " \
                                  "webkit` (on Linux, then `npx playwright install-deps webkit` for the system " \
                                  "libraries it needs)"
      _(open3.commands.map(&:first)).must_equal %w[npx npx]
    end

    it "counts a browser as missing when any part the dry run lists is, like the headless shell" do
      browsers_installed("chromium", "webkit", except: %w[chromium_headless_shell-1243])

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_include "Playwright's chromium isn't installed"
    end

    it "passes without the full Chromium, which headless runs don't use, and without ffmpeg" do
      browsers_installed("chromium", "webkit", except: %w[ffmpeg-1011])

      e2e.run

      _(File.exist?(File.join(dir, "browsers/chromium-1243"))).must_equal false
      _(out.string).must_include "e2e: passed"
    end

    it "names three or more missing browsers as a list" do
      write("e2e/playwright.config.ts", "projects: [{ name: 'chromium' }, { name: 'firefox' }, { name: 'webkit' }]")
      open3.on("npx", "playwright", "install", "--dry-run") do |call|
        browser = call.command.last
        "Browser (playwright #{browser})\n  Install location:    #{File.join(dir, 'none', browser)}\n"
      end

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_include "Playwright's chromium, firefox and webkit aren't installed; " \
                                    "run `cd e2e && npx playwright install chromium firefox webkit`"
    end

    it "counts a directory without Playwright's marker as missing, and names every missing browser" do
      FileUtils.rm_r(File.join(dir, "browsers"))
      FileUtils.mkdir_p(locations("chromium") + locations("webkit"))

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_include "Playwright's chromium and webkit aren't installed; " \
                                    "run `cd e2e && npx playwright install chromium webkit`"
      _(error.message).must_include "`npx playwright install-deps chromium webkit` for the system libraries they need"
    end

    it "checks only the projects it's given" do
      browsers_installed("chromium", "webkit", except: %w[webkit-2359])

      Humhive::E2e.new(root: dir, projects: %w[chromium], out: out, open3: open3).run

      _(open3.commands.first).must_equal %w[npx playwright install --dry-run --only-shell chromium]
      _(open3.commands.map(&:first)).must_equal %w[npx go npx]
    end

    it "says it doesn't check a project that isn't named after a browser" do
      Humhive::E2e.new(root: dir, projects: %w[iphone], out: out, open3: open3).run

      _(open3.commands.map(&:first)).must_equal %w[go npx]
      _(out.string).must_include "e2e: project iphone isn't named after a browser, so its browser isn't checked\n"
    end

    it "fails clearly when the dry run fails, with its output" do
      open3.on("npx", "playwright", "install", output: "Error: Invalid installation targets", status: 1)

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: checking Playwright's chromium is installed: npx playwright install " \
                                  "--dry-run --only-shell chromium failed:\nError: Invalid installation targets"
    end

    it "fails clearly when the dry run lists no install location" do
      open3.on("npx", "playwright", "install", output: "something else\n")

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_include "found no install location for chromium in the output of " \
                                    "npx playwright install --dry-run --only-shell chromium:\nsomething else"
    end

    it "fails when the config has no projects to check" do
      write("e2e/playwright.config.ts", "export default defineConfig({});\n")

      error = _ { e2e.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: found no projects in e2e/playwright.config.ts"
    end

    it "reads the projects from the repository's real config" do
      write("e2e/playwright.config.ts", File.read(File.expand_path("../../../e2e/playwright.config.ts", __dir__)))

      e2e.run

      _(open3.commands.first(2)).must_equal [%w[npx playwright install --dry-run --only-shell chromium],
                                             %w[npx playwright install --dry-run --only-shell webkit]]
    end
  end

  describe ".project_names" do
    it "reads only the projects' names, wherever name is, leaving out comments and webServer's names" do
      config = <<~TS
        export default defineConfig({
          use: { baseURL: 'https://example.com/a//b' }, // name: 'nope'
          projects: [
            { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
            // { name: 'firefox', use: { ...devices['Desktop Firefox'] } },
            /* { name: 'edge' }, */
            { use: { ...devices['iPhone 15'] }, testIgnore: ['login.spec.ts'], name: "webkit" },
            {
              testMatch: /a\/\/b/,
              name: 'mobile',
            },
          ],
          webServer: [{ name: 'store', command: 'humhive serve' }],
        });
      TS

      _(Humhive::E2e.project_names(config)).must_equal %w[chromium webkit mobile]
    end

    it "doesn't count brackets or braces in strings" do
      config = <<~TS
        projects: [
          { name: 'chromium', testIgnore: 'x]' },
          { testMatch: "a{b", name: 'webkit' },
          { name: 'firefox', grep: `}]` },
        ],
      TS

      _(Humhive::E2e.project_names(config)).must_equal %w[chromium webkit firefox]
    end

    it "reads a backtick-quoted name and a quoted name key" do
      config = "projects: [{ name: `chromium` }, { 'name': 'webkit' }, { \"name\": \"firefox\" }, { testName: 'no' }]"

      _(Humhive::E2e.project_names(config)).must_equal %w[chromium webkit firefox]
    end

    it "finds none without a projects array" do
      _(Humhive::E2e.project_names("export default defineConfig({ webServer: [{ name: 'store' }] });")).must_equal []
    end
  end

  describe ".install_locations" do
    it "reads the directories from Playwright 1.63's dry run, skipping <system> and ffmpeg ones" do
      output = <<~OUT
        Chrome for Testing 153.0.8010.12 (playwright chromium v1243)
          Install location:    /opt/pw-browsers/chromium-1243
          Download url:        https://cdn.playwright.dev/builds/cft/153.0.8010.12/linux64/chrome-linux64.zip

        FFmpeg (playwright ffmpeg v1011)
          Install location:    /opt/pw-browsers/ffmpeg-1011
          Download url:        https://cdn.playwright.dev/dbazure/download/playwright/builds/ffmpeg/1011/ffmpeg-linux.zip
          Download fallback 1: https://playwright.download.prss.microsoft.com/dbazure/download/playwright/builds/ffmpeg/1011/ffmpeg-linux.zip

        Chrome Headless Shell 153.0.8010.12 (playwright chromium-headless-shell v1243)
          Install location:    /home/a user/.cache/ms-playwright/chromium_headless_shell-1243\r
          Download url:        https://cdn.playwright.dev/builds/cft/153.0.8010.12/linux64/chrome-headless-shell-linux64.zip

        Google Chrome (playwright chrome)
          Install location:    <system>
      OUT

      _(Humhive::E2e.install_locations(output)).must_equal [
        "/opt/pw-browsers/chromium-1243",
        "/home/a user/.cache/ms-playwright/chromium_headless_shell-1243"
      ]
    end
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
