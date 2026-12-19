require_relative "../spec_helper"
require_relative "../../lib/humhive/review_owners"
require "fileutils"
require "tmpdir"

describe Humhive::ReviewOwners do
  KNOWN = %w[code-reviewer security-reviewer test-reviewer].freeze
  BASE = "**/*  code-reviewer  # every change\n"

  def parse(text) = Humhive::ReviewOwners.parse(BASE + text, known: KNOWN)

  def need(reasons, paths) = Humhive::ReviewOwners::Need.new(reasons, paths)

  def fails_with(text, message)
    error = _ { parse(text) }.must_raise Humhive::Error
    _(error.message).must_include message
  end

  describe ".parse" do
    it "skips blank lines and comments, numbering lines as in the file" do
      owners = parse("\n# a comment\n   # indented\n*.rb  test-reviewer\n")

      _(owners.lines.map(&:number)).must_equal [1, 5]
      _(owners.lines.last).must_equal Humhive::ReviewOwners::Line.new(5, "*.rb", false, %w[test-reviewer], nil)
    end

    it "reads a `!` line and a trailing reason" do
      owners = parse("**/*  security-reviewer  # code changed\n!**/*.md  security-reviewer\n")

      _(owners.lines[1].reason).must_equal "code changed"
      _(owners.lines[2]).must_equal Humhive::ReviewOwners::Line.new(3, "**/*.md", true, %w[security-reviewer], nil)
    end

    it "fails naming the line for an unknown reviewer" do
      fails_with("*.rb  test-reviewer  style-reviewer\n",
                 "REVIEWOWNERS line 2: no .claude/agents/style-reviewer.md for style-reviewer")
    end

    it "fails naming the line for a line with no reviewers" do
      fails_with("*.rb\n", "REVIEWOWNERS line 2: no reviewers: *.rb")
      fails_with("*.rb  # just a reason\n", "REVIEWOWNERS line 2: no reviewers")
    end

    it "fails naming the line for a `!` with no pattern" do
      fails_with("!  test-reviewer\n", "REVIEWOWNERS line 2: no pattern")
    end

    it "fails naming the line for a reviewer that isn't a name" do
      fails_with("*.rb  Test_Reviewer\n", "REVIEWOWNERS line 2: \"Test_Reviewer\" isn't a reviewer name")
    end

    it "fails naming the line for a reason on a `!` line" do
      fails_with("!*.md  test-reviewer  # why\n", "REVIEWOWNERS line 2: a `!` line takes no reason")
    end

    it "fails naming the line for an empty reason" do
      fails_with("*.rb  test-reviewer  #\n", "REVIEWOWNERS line 2: an empty reason")
    end

    it "fails naming the line for a `!` line that takes off code-reviewer" do
      fails_with("!*.md  code-reviewer\n", "REVIEWOWNERS line 2: code-reviewer can't be taken off a path")
    end

    it "fails without a `**/*` line that adds code-reviewer" do
      error = _ { Humhive::ReviewOwners.parse("*.rb  code-reviewer\n", known: KNOWN) }.must_raise Humhive::Error
      _(error.message).must_include "no `**/* code-reviewer` line"
    end
  end

  describe ".load" do
    it "reads root's REVIEWOWNERS, knowing the reviewers root's agents define" do
      Dir.mktmpdir do |root|
        FileUtils.mkdir_p(File.join(root, ".claude/agents"))
        KNOWN.each { |name| File.write(File.join(root, ".claude/agents/#{name}.md"), "") }
        File.write(File.join(root, "REVIEWOWNERS"), "#{BASE}*.rb  test-reviewer\n")

        _(Humhive::ReviewOwners.load(root).reviewers).must_equal %w[code-reviewer test-reviewer]

        File.write(File.join(root, "REVIEWOWNERS"), "#{BASE}*.rb  ux-reviewer\n")
        error = _ { Humhive::ReviewOwners.load(root) }.must_raise Humhive::Error
        _(error.message).must_include "line 2: no .claude/agents/ux-reviewer.md"
      end
    end

    it "fails when root has no REVIEWOWNERS" do
      Dir.mktmpdir do |root|
        error = _ { Humhive::ReviewOwners.load(root) }.must_raise Humhive::Error
        _(error.message).must_equal "FAIL: no REVIEWOWNERS in #{root}"
      end
    end
  end

  describe "#required" do
    it "applies lines in order, so a later line adds back what a `!` took off" do
      owners = parse(<<~RULES)
        docs/**/*  test-reviewer
        !**/*.md  test-reviewer
        docs/adr/**/*  test-reviewer
      RULES

      _(owners.required(%w[docs/a.txt docs/b.md docs/adr/c.md]).fetch("test-reviewer"))
        .must_equal need([], %w[docs/a.txt docs/adr/c.md])
    end

    it "takes off only the reviewers a `!` line names" do
      owners = parse("*.md  test-reviewer  security-reviewer\n!*.md  test-reviewer\n")

      _(owners.required(%w[a.md]).keys).must_equal %w[code-reviewer security-reviewer]
      # A `!` for a reviewer the path never had changes nothing.
      _(parse("!*.rb  test-reviewer\n").required(%w[a.rb]).keys).must_equal %w[code-reviewer]
    end

    it "lists a reviewer by its line's reason, and by its paths for lines without one" do
      owners = parse("*.rb  test-reviewer  # Ruby changed\n*.md  test-reviewer\n")

      _(owners.required(%w[b.rb a.rb x.txt])).must_equal(
        "code-reviewer" => need(["every change"], []),
        "test-reviewer" => need(["Ruby changed"], [])
      )
      _(owners.required(%w[a.rb c.md]).fetch("test-reviewer")).must_equal need(["Ruby changed"], %w[c.md])
    end

    it "orders reviewers by where they first appear in the file" do
      owners = parse("*.md  test-reviewer\n*.md  security-reviewer  test-reviewer\n")

      _(owners.reviewers).must_equal %w[code-reviewer test-reviewer security-reviewer]
      _(owners.required(%w[a.md]).keys).must_equal owners.reviewers
    end
  end

  describe ".match?" do
    it "matches the whole path, so a pattern without a slash stays at the root" do
      _(Humhive::ReviewOwners.match?("*.md", "README.md")).must_equal true
      _(Humhive::ReviewOwners.match?("*.md", "docs/ux.md")).must_equal false
      _(Humhive::ReviewOwners.match?("**/*.md", "docs/ux.md")).must_equal true
      _(Humhive::ReviewOwners.match?("**/*", ".claude/x")).must_equal true
    end
  end
end
