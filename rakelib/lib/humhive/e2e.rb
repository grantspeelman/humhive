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
#   3. checks the browsers the run needs are installed, and stops with the
#      command that installs them if not (see check_browsers);
#   4. builds bin/humhive-e2e;
#   5. runs `npx playwright test --trace off` in e2e/, with the binary and a
#      new, empty home directory for its data, removed after. Playwright
#      starts the binary itself (e2e/playwright.config.ts).
# The tests run in every project in the config, Chromium (the laptop) and
# WebKit (the iPhone's Safari), unless projects names some: `rake
# "e2e[chromium]"` runs Chromium only, for a machine without WebKit (like
# the sandbox). The browsers aren't installed here, only checked: CI
# installs both with `npx playwright install --with-deps chromium webkit`
# before rake e2e, the sandbox has Chromium already, and a developer
# installs them once (README.md, "Developer setup").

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
    CONFIG = "e2e/playwright.config.ts"
    # The project names that are Playwright browsers. Each project in the
    # config is named after the browser it runs in.
    BROWSERS = %w[chromium firefox webkit].freeze
    # The file Playwright writes in a browser's directory once it has
    # installed it all.
    MARKER = "INSTALLATION_COMPLETE"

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
      check_browsers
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

    # Stops with the command to run when a browser the run needs isn't
    # installed. Those are the browsers of the projects given, or of every
    # project in e2e/playwright.config.ts when none are. For each, `npx
    # playwright install --dry-run --only-shell <browser>` lists where
    # Playwright keeps what a headless run of it uses (under
    # PLAYWRIGHT_BROWSERS_PATH when that's set): for Chromium only its
    # headless shell, not the full browser, so a Chromium installed with
    # --only-shell passes. Each must hold Playwright's INSTALLATION_COMPLETE
    # marker. A project that isn't named after a browser isn't checked (it's
    # said so), and is left to Playwright.
    def check_browsers
      browsers, others = run_projects.partition { |project| BROWSERS.include?(project) }
      others.each do |project|
        @out.puts "e2e: project #{project} isn't named after a browser, so its browser isn't checked"
      end
      missing = browsers.reject { |browser| installed?(browser) }
      return if missing.empty?

      list = missing.join(" ")
      fail! "Playwright's #{sentence(missing)} #{missing.one? ? "isn't" : "aren't"} installed; " \
            "run `cd e2e && npx playwright install #{list}` (on Linux, then `npx playwright install-deps #{list}` " \
            "for the system libraries #{missing.one? ? 'it needs' : 'they need'})"
    end

    # The directories in the output of `npx playwright install --dry-run`,
    # from its "Install location:" lines, but for "<system>" (a browser
    # installed system-wide, like Chrome's channels) and ffmpeg's: Playwright
    # only needs ffmpeg to record video, and e2e/playwright.config.ts records
    # none.
    def self.install_locations(output)
      output.scan(/^[ \t]*Install location:[ \t]*(\S.*?)[ \t]*\r?$/).flatten
            .reject { |dir| dir.start_with?("<") || File.basename(dir).start_with?("ffmpeg-") }
    end

    # A JavaScript string literal, quoted with ', " or `.
    STRING = /'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|`(?:\\.|[^`\\])*`/m

    # The names of the projects in a Playwright config's `projects: [...]`,
    # one per entry that has a `name:` (its key and value quoted any way),
    # wherever it is in the entry. Comments are left out, and so are names
    # elsewhere, like webServer's. Its limit: it doesn't know regex
    # literals, so one with a quote or // in it (like /it's/ or /a\//)
    # can throw off where it thinks strings and comments are.
    def self.project_names(config)
      code = config.gsub(%r{(#{STRING})|/\*.*?\*/|//[^\n]*}m) { Regexp.last_match(1).to_s }
      # code with each string's contents blanked out, so the brackets and
      # braces in strings aren't counted.
      masked = code.gsub(STRING) { |string| string[0] + (" " * (string.size - 2)) + string[-1] }
      return [] unless masked =~ /\bprojects:\s*\[/

      from = Regexp.last_match.end(0)
      top_level_entries(masked[from..]).filter_map do |range|
        code[from..][range][/(?<![\w$'"`])['"`]?name['"`]?\s*:\s*(['"`])([^'"`]+)\1/, 2]
      end
    end

    # The ranges of the {...} entries at the top level of an array's
    # contents, up to the ] that closes it.
    def self.top_level_entries(code)
      entries = []
      depth = 0
      entry_start = nil
      code.each_char.with_index do |char, index|
        case char
        when "{", "["
          entry_start = index if char == "{" && depth.zero?
          depth += 1
        when "}", "]"
          return entries if depth.zero?

          depth -= 1
          entries << (entry_start..index) if char == "}" && depth.zero?
        end
      end
      entries
    end
    private_class_method :top_level_entries

    private

    def run_projects
      return @projects unless @projects.empty?

      config = path(CONFIG)
      fail! "no #{CONFIG} to read the projects from" unless File.file?(config)
      projects = self.class.project_names(File.read(config))
      fail! "found no projects in #{CONFIG}" if projects.empty?
      projects
    end

    def installed?(browser)
      command = ["npx", "playwright", "install", "--dry-run", "--only-shell", browser]
      output, ok = execute({}, *command, chdir: path("e2e"), capture: true)
      fail! "checking Playwright's #{browser} is installed: #{command.join(' ')} failed:\n#{output}" unless ok
      dirs = self.class.install_locations(output)
      fail! "found no install location for #{browser} in the output of #{command.join(' ')}:\n#{output}" if dirs.empty?
      dirs.all? { |dir| File.file?(File.join(dir, MARKER)) }
    end

    # "a", "a and b", "a, b and c".
    def sentence(words) = words.size > 1 ? "#{words[0...-1].join(', ')} and #{words.last}" : words.first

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
