# The work behind `rake skill:eval` (rakelib/skill.rake): the evals of the
# skill `humhive install` adds to Claude Code (internal/install/skill/
# SKILL.md), in evals/skill/, run with promptfoo's Claude Agent SDK
# provider. They call the Anthropic API with your ANTHROPIC_API_KEY, so they
# cost money, and only run when asked, never in CI.
#
# It:
#   1. stops unless ANTHROPIC_API_KEY is set, checks the models asked for
#      (haiku when none are; `all` for haiku, sonnet and opus), and, on
#      Linux, that what Claude Code's sandbox needs is installed (SANDBOX);
#   2. installs evals/skill's packages (npm ci) when the pinned versions,
#      or the rest of the lockfile, aren't what's installed. The tree is
#      large: promptfoo's many optional providers' packages come with it, and
#      --omit=optional can't trim them, as the Agent SDK's Claude Code binary
#      for each platform is an optional package too;
#   3. builds bin/humhive-e2e (the e2e build, as rake e2e does);
#   4. makes a Claude config directory for each arm in a new temporary
#      directory: the skill arm's with skills/humhive/SKILL.md copied from
#      internal/install/skill/, the baseline's empty;
#   5. starts a throwaway store (LocalStore) for `humhive mcp` to call;
#   6. runs promptfoo on evals/skill/promptfooconfig.yaml, one test at a
#      time (the tests share the store), for the models asked for, writing
#      the results to evals/skill/results/. It starts promptfoo with only
#      the environment it needs (PASS_ENV and its own variables), as the
#      agent under test inherits it;
#   7. stops the store and removes the temporary directory, whatever
#      happened;
#   8. prints each arm's pass rates (SkillEvalReport), and fails when a run
#      with the skill failed a check. The baseline's failures don't count.

require "fileutils"
require "json"
require "open3"
require "tmpdir"
require_relative "commands"
require_relative "error"
require_relative "local_store"
require_relative "skill_eval_report"

module Humhive
  class SkillEval
    include Commands

    MODELS = %w[haiku sonnet opus].freeze
    DEFAULT_MODELS = %w[haiku].freeze
    DIR = "evals/skill"
    PACKAGES = %w[promptfoo @anthropic-ai/claude-agent-sdk].freeze
    SKILL = "internal/install/skill/SKILL.md"
    RESULTS = "results/results.json"
    REPORT = "results/results.html"
    LABEL = "skill:eval"
    # What Claude Code's sandbox (in promptfooconfig.yaml) needs on Linux;
    # macOS's comes with the system.
    SANDBOX = %w[bwrap socat].freeze
    # The variables of your environment promptfoo, and the agent it runs,
    # get (with MISE_* for mise's shims); every other one is left out.
    PASS_ENV = %w[PATH HOME USER LOGNAME LANG LC_ALL TERM TMPDIR ANTHROPIC_API_KEY ANTHROPIC_BASE_URL
                  HTTPS_PROXY HTTP_PROXY NO_PROXY https_proxy http_proxy no_proxy
                  NODE_EXTRA_CA_CERTS SSL_CERT_FILE].freeze

    # root is the repository. models are the models to run (haiku when
    # empty; "all" for every one). env is where ANTHROPIC_API_KEY, PATH (to
    # look for SANDBOX's commands in) and PASS_ENV are read; platform is
    # RUBY_PLATFORM's kind of name. Commands run through open3, and the store
    # is a store_class (LocalStore, or a fake in the specs); promptfoo's
    # output goes to out as it arrives.
    def initialize(root:, models: [], env: ENV, out: $stdout, open3: Open3, store_class: LocalStore,
                   platform: RUBY_PLATFORM)
      @root = root
      @platform = platform
      @models = models
      @env = env
      @out = out
      @open3 = open3
      @store_class = store_class
    end

    def run
      if @env["ANTHROPIC_API_KEY"].to_s.strip.empty?
        fail! "ANTHROPIC_API_KEY isn't set. The skill evals call the Anthropic API with your key, and cost money: " \
              "set it, then run rake skill:eval again"
      end
      models = selected_models
      check_sandbox
      npm_ci(DIR, pinned_packages, LABEL)
      build_e2e(LABEL)
      @out.puts "#{LABEL}: running the evals with #{models.join(', ')}; they call the Anthropic API and cost money"
      report = Dir.mktmpdir("humhive-skill-eval") { |tmp| evaluate(models, tmp) }
      report.lines.each { |line| @out.puts line }
      @out.puts "#{LABEL}: results in #{File.join(DIR, REPORT)} (and #{File.join(DIR, RESULTS)})"
      fail! "a run with the skill failed a check (above; details in #{File.join(DIR, REPORT)})" unless report.passed?
      @out.puts "#{LABEL}: passed"
    end

    # The models to run: haiku when none are named, every one for "all".
    def selected_models
      return DEFAULT_MODELS if @models.empty?
      return MODELS if @models == ["all"]

      unknown = @models - MODELS
      fail! "unknown model(s) #{unknown.join(', ')}: name some of #{MODELS.join(', ')}, or all" unless unknown.empty?
      MODELS & @models
    end

    # Stops, on Linux, when a command Claude Code's sandbox needs isn't on
    # PATH: every run would fail without it.
    def check_sandbox
      return unless @platform.include?("linux")

      missing = SANDBOX.reject { |name| on_path?(name) }
      return if missing.empty?

      fail! "Claude Code's sandbox, which the evals run Claude's shell commands in, needs #{missing.join(' and ')} " \
            "on Linux: install them (`sudo apt install bubblewrap socat` on Debian or Ubuntu), then run " \
            "rake skill:eval again"
    end

    # The versions evals/skill/package.json pins its packages at, exactly.
    def pinned_packages
      pins = JSON.parse(File.read(path(DIR, "package.json"))).fetch("devDependencies", {})
      PACKAGES.to_h do |name|
        version = pins[name]
        unless version.to_s.match?(/\A\d+\.\d+\.\d+\z/)
          fail! "#{DIR}/package.json must pin #{name} at an exact version, not #{version.inspect}"
        end
        [name, version]
      end
    end

    private

    def on_path?(name)
      @env["PATH"].to_s.split(File::PATH_SEPARATOR).any? do |dir|
        file = File.join(dir, name)
        File.file?(file) && File.executable?(file)
      end
    end

    def evaluate(models, tmp)
      claude = claude_homes(File.join(tmp, "claude"))
      store = @store_class.new(binary: path(E2E_BINARY), home: File.join(tmp, "store"))
      results = path(DIR, RESULTS)
      FileUtils.rm_f([results, path(DIR, REPORT)])
      FileUtils.mkdir_p(File.dirname(results))
      begin
        store.start
        @out.puts "#{LABEL}: a throwaway store is at #{store.url} (its store page at #{store.page})"
        env = promptfoo_env(store.url, claude, File.join(tmp, "promptfoo"))
        command!(env, *promptfoo_command(models), chdir: path(DIR), capture: false, unsetenv_others: true)
      ensure
        store.stop
      end
      fail! "promptfoo wrote no results (#{File.join(DIR, RESULTS)})" unless File.file?(results)
      SkillEvalReport.parse(File.read(results))
    end

    # Makes dir/skill, a Claude config directory with the skill where
    # `humhive install` puts it, and dir/baseline, one without; returns dir.
    def claude_homes(dir)
      skill = File.join(dir, "skill", "skills", "humhive")
      FileUtils.mkdir_p([skill, File.join(dir, "baseline")])
      FileUtils.cp(path(SKILL), File.join(skill, "SKILL.md"))
      dir
    end

    # promptfoo's whole environment: PASS_ENV and MISE_* from yours, and its
    # own settings.
    def promptfoo_env(store, claude, state)
      passed = @env.to_h.select { |name, _| PASS_ENV.include?(name) || name.start_with?("MISE_") }
      passed.merge(
        "HUMHIVE_EVAL_BIN" => path(E2E_BINARY),
        "HUMHIVE_EVAL_STORE" => store,
        "HUMHIVE_EVAL_CLAUDE_HOME" => claude,
        # Claude Code sends no telemetry or other traffic it can do without.
        "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC" => "1",
        # promptfoo's own files, out of your home directory.
        "PROMPTFOO_CONFIG_DIR" => state,
        "PROMPTFOO_DISABLE_TELEMETRY" => "1",
        "PROMPTFOO_DISABLE_UPDATE" => "1",
        # Failed checks are for the report to judge (the baseline's are
        # expected), so promptfoo only fails when it can't run.
        "PROMPTFOO_FAILED_TEST_EXIT_CODE" => "0"
      )
    end

    def promptfoo_command(models)
      ["npx", "--no-install", "promptfoo", "eval", "-c", "promptfooconfig.yaml",
       "--filter-providers", "^(#{models.join('|')})/",
       "-j", "1", "--no-cache", "--no-write", "--no-share", "--no-table", "--no-progress-bar",
       "-o", RESULTS, REPORT]
    end
  end
end
