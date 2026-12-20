require_relative "../spec_helper"
require_relative "../../lib/humhive/reviewer_definitions"

describe Humhive::ReviewerDefinitions do
  def definition(name, get: "You get the base.\n", how: "1. Read it.\n", extra: "")
    <<~MD
      ---
      name: #{name}
      ---

      You are the #{name}.

      ## What you get

      #{get}
      ## How you review

      #{how}
      ## What you check

      - Only #{name} things.

      ## Your report

      ```
      ## #{name.capitalize} review · round N
      VERDICT: PASS | CHANGES
      ```

      - Each finding names a file and line.
      - Blocking is what #{name} says it is.
      - If nothing in the change is in your area, say "No #{name} here."
      #{extra}
    MD
  end

  describe ".shared" do
    it "ignores each reviewer's own name, intro, checks, blocking and pass lines" do
      _(Humhive::ReviewerDefinitions.shared(definition("ui")))
        .must_equal Humhive::ReviewerDefinitions.shared(definition("code"))
    end

    it "keeps the shared sections' text, the template heading as a placeholder" do
      text = Humhive::ReviewerDefinitions.shared(definition("ui")).values.join("\n")

      _(text).must_include "You get the base."
      _(text).must_include "1. Read it."
      _(text).must_include "## <Name> review · round N"
      _(text).must_include "- Each finding names a file and line."
      _(text).wont_include "Only ui things"
      _(text).wont_include "Blocking is"
    end

    it "counts a line added to the report" do
      _(Humhive::ReviewerDefinitions.shared(definition("ui", extra: "- Be brief.")))
        .wont_equal Humhive::ReviewerDefinitions.shared(definition("code"))
    end

    it "is nil without a shared section" do
      _(Humhive::ReviewerDefinitions.shared("## What you get\n\nx\n")).must_be_nil
    end
  end

  describe ".mismatched" do
    it "names the files that differ from what most have, and the sections that differ" do
      paths = [write("a.md", definition("a", how: "1. Skim it.\n")), write("b.md", definition("b")),
               write("c.md", definition("c")), write("d.md", definition("d", get: "You get nothing.\n")),
               write("e.md", "no sections\n")]

      _(Humhive::ReviewerDefinitions.mismatched(paths)).must_equal(
        paths[0] => "differs in How you review",
        paths[3] => "differs in What you get",
        paths[4] => "lacks a section of What you get, How you review, Your report"
      )
    end

    it "names a file with no shared sections even when it is the only one" do
      _(Humhive::ReviewerDefinitions.mismatched([write("x.md", "")])).must_equal(
        File.join(dir, "x.md") => "lacks a section of What you get, How you review, Your report"
      )
    end
  end

  it "finds the reviewers in .claude/agents/ all share the same text" do
    paths = Dir[File.expand_path("../../../.claude/agents/*-reviewer.md", __dir__)].sort

    # Update this count when a reviewer is added or removed.
    _(paths.size).must_equal 12
    _(Humhive::ReviewerDefinitions.mismatched(paths)).must_equal({})
  end
end
