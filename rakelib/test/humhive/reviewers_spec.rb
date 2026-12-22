require_relative "../spec_helper"
require_relative "../../lib/humhive/reviewers"
require "stringio"

describe Humhive::Reviewers do
  # Each example path and every reviewer the repository's REVIEWOWNERS calls
  # for on it. Every pattern there must match at least one of these
  # (checked below), so a new rule comes with its example.
  REVIEWER_EXAMPLES = {
    # Nothing but code-reviewer: the fallback.
    "LICENSE" => %w[code],
    "REVIEWOWNERS" => %w[code security agent-experience],
    "ROADMAP.md" => %w[code documentation],
    "docs/vision.md" => %w[code documentation],
    "plans/first-workflow-skeleton.md" => %w[code documentation],
    "docs/conventions/workflows/.gitkeep" => %w[code security documentation agent-experience],
    "docs/conventions/cucumber_style.md" => %w[code security documentation agent-experience],
    "docs/threat-model.md" => %w[code security documentation],
    "docs/review-process.md" => %w[code security documentation agent-experience],
    "docs/ux.md" => %w[code ux documentation],
    "docs/adr/0022-family-join-the-owners-tailnet.md" => %w[code security documentation architecture],
    "docs/architecture.md" => %w[code documentation architecture],
    "docs/code-design.md" => %w[code documentation architecture],
    "README.md" => %w[code ux documentation],
    "AGENTS.md" => %w[code security documentation agent-experience],
    "CLAUDE.md" => %w[code security documentation agent-experience],
    ".claude/agents/code-reviewer.md" => %w[code security documentation skill-and-agent],
    ".claude/skills/drafting-plans/SKILL.md" => %w[code security documentation skill-and-agent],
    ".claude/skills/drafting-plans/reference/template.txt" => %w[code security skill-and-agent],
    "tools/skills/other/SKILL.md" => %w[code documentation skill-and-agent],
    ".claude/settings.json" => %w[code security dependency agent-experience],
    ".claude/hooks/session-start.sh" => %w[code security dependency agent-experience],
    ".claude/commands/review.md" => %w[code security documentation agent-experience],
    ".cursor/environment.json" => %w[code security dependency agent-experience],
    ".cursor/install.sh" => %w[code security dependency agent-experience],
    ".cursor/install-mise.sh" => %w[code security dependency agent-experience],
    ".github/workflows/ci.yml" => %w[code security dependency],
    "lefthook.yml" => %w[code security],
    ".sandbox/start.sh" => %w[code security],
    ".sandbox/README.md" => %w[code security documentation],
    ".sandbox/humhive/humhive.dockerfile" => %w[code security dependency],
    ".sandbox/humhive/playwright/browsers-amd64.sha256" => %w[code security dependency],
    "Rakefile" => %w[code security test],
    "rakelib/review.rake" => %w[code security test],
    "rakelib/lib/humhive/reviewers.rb" => %w[code security test],
    "rakelib/sandbox/launch_chromium.js" => %w[code security test],
    "go.mod" => %w[code security dependency],
    "go.sum" => %w[code security dependency],
    "mise.toml" => %w[code security dependency],
    "mise.lock" => %w[code security dependency],
    ".mise/locks/npm-jscpd/5.4.3/aube-lock.yaml" => %w[code security dependency],
    "e2e/package.json" => %w[code security dependency],
    "e2e/package-lock.json" => %w[code security dependency],
    "tools/remark/package.json" => %w[code security dependency],
    "e2e/tests/store-page.spec.ts" => %w[code security test],
    "testdata/malicious/exfiltrate.html" => %w[code security test quality],
    "features/apps.feature" => %w[code security test feature],
    "features/features_test.go" => %w[code security test feature],
    "schema.graphql" => %w[code security feature ux architecture],
    "internal/core/service.go" => %w[code security test feature architecture],
    "internal/core/service_test.go" => %w[code security test feature],
    "internal/gql/schema.resolvers.go" => %w[code security test feature architecture],
    "internal/gql/gqlgen.yml" => %w[code security feature architecture],
    "internal/gql/generated/generated.go" => %w[code security test feature],
    "frontend/pubspec.yaml" => %w[code security dependency],
    "frontend/pubspec.lock" => %w[code security dependency],
    "frontend/pubspec_overrides.yaml" => %w[code security dependency],
    "frontend/README.md" => %w[code documentation],
    "frontend/web/index.html" => %w[code security ui ux quality],
    "frontend/lib/src/store_page.dart" => %w[code security test ui ux architecture],
    "frontend/lib/graphql/apps.graphql.dart" => %w[code security test ui ux],
    "frontend/test/store_page_test.dart" => %w[code security test ui ux],
    "internal/storepage/storepage.go" => %w[code security test ui ux architecture quality],
    "internal/storepage/dist/placeholder.txt" => %w[code security ui ux],
    "internal/web/page.go" => %w[code security test ui ux architecture quality],
    "internal/web/web_test.go" => %w[code security test ui ux quality],
    "internal/cli/cli.go" => %w[code security test ux architecture],
    "internal/install/install.go" => %w[code security test ux architecture],
    "internal/install/skill/SKILL.md" => %w[code security ux documentation agent-experience skill-and-agent],
    "cmd/humhive/main.go" => %w[code security test ux architecture quality],
    "cmd/humhive/main_test.go" => %w[code security test ux quality],
    "internal/tailnet/tailnet.go" => %w[code security test architecture quality],
    "quality/headers.feature" => %w[code security test quality],
    "quality/quality_test.go" => %w[code security test quality],
    "quality/README.md" => %w[code documentation],
    "internal/mcpserver/server.go" => %w[code security test architecture agent-experience],
    "internal/mcpserver/server_test.go" => %w[code security test agent-experience],
    "internal/sqlite/store.go" => %w[code security test architecture],
    "internal/fake/fake.go" => %w[code security test architecture]
  }.freeze

  def names(short) = short.map { |name| "#{name}-reviewer" }

  # The repository's own rules.
  ROOT = File.expand_path("../../..", __dir__)
  OWNERS = Humhive::ReviewOwners.load(ROOT)
  OWNERS_TEXT = File.read(File.join(ROOT, "REVIEWOWNERS"), encoding: Encoding::UTF_8)

  # A fake git (FakeGit): diff answers changed, ls-files untracked, and the
  # base's REVIEWOWNERS is base_rules (none when nil), the repository's own
  # unless a spec says otherwise.
  class ReviewersFakeGit < FakeGit
    attr_accessor :changed, :untracked, :base_rules

    def initialize
      super
      @changed = []
      @untracked = []
      @base_rules = OWNERS_TEXT
    end

    def outputs = { "diff" => FakeGit.nul(changed), "ls-files" => FakeGit.nul(untracked),
                    "ls-tree" => base_rules ? "REVIEWOWNERS\n" : "", "show" => base_rules.to_s }
  end

  let(:git) { ReviewersFakeGit.new }
  let(:out) { StringIO.new }

  def reviewers(base: nil, owners: OWNERS) = Humhive::Reviewers.new(root: dir, base: base, out: out,
                                                                    open3: git.open3, owners: owners)

  describe "REVIEWOWNERS" do
    it "calls for the reviewers each path's rules name" do
      REVIEWER_EXAMPLES.each do |path, want|
        _(OWNERS.required([path]).keys.sort).must_equal names(want).sort, path
      end
    end

    it "has an example path for every pattern" do
      OWNERS.lines.map(&:pattern).uniq.each do |pattern|
        _(REVIEWER_EXAMPLES.keys.any? { |path| Humhive::ReviewOwners.match?(pattern, path) }).must_equal true, pattern
      end
    end

    it "lists every reviewer, each once, in the file's order" do
      _(OWNERS.reviewers).must_equal names(%w[code security test feature quality ui ux documentation
                                             dependency architecture agent-experience skill-and-agent])
      _(OWNERS.required(REVIEWER_EXAMPLES.keys).keys).must_equal OWNERS.reviewers
    end

    it "gives each reviewer the paths its lines without a reason matched, sorted, once, and its reasons" do
      paths = %w[internal/mcpserver/server.go README.md AGENTS.md README.md]
      need = ->(reasons, paths) { Humhive::ReviewOwners::Need.new(reasons, paths) }

      _(OWNERS.required(paths)).must_equal(
        "code-reviewer" => need.(["every change"], []),
        "security-reviewer" => need.(["code, configuration or tooling changed"], %w[AGENTS.md]),
        "test-reviewer" => need.([], %w[internal/mcpserver/server.go]),
        "ux-reviewer" => need.([], %w[README.md]),
        "documentation-reviewer" => need.([], %w[AGENTS.md README.md]),
        "architecture-reviewer" => need.([], %w[internal/mcpserver/server.go]),
        "agent-experience-reviewer" => need.([], %w[AGENTS.md internal/mcpserver/server.go])
      )
    end

    it "calls for security-reviewer by its path lines only when no code changed" do
      _(OWNERS.required(%w[docs/adr/0001-x.md README.md])["security-reviewer"])
        .must_equal Humhive::ReviewOwners::Need.new([], %w[docs/adr/0001-x.md])
    end

    it "calls for nothing without paths" do
      _(OWNERS.required([])).must_equal({})
    end
  end

  describe "run" do
    it "lists each required reviewer with its catch-all reasons and the paths its other rules matched" do
      git.changed = %w[schema.graphql docs/threat-model.md]
      git.untracked = %w[docs/ux.md]

      reviewers.run

      _(out.string).must_equal <<~OUT
        6 reviewers for the 3 files changed since bbbbbbbbbbbb, the merge-base of origin/main and HEAD:

        code-reviewer (every change)

        security-reviewer (code, configuration or tooling changed)
          docs/threat-model.md

        feature-reviewer
          schema.graphql

        ux-reviewer
          docs/ux.md
          schema.graphql

        documentation-reviewer
          docs/threat-model.md
          docs/ux.md

        architecture-reviewer
          schema.graphql
      OUT
    end

    it "counts one reviewer and one file, and a path both changed and untracked once" do
      git.changed = %w[LICENSE]
      git.untracked = %w[LICENSE]

      reviewers.run

      _(out.string).must_equal "1 reviewer for the 1 file changed since bbbbbbbbbbbb, the merge-base of " \
                               "origin/main and HEAD:\n\ncode-reviewer (every change)\n"
    end

    it "says so when nothing changed" do
      reviewers.run

      _(out.string).must_equal "No changes since bbbbbbbbbbbb, the merge-base of origin/main and HEAD, so no reviewers.\n"
    end

    it "asks git for the paths changed since the base, renames split, and the untracked ones" do
      reviewers.run

      commands = git.commands
      _(commands).must_include ["git", "diff", "--name-only", "--no-renames", "-z", "b" * 40, "--"]
      _(commands).must_include %w[git ls-files --others --exclude-standard -z]
    end

    it "runs every command in the repository, with no input" do
      reviewers.run

      _(git.open3.calls.map { |c| [c.method, c.env, c.options] }.uniq).must_equal [
        [:capture3, nil, { chdir: dir, stdin_data: "" }]
      ]
    end

    it "asks git for the base's REVIEWOWNERS" do
      git.changed = %w[LICENSE]
      reviewers.run

      _(git.commands).must_include ["git", "ls-tree", "--name-only", "b" * 40, "--", "REVIEWOWNERS"]
      _(git.commands).must_include ["git", "show", "#{'b' * 40}:REVIEWOWNERS"]
    end

    it "keeps git's stderr out of the paths" do
      git.changed = %w[LICENSE]
      git.git_stderr = "warning: AGENTS.md\0"

      _(reviewers.changed_paths("b" * 40)).must_equal %w[LICENSE]
    end

    it "fails when a git command fails, with its stdout and stderr" do
      git.failing << "diff"

      error = _ { reviewers.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: git diff --name-only --no-renames -z #{'b' * 40} -- failed:\n" \
                                  "diff out\ndiff broke\n"
    end

    it "fails when git can't start, saying why" do
      git.open3.on("git", "merge-base") { raise Errno::ENOENT, "git" }

      error = _ { reviewers.run }.must_raise Humhive::Error
      _(error.message).must_include "No such file or directory - git"
    end
  end

  describe "the base's REVIEWOWNERS" do
    # Rules for the change, parsed from text and checked against the
    # repository's reviewer definitions.
    def changed_owners(text) = Humhive::ReviewOwners.parse(text, known: OWNERS.reviewers)

    def run_on(*paths, owners:)
      git.changed = paths
      reviewers(owners: owners).run
      out.string
    end

    it "still calls for a reviewer the change takes off with a `!` line" do
      owners = changed_owners("#{OWNERS_TEXT}!REVIEWOWNERS  security-reviewer  agent-experience-reviewer\n")
      _(owners.required(%w[REVIEWOWNERS]).keys).must_equal %w[code-reviewer]

      _(run_on("REVIEWOWNERS", owners: owners)).must_equal <<~OUT
        3 reviewers for the 1 file changed since bbbbbbbbbbbb, the merge-base of origin/main and HEAD:

        code-reviewer (every change)

        security-reviewer (code, configuration or tooling changed)

        agent-experience-reviewer
          REVIEWOWNERS
      OUT
    end

    it "calls for a reviewer the change adds, merging the reasons and paths both call for" do
      owners = changed_owners("#{OWNERS_TEXT}LICENSE  test-reviewer\n" \
                              "**/*  agent-experience-reviewer  # agents may read anything\n")

      _(run_on("LICENSE", "AGENTS.md", owners: owners)).must_equal <<~OUT
        5 reviewers for the 2 files changed since bbbbbbbbbbbb, the merge-base of origin/main and HEAD:

        code-reviewer (every change)

        security-reviewer
          AGENTS.md

        test-reviewer
          LICENSE

        documentation-reviewer
          AGENTS.md

        agent-experience-reviewer (agents may read anything)
          AGENTS.md
      OUT
    end

    it "takes the base's reviewers even when the change deletes their definitions" do
      git.base_rules = "**/*  code-reviewer  # every change\n**/*  retired-reviewer\n"

      _(run_on("LICENSE", owners: OWNERS)).must_include "retired-reviewer\n  LICENSE\n"
    end

    it "applies the change's rules alone, with a note, when the base has no REVIEWOWNERS" do
      git.base_rules = nil

      _(run_on("LICENSE", owners: OWNERS)).must_equal <<~OUT
        Note: bbbbbbbbbbbb has no REVIEWOWNERS, so only this change's rules apply.

        1 reviewer for the 1 file changed since bbbbbbbbbbbb, the merge-base of origin/main and HEAD:

        code-reviewer (every change)
      OUT
      _(git.commands.map { |c| c[1] }).wont_include "show"
    end

    it "applies the change's rules alone, with a note saying why, when the base's doesn't parse" do
      git.base_rules = "**/*  code-reviewer  # every change\n*.md\n"

      _(run_on("LICENSE", owners: OWNERS)).must_equal <<~OUT
        Note: bbbbbbbbbbbb's REVIEWOWNERS doesn't parse (REVIEWOWNERS line 2: no reviewers: *.md), so only this change's rules apply.

        1 reviewer for the 1 file changed since bbbbbbbbbbbb, the merge-base of origin/main and HEAD:

        code-reviewer (every change)
      OUT
    end

    it "fails when git can't read the base's REVIEWOWNERS" do
      git.failing << "show"

      error = _ { run_on("LICENSE", owners: OWNERS) }.must_raise Humhive::Error
      _(error.message).must_include "FAIL: git show #{'b' * 40}:REVIEWOWNERS failed"
    end
  end

  describe "resolve_base" do
    it "is the merge-base of HEAD and origin/main by default" do
      _(reviewers.resolve_base).must_equal ["b" * 40, "bbbbbbbbbbbb, the merge-base of origin/main and HEAD"]
      _(git.commands).must_include %w[git merge-base origin/main HEAD]
    end

    it "falls back to main without origin/main" do
      git.commits = { "main" => "a" * 40 }

      _(reviewers.resolve_base.last).must_include "the merge-base of main and HEAD"
    end

    it "fails without origin/main or main" do
      git.commits = {}

      error = _ { reviewers.resolve_base }.must_raise Humhive::Error
      _(error.message).must_include "no origin/main or main to compare with; give a base: " \
                                    "rake \"review:reviewers[<commit>]\" or REVIEW_BASE=<commit>"
    end

    it "uses the base given, ignoring blank ones" do
      git.commits["1234abc"] = "1" * 40

      _(reviewers(base: " 1234abc\n").resolve_base.last).must_include "the merge-base of 1234abc and HEAD"
      _(git.commands).must_include %w[git merge-base 1234abc HEAD]
      _(reviewers(base: "").resolve_base.last).must_include "the merge-base of origin/main and HEAD"
    end

    it "fails for a base that isn't a commit here" do
      error = _ { reviewers(base: "deadbeef").resolve_base }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: deadbeef isn't a commit in this clone " \
                                  "(fetch it first, or give a commit `git log` shows)"
    end
  end

  describe "with real git" do
    def git_in_dir(*args) = system("git", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", *args,
                                   out: File::NULL, err: File::NULL) || raise("git #{args.join(' ')} failed")

    it "finds committed, staged, unstaged, deleted, renamed and untracked paths, not ignored ones" do
      git_in_dir("init", "-q", "-b", "main")
      write("LICENSE", "l\n")
      write("go.mod", "module x\n")
      write("docs/old.md", "old\n")
      write("README.md", "r\n")
      write("AGENTS.md", "a\n")
      git_in_dir("add", ".")
      git_in_dir("commit", "-q", "-m", "base")
      git_in_dir("checkout", "-q", "-b", "topic")
      write("README.md", "r2\n")
      git_in_dir("commit", "-q", "-am", "committed")
      git_in_dir("mv", "docs/old.md", "docs/new.md")
      write("go.mod", "module y\n")
      git_in_dir("add", "go.mod")
      write("AGENTS.md", "a2\n")
      File.delete(File.join(dir, "LICENSE"))
      write("café notes.txt", "n\n")
      write(".gitignore", "ignored.txt\n")
      write("ignored.txt", "i\n")
      found = Humhive::Reviewers.new(root: dir, out: out)

      base, = found.resolve_base
      _(found.changed_paths(base)).must_equal [".gitignore", "AGENTS.md", "LICENSE", "README.md", "café notes.txt",
                                               "docs/new.md", "docs/old.md", "go.mod"]
    end
  end
end
