# The checks behind `rake sandbox:smoke` (rakelib/sandbox.rake): that the
# Docker Sandbox environment (.sandbox/) is fit for humhive. Each check prints
# "ok - ...", or "skip - ..." where it doesn't apply, and the first failure
# exits 1 with "FAIL: ...". The checks that need a real sandbox (network
# policy, SSH agent) only run where IS_SANDBOX=1.

require "etc"
require "json"
require "open3"
require_relative "error"
require_relative "mise_pins"

module Humhive
  class SandboxSmokeTest
    LIB = "/usr/local/libexec/sbx-humhive"
    # The browser zips baked into the image when it was built.
    BROWSER_CACHE = "/usr/local/share/sbx-humhive/browser-cache"

    # Launches both browsers headless; see rakelib/sandbox/launch_chromium.js.
    LAUNCH_CHROMIUM = File.expand_path("../../sandbox/launch_chromium.js", __dir__)

    # The root module's tools (go.mod's tool block), each with arguments that
    # just print its version: gobco for rake go:cover, gqlgen for go
    # generate. The spec checks this matches go.mod.
    GO_TOOLS = [%w[gobco -version], %w[gqlgen version]].freeze

    # The machines (uname -m) mise installs Flutter on: mise.toml limits it
    # to linux/x64, as Flutter publishes no Linux arm64 SDK.
    FLUTTER_MACHINES = %w[x86_64].freeze

    # Whether the checkout at dir has the end-to-end tests, whose packages
    # setup.sh installs only then.
    def self.e2e_suite?(dir) = File.file?(File.join(dir, "e2e", "package-lock.json"))

    # Whether mise.toml installs Flutter on a Linux machine of this kind.
    def self.flutter_machine?(machine) = FLUTTER_MACHINES.include?(machine)

    # The name of each tool in a go.mod's tool block (or single-line tool
    # directives): the last path element, or the one before a major-version
    # suffix (github.com/x/tool/v2 is "tool").
    def self.go_mod_tools(path)
      tools = []
      block = false
      File.foreach(path, chomp: true) do |line|
        line = line.sub(%r{//.*}, "").strip
        if line == "tool ("
          block = true
        elsif block && line == ")"
          block = false
        elsif block && !line.empty?
          tools << tool_name(line)
        elsif (single = line.match(/\Atool\s+(\S+)\z/))
          tools << tool_name(single[1])
        end
      end
      tools
    end

    def self.tool_name(path)
      parts = path.split("/")
      parts.pop if parts.length > 1 && parts.last.match?(/\Av\d+\z/)
      parts.last
    end
    private_class_method :tool_name

    def run
      check_overlay
      check_git
      check_pager
      check_setup
      check_project
      check_boundary
      puts "all smoke tests passed"
    end

    private

    def check_overlay
      fail! "the kit's overlay isn't installed (#{LIB}/setup.sh missing)" unless File.executable?("#{LIB}/setup.sh")
      pass "kit overlay installed"
    end

    def check_git
      section "git over HTTPS"
      unless output("git", "ls-remote", "--get-url", "git@github.com:octo/repo.git") == "https://github.com/octo/repo.git"
        fail! "git doesn't rewrite GitHub SSH remotes to HTTPS"
      end
      pass "GitHub SSH remotes go over HTTPS"

      credential = output({ "GIT_TERMINAL_PROMPT" => "0" }, "git", "credential", "fill",
                          stdin_data: "protocol=https\nhost=github.com\n\n", err: File::NULL)
      fail! "git has no credential helper for github.com" unless credential.lines(chomp: true).include?("username=x-access-token")
      pass "git has the proxy-managed credential helper for github.com"

      name = output("git", "config", "user.name")
      email = output("git", "config", "user.email")
      if !name.empty? && !email.empty?
        pass "git identity set (#{name})"
      elsif in_sandbox?
        fail! "no git user.name/user.email (commits would be agent@...docker.internal). Set your host's git identity " \
              "and recreate, or from the host: sbx exec <sandbox> git config --global user.name 'Your Name'; " \
              "sbx exec <sandbox> git config --global user.email you@example.com"
      else
        skip "git identity (not set here; sbx supplies it inside a sandbox)"
      end
    end

    def check_pager
      section "pager"
      pager = which("pager")
      fail! "the kit's pager isn't first on PATH (#{pager || 'none'})" unless pager == "/usr/local/bin/pager"
      fail! "pager doesn't run" unless output("pager", stdin_data: "x\n") == "x"
      pass "pager runs"

      git_pager, status = Open3.capture2("git", "var", "GIT_PAGER")
      fail! "git var GIT_PAGER failed" unless status.success?
      git_pager = git_pager.chomp
      # git runs its pager through the shell.
      unless output("sh", "-c", git_pager, stdin_data: "x\n") == "x"
        fail! "git's pager (#{git_pager}) doesn't run; check GIT_PAGER, PAGER and core.pager"
      end
      pass "git's pager (#{git_pager}) runs"
    end

    def check_setup
      section "dependency setup"
      fail! "setup.sh failed" unless system("#{LIB}/setup.sh", Dir.pwd)
      pass "setup.sh ran"

      log, status = Open3.capture2e("#{LIB}/setup.sh", Dir.pwd)
      unless status.success?
        warn log
        fail! "setup.sh failed on a second run"
      end
      if log.include?("dependencies installed")
        warn log
        fail! "setup.sh reinstalled dependencies with nothing changed"
      end
      pass "setup.sh is idempotent"
    end

    def check_project
      section "project"
      # Expected versions come from their source of truth, mise.toml.
      pins = MisePins.read("mise.toml")
      want = %w[github:NEXL-LTS/agent-apropos flutter go lefthook node npm:jscpd npm:playwright ruby].to_h { |tool| [tool, pins[tool]] }
      if want.values.any?(&:nil?)
        fail! "couldn't read the pinned versions (#{want.map { |tool, version| "#{tool}='#{version}'" }.join(' ')})"
      end

      go = output("go", "version", err: %i[child out])
      fail! "go is '#{go}', want go#{want['go']} (mise.toml)" unless go.split[2] == "go#{want['go']}"
      pass "go #{want['go']}"

      lefthook = output("lefthook", "version", err: %i[child out])
      fail! "lefthook is '#{lefthook}', want #{want['lefthook']} (mise.toml)" unless lefthook == want["lefthook"]
      pass "lefthook #{want['lefthook']}"

      apropos = want["github:NEXL-LTS/agent-apropos"]
      got = output("agent-apropos", "--version", err: %i[child out])
      fail! "agent-apropos is '#{got}', want agent-apropos #{apropos} (mise.toml)" unless got == "agent-apropos #{apropos}"
      pass "agent-apropos #{apropos}"

      node = output("node", "--version", err: %i[child out])
      fail! "node is '#{node}', want v#{want['node']}" unless node == "v#{want['node']}"
      pass "node #{want['node']}"

      # jscpd, for rake duplication, which finds it on the PATH mise exec
      # gives the rake link (there's no link of its own).
      jscpd = output("jscpd", "--version", err: %i[child out])
      fail! "jscpd is '#{jscpd}', want jscpd #{want['npm:jscpd']} (mise.toml)" unless jscpd == "jscpd #{want['npm:jscpd']}"
      pass "jscpd #{want['npm:jscpd']}"

      # The Ruby running this task (and every Rake task), and the one on PATH.
      fail! "rake runs on ruby #{RUBY_VERSION}, want #{want['ruby']} (mise.toml)" unless RUBY_VERSION == want["ruby"]
      ruby = output("ruby", "-e", "print RUBY_VERSION", err: %i[child out])
      fail! "ruby is '#{ruby}', want #{want['ruby']} (mise.toml)" unless ruby == want["ruby"]
      pass "ruby #{want['ruby']}"

      check_playwright(want["npm:playwright"])
      check_flutter(want["flutter"])

      # The root Go module vets and builds with the dependencies setup.sh
      # downloaded, without the network (GOPROXY=off), and its tools run.
      offline = { "GOPROXY" => "off" }
      unless system(offline, "go", "vet", "./...") && system(offline, "go", "vet", "-tags", "e2e", "./...") &&
             system(offline, "go", "build", "-o", File::NULL, "./cmd/humhive")
        fail! "the root Go module doesn't vet and build from the module cache (did setup.sh's go mod download run?)"
      end
      pass "the root Go module vets and builds offline"
      GO_TOOLS.each do |tool, *args|
        unless system(offline, "go", "tool", tool, *args, out: File::NULL)
          fail! "go tool #{tool} doesn't run from the module cache"
        end
      end
      pass "go tool gobco and go tool gqlgen run offline"

      # The packaging spike's Go server vets and builds (it has no dependencies).
      spike = "spikes/packaging"
      unless system("go", "vet", "./...", chdir: spike) && system("go", "build", "-o", File::NULL, ".", chdir: spike)
        fail! "spikes/packaging doesn't vet and build"
      end
      pass "spikes/packaging vets and builds"

      hook = ".git/hooks/pre-commit"
      fail! "lefthook's git hooks aren't installed" unless File.executable?(hook) && File.read(hook).include?("lefthook")
      pass "git hooks installed"
    end

    # Playwright from the overlay, as the spike scripts load it, and its Chromium.
    def check_playwright(want)
      got, status = Open3.capture2("node", "-p", "require('playwright/package.json').version")
      fail! "require('playwright') doesn't resolve" unless status.success?
      fail! "playwright is #{got.chomp}, want #{want}" unless got.chomp == want
      pass "playwright #{want}"

      # The zips baked into the image at build time, and the browsers installed
      # from them (setup.sh above; there is no network at start).
      fail! "the baked browser cache #{BROWSER_CACHE} has no zips" if Dir.glob("#{BROWSER_CACHE}/builds/**/*.zip").empty?
      pass "baked browser zips present"

      %w[chromium chromium_headless_shell ffmpeg].each do |browser|
        if Dir.glob(File.join(Dir.home, ".cache/ms-playwright/#{browser}-*")).empty?
          fail! "#{browser} isn't installed in ~/.cache/ms-playwright"
        end
      end
      pass "Chromium, headless shell and ffmpeg installed"

      fail! "Chromium doesn't launch headless" unless system("node", LAUNCH_CHROMIUM)
      pass "Chromium launches headless"

      # The end-to-end tests' own copy (e2e/package-lock.json), which setup.sh
      # installs, at the same version, so it uses the same browsers. An older
      # checkout has no end-to-end tests, and setup.sh skips them.
      unless self.class.e2e_suite?(Dir.pwd)
        skip "e2e's @playwright/test (no e2e/package-lock.json in this checkout)"
        return
      end
      e2e = output("node", "-p", "require('./e2e/node_modules/@playwright/test/package.json').version", err: File::NULL)
      fail! "e2e's @playwright/test is '#{e2e}', want #{want} (did setup.sh's npm ci in e2e/ run?)" unless e2e == want
      pass "e2e's @playwright/test #{want}"
    end

    # Flutter, where mise installs it, and the store page's packages
    # (frontend/pubspec.lock) from the pub cache setup.sh filled.
    def check_flutter(want)
      machine = Etc.uname[:machine]
      unless self.class.flutter_machine?(machine)
        skip "flutter (mise.toml installs it on linux/x64 only, not #{machine})"
        return
      end

      # The JSON object, without any notice Flutter prints before it.
      machine_json = output("flutter", "--version", "--machine", err: File::NULL)[/^\{.*\}/m]
      version = begin
        JSON.parse(machine_json.to_s)["frameworkVersion"]
      rescue JSON::ParserError
        nil
      end
      fail! "flutter is '#{version}', want #{want} (mise.toml)" unless version == want
      pass "flutter #{want}"

      unless system("flutter", "pub", "get", "--offline", "--enforce-lockfile", chdir: "frontend", out: File::NULL)
        fail! "frontend's packages don't resolve from the pub cache (did setup.sh's flutter pub get run?)"
      end
      pass "frontend's packages resolve offline"
    end

    def check_boundary
      section "sandbox boundary"
      unless in_sandbox?
        skip "SSH agent and network policy (not in a sandbox)"
        return
      end

      ssh_agent = ENV.fetch("SSH_AUTH_SOCK", "")
      fail! "an SSH agent is forwarded (SSH_AUTH_SOCK=#{ssh_agent})" unless ssh_agent.empty?
      pass "no SSH agent"

      # The proxy answers a blocked host with HTTP 403, which curl -f treats as
      # a failure, so a 403 and a refused connection both count as blocked.
      if system("curl", "-fsS", "--max-time", "15", "-o", File::NULL, "https://example.com/", err: File::NULL)
        fail! "example.com is reachable: is the host-wide policy deny-all? (sbx policy ls)"
      end
      pass "a host outside the allowlist is blocked"
    end

    # A command's standard output, without the trailing newline, or "" when the
    # command isn't found.
    def output(*command, **options)
      out, _status = Open3.capture2(*command, **options)
      out.chomp
    rescue SystemCallError
      ""
    end

    # The first executable called name on PATH, like `command -v`.
    def which(name)
      ENV.fetch("PATH", "").split(File::PATH_SEPARATOR).map { |dir| File.join(dir, name) }
         .find { |path| File.file?(path) && File.executable?(path) }
    end

    def in_sandbox? = ENV["IS_SANDBOX"] == "1"
    def section(title) = puts("# #{title}")
    def pass(message) = puts("ok - #{message}")
    def skip(message) = puts("skip - #{message}")
    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
