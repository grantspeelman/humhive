require_relative "../spec_helper"
require_relative "../../lib/humhive/skill_eval"
require "json"
require "stringio"

describe Humhive::SkillEval do
  # A store that records what's done with it, and can fail to start.
  class FakeStore
    attr_reader :binary, :home, :events

    def initialize(binary:, home:, events:, fail_start: false)
      @binary = binary
      @home = home
      @events = events
      @fail_start = fail_start
    end

    def url = "http://localhost:4747"
    def page = "https://127.0.0.1:4848/"

    def start
      events << [:start, binary, home]
      raise Humhive::Error, "FAIL: the store didn't start" if @fail_start
    end

    def stop = events << [:stop]
  end

  let(:out) { StringIO.new }
  let(:events) { [] }
  let(:fail_start) { false }
  # What promptfoo writes; it passes with the skill by default.
  let(:results) { results_json([["haiku/skill", true], ["haiku/baseline", false]]) }
  # What promptfoo's environment looked like as it ran: the skill arm's
  # SKILL.md, and whether the store had started.
  let(:seen) { {} }
  let(:open3) do
    FakeOpen3.new
      .on("npm", "ci") do
        installed("0.127.0", "0.3.337")
        "added 500 packages\n"
      end
      .on("npx", "--no-install", "promptfoo") do |call|
        home = call.env["HUMHIVE_EVAL_CLAUDE_HOME"]
        seen[:skill] = File.read(File.join(home, "skill/skills/humhive/SKILL.md"))
        seen[:baseline] = Dir.children(File.join(home, "baseline"))
        seen[:events] = events.dup
        write("evals/skill/results/results.json", results) if results
        "promptfoo ran\n"
      end
  end
  # A PATH with the sandbox's commands on it (bin_dir).
  let(:env) do
    { "ANTHROPIC_API_KEY" => "sk-test", "PATH" => bin_dir, "HOME" => "/home/me", "MISE_DATA_DIR" => "/mise",
      "AWS_SECRET_ACCESS_KEY" => "secret", "GITHUB_TOKEN" => "token" }
  end
  let(:bin_dir) { File.join(dir, "path-bin") }

  # Puts executables with these names in bin_dir.
  def on_path(*names)
    names.each { |name| File.chmod(0o755, write("path-bin/#{name}", "#!/bin/sh\n")) }
  end

  # What SkillEval makes its store with: FakeStores recording into events.
  def stores
    recorded = events
    failing = fail_start
    Object.new.tap do |factory|
      factory.define_singleton_method(:new) do |binary:, home:|
        FakeStore.new(binary: binary, home: home, events: recorded, fail_start: failing)
      end
    end
  end

  def eval_with(models: [], env: self.env, platform: "x86_64-linux")
    Humhive::SkillEval.new(root: dir, models: models, env: env, out: out, open3: open3, store_class: stores,
                           platform: platform)
  end

  def installed(promptfoo, sdk)
    write("evals/skill/node_modules/promptfoo/package.json", JSON.generate("version" => promptfoo))
    write("evals/skill/node_modules/@anthropic-ai/claude-agent-sdk/package.json", JSON.generate("version" => sdk))
  end

  # promptfoo's results JSON with a run per [arm, passed] pair.
  def results_json(runs)
    JSON.generate("results" => { "results" => runs.map do |arm, passed|
      { "provider" => { "id" => "anthropic:claude-agent-sdk", "label" => arm }, "success" => passed, "cost" => 0.1,
        "testCase" => { "description" => "builds a new app" },
        "gradingResult" => { "componentResults" => [
          { "pass" => passed, "reason" => passed ? "ok" : "no skill", "assertion" => { "type" => "skill-used", "value" => "humhive" } }
        ] } }
    end })
  end

  before do
    write("evals/skill/package.json", JSON.generate("devDependencies" => {
                                                      "@anthropic-ai/claude-agent-sdk" => "0.3.337", "promptfoo" => "0.127.0"
                                                    }))
    write("internal/install/skill/SKILL.md", "---\nname: humhive\n---\n")
    on_path("bwrap", "socat")
  end

  it "installs the packages, builds the e2e binary, starts a store and runs promptfoo with haiku against it" do
    eval_with.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:capture2e, %w[npm ci --ignore-scripts --no-audit --no-fund], { chdir: File.join(dir, "evals/skill") }],
      [:capture2e, %w[go build -tags e2e -o bin/humhive-e2e ./cmd/humhive], { chdir: dir }],
      [:popen2e, ["npx", "--no-install", "promptfoo", "eval", "-c", "promptfooconfig.yaml", "--filter-providers", "^(haiku)/",
                  "-j", "1", "--no-cache", "--no-write", "--no-share", "--no-table", "--no-progress-bar",
                  "-o", "results/results.json", "results/results.html"],
       { chdir: File.join(dir, "evals/skill"), unsetenv_others: true }]
    ]
    promptfoo = open3.calls.last.env
    _(promptfoo["HUMHIVE_EVAL_BIN"]).must_equal File.join(dir, "bin/humhive-e2e")
    _(promptfoo["HUMHIVE_EVAL_STORE"]).must_equal "http://localhost:4747"
    _(promptfoo.values_at("PROMPTFOO_DISABLE_TELEMETRY", "PROMPTFOO_DISABLE_UPDATE", "PROMPTFOO_FAILED_TEST_EXIT_CODE",
                          "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC")).must_equal %w[1 1 0 1]
    # Only what it needs of the environment: the rest is unset
    # (unsetenv_others, above).
    _(promptfoo.keys.sort).must_equal %w[ANTHROPIC_API_KEY CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC HOME
                                         HUMHIVE_EVAL_BIN HUMHIVE_EVAL_CLAUDE_HOME HUMHIVE_EVAL_STORE MISE_DATA_DIR PATH
                                         PROMPTFOO_CONFIG_DIR PROMPTFOO_DISABLE_TELEMETRY PROMPTFOO_DISABLE_UPDATE
                                         PROMPTFOO_FAILED_TEST_EXIT_CODE]
    _(promptfoo.values_at("ANTHROPIC_API_KEY", "PATH", "HOME")).must_equal ["sk-test", bin_dir, "/home/me"]
    _(promptfoo["PROMPTFOO_CONFIG_DIR"]).must_match(/humhive-skill-eval/)
    # The skill arm gets the shipped SKILL.md, the baseline nothing.
    _(seen[:skill]).must_equal "---\nname: humhive\n---\n"
    _(seen[:baseline]).must_equal []
    # The store ran in the temporary directory while promptfoo did, and was
    # stopped after; the directory is gone.
    start = events.first
    _(start[1]).must_equal File.join(dir, "bin/humhive-e2e")
    _(seen[:events]).must_equal [start]
    _(events.last).must_equal [:stop]
    _(File.exist?(start[2])).must_equal false
    _(File.exist?(promptfoo["HUMHIVE_EVAL_CLAUDE_HOME"])).must_equal false
    _(out.string).must_include "haiku/skill     tests 1/1  checks 1/1  cost $0.10\n"
    _(out.string).must_include "haiku/baseline  tests 0/1  checks 0/1  cost $0.10\n"
    _(out.string).must_include "promptfoo ran\n"
    _(out.string).must_match(/skill:eval: passed\n\z/)
  end

  it "runs every model for all" do
    eval_with(models: ["all"]).run

    _(open3.commands.last).must_include "^(haiku|sonnet|opus)/"
  end

  it "runs the models it's given, in the suite's order" do
    eval_with(models: %w[opus sonnet]).run

    _(open3.commands.last).must_include "^(sonnet|opus)/"
  end

  it "fails on a model it doesn't know, before running anything" do
    error = _ { eval_with(models: %w[haiku gpt]).run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: unknown model(s) gpt: name some of haiku, sonnet, opus, or all"
    _(open3.calls).must_be_empty
  end

  it "fails without ANTHROPIC_API_KEY, before running anything" do
    [{}, { "ANTHROPIC_API_KEY" => " " }].each do |env|
      error = _ { eval_with(env: env).run }.must_raise Humhive::Error
      _(error.message).must_include "ANTHROPIC_API_KEY isn't set"
      _(error.message).must_include "cost money"
    end
    _(open3.calls).must_be_empty
    _(events).must_be_empty
  end

  it "doesn't reinstall the pinned packages" do
    installed("0.127.0", "0.3.337")

    eval_with.run

    _(open3.commands.map(&:first)).must_equal %w[go npx]
  end

  it "reinstalls when a package is at another version" do
    installed("0.127.0", "0.3.300")

    eval_with.run

    _(open3.commands.first.first(2)).must_equal %w[npm ci]
  end

  describe "with a lockfile" do
    # A lockfile locking promptfoo and two other packages, one optional.
    def lock(promptfoo: "0.127.0", optional: "1.0.0")
      write("evals/skill/package-lock.json", JSON.generate("packages" => {
                                                             "" => { "name" => "humhive-skill-evals" },
                                                             "node_modules/promptfoo" => { "version" => promptfoo },
                                                             "node_modules/js-yaml" => { "version" => "4.1.0" },
                                                             "node_modules/sdk-darwin" => { "version" => optional, "optional" => true }
                                                           }))
    end

    # npm's record of what it installed.
    def record(packages)
      write("evals/skill/node_modules/.package-lock.json",
            JSON.generate("packages" => packages.transform_values { |version| { "version" => version } }))
    end

    before do
      installed("0.127.0", "0.3.337")
      lock
    end

    it "doesn't reinstall when what's installed is what's locked, other platforms' optional packages aside" do
      record("node_modules/promptfoo" => "0.127.0", "node_modules/js-yaml" => "4.1.0")

      eval_with.run

      _(open3.commands.map(&:first)).must_equal %w[go npx]
    end

    it "reinstalls when the lockfile changed a package that isn't pinned" do
      record("node_modules/promptfoo" => "0.127.0", "node_modules/js-yaml" => "4.0.0")

      eval_with.run

      _(open3.commands.first.first(2)).must_equal %w[npm ci]
    end

    it "reinstalls when an installed optional package isn't at its locked version" do
      record("node_modules/promptfoo" => "0.127.0", "node_modules/js-yaml" => "4.1.0", "node_modules/sdk-darwin" => "0.9.0")

      eval_with.run

      _(open3.commands.first.first(2)).must_equal %w[npm ci]
    end

    it "reinstalls when npm's record is missing or unreadable" do
      eval_with.run
      _(open3.commands.first.first(2)).must_equal %w[npm ci]

      write("evals/skill/node_modules/.package-lock.json", "{")
      open3.calls.clear
      eval_with.run
      _(open3.commands.first.first(2)).must_equal %w[npm ci]
    end
  end

  it "fails when package.json doesn't pin a package exactly" do
    write("evals/skill/package.json", JSON.generate("devDependencies" => { "promptfoo" => "^0.127.0" }))

    error = _ { eval_with.run }.must_raise Humhive::Error
    _(error.message).must_equal 'FAIL: evals/skill/package.json must pin promptfoo at an exact version, not "^0.127.0"'
  end

  it "fails when a run with the skill fails, listing why, but not for the baseline's" do
    open3.on("npx", "--no-install", "promptfoo") do
      write("evals/skill/results/results.json", results_json([["haiku/skill", false], ["haiku/baseline", false]]))
      ""
    end

    error = _ { eval_with.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: a run with the skill failed a check (above; details in " \
                                "evals/skill/results/results.html)"
    _(out.string).must_include "Failed with the skill:\n  haiku/skill: builds a new app\n    skill-used humhive: no skill\n"
    _(out.string).wont_include "haiku/baseline: builds"
    _(events.last).must_equal [:stop]
  end

  it "stops the store and fails when promptfoo fails" do
    open3.on("npx", "--no-install", "promptfoo", output: "Error: bad config\n", status: 1)

    error = _ { eval_with.run }.must_raise Humhive::Error
    _(error.message).must_match(/\AFAIL: npx --no-install promptfoo eval .* failed\z/)
    _(out.string).must_include "Error: bad config\n"
    _(events.last).must_equal [:stop]
  end

  it "fails when promptfoo writes no results" do
    open3.on("npx", "--no-install", "promptfoo", output: "")

    error = _ { eval_with.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: promptfoo wrote no results (evals/skill/results/results.json)"
  end

  it "removes the last run's results before running, so they can't pass for this run's" do
    write("evals/skill/results/results.json", results_json([["haiku/skill", true]]))
    open3.on("npx", "--no-install", "promptfoo", output: "")

    error = _ { eval_with.run }.must_raise Humhive::Error
    _(error.message).must_include "promptfoo wrote no results"
  end

  describe "checking for what the sandbox needs" do
    it "stops on Linux when bwrap or socat isn't on PATH, before installing or building anything" do
      FileUtils.rm(File.join(bin_dir, "socat"))

      error = _ { eval_with.run }.must_raise Humhive::Error
      _(error.message).must_include "needs socat on Linux"
      _(error.message).must_include "sudo apt install bubblewrap socat"
      _(open3.calls).must_be_empty
    end

    it "names both when neither is there, and doesn't count a file that isn't executable" do
      FileUtils.rm(File.join(bin_dir, "bwrap"))
      File.chmod(0o644, File.join(bin_dir, "socat"))

      error = _ { eval_with.run }.must_raise Humhive::Error
      _(error.message).must_include "needs bwrap and socat on Linux"
    end

    it "doesn't look for them elsewhere, as macOS's sandbox comes with the system" do
      FileUtils.rm_r(bin_dir)

      eval_with(platform: "arm64-darwin24").run

      _(out.string).must_include "skill:eval: passed"
    end
  end

  describe "when the store doesn't start" do
    let(:fail_start) { true }

    it "fails without running promptfoo, and still stops it" do
      error = _ { eval_with.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: the store didn't start"
      _(open3.commands.map(&:first)).wont_include "npx"
      _(events.last).must_equal [:stop]
    end
  end
end
