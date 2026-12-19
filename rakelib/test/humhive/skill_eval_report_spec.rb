require_relative "../spec_helper"
require_relative "../../lib/humhive/error"
require_relative "../../lib/humhive/skill_eval_report"
require "json"

describe Humhive::SkillEvalReport do
  def check(type, value, pass, reason = pass ? "ok" : "no")
    { "pass" => pass, "reason" => reason, "assertion" => { "type" => type, "value" => value } }
  end

  def arm_run(arm, test, checks, cost: 0.25, error: nil)
    result = { "provider" => { "id" => "anthropic:claude-agent-sdk", "label" => arm }, "testCase" => { "description" => test },
               "success" => error.nil? && checks.all? { |c| c["pass"] }, "cost" => cost }
    result["gradingResult"] = { "componentResults" => checks } unless checks.empty?
    result["error"] = error if error
    result
  end

  def report(*runs) = Humhive::SkillEvalReport.parse(JSON.generate("results" => { "results" => runs }))

  let(:deploys) { check("javascript", "file://assertions.js:deploysNewApp", true) }

  it "gives each arm's pass rates by test and by check, with what it cost" do
    lines = report(
      arm_run("haiku/skill", "builds a new app", [check("skill-used", "humhive", true), deploys]),
      arm_run("haiku/skill", "leaves a codebase alone", [check("not-skill-used", "humhive", true)]),
      arm_run("haiku/baseline", "builds a new app", [check("skill-used", "humhive", false), deploys], cost: 0.5),
      arm_run("haiku/baseline", "leaves a codebase alone", [check("not-skill-used", "humhive", true)], cost: 0.25)
    ).lines

    _(lines).must_equal [
      "Pass rates (the baseline runs without the skill, for comparison):",
      "haiku/skill     tests 2/2  checks 3/3  cost $0.50",
      "haiku/baseline  tests 1/2  checks 2/3  cost $0.75"
    ]
  end

  it "passes when every run with the skill does, whatever the baseline's do" do
    _(report(arm_run("haiku/skill", "a", [deploys]), arm_run("haiku/baseline", "a", [check("x", "y", false)])).passed?)
      .must_equal true
  end

  it "fails when a run with the skill fails, and lists its failed checks and error" do
    result = report(
      arm_run("haiku/skill", "builds a new app", [check("skill-used", "humhive", true),
                                                  check("javascript", "file://assertions.js:pastesReplyWhole", false, "not whole")]),
      arm_run("sonnet/skill", "removes an app", [], error: "Claude Agent SDK call failed: error_max_budget_usd"),
      arm_run("haiku/baseline", "builds a new app", [check("skill-used", "humhive", false)])
    )

    _(result.passed?).must_equal false
    _(result.lines.drop(4)).must_equal [
      "",
      "Failed with the skill:",
      "  haiku/skill: builds a new app",
      "    pastesReplyWhole: not whole",
      "  sonnet/skill: removes an app",
      "    error: Claude Agent SDK call failed: error_max_budget_usd"
    ]
  end

  it "names a check by its function, or its type and value" do
    _(Humhive::SkillEvalReport.check_name({ "type" => "javascript", "value" => "file://assertions.js:neverRemoves" }))
      .must_equal "neverRemoves"
    _(Humhive::SkillEvalReport.check_name({ "type" => "not-skill-used", "value" => "humhive" }))
      .must_equal "not-skill-used humhive"
    _(Humhive::SkillEvalReport.check_name({ "type" => "is-json" })).must_equal "is-json"
  end

  it "fails clearly on results it can't read" do
    ["not json", "{}", JSON.generate("results" => { "results" => "x" })].each do |text|
      error = _ { Humhive::SkillEvalReport.parse(text) }.must_raise Humhive::Error
      _(error.message).must_match(/\AFAIL: can't read promptfoo's results/)
    end
  end
end
