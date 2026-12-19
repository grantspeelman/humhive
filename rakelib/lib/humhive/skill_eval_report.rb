# What `rake skill:eval` (SkillEval) makes of promptfoo's results: the pass
# rates of each arm (a provider label in evals/skill/promptfooconfig.yaml,
# like haiku/skill or haiku/baseline), by test and by check, with what it
# cost, and the runs with the skill that failed, with why. Only those fail
# the task: the baseline runs without the skill, so it's expected to fail
# some checks, and is there to compare with.

require "json"

module Humhive
  class SkillEvalReport
    # The suffix of the labels of the arms with the skill.
    SKILL_ARM = "/skill"

    Row = Struct.new(:arm, :test, :pass, :checks, :error, :cost) do
      def skill? = arm.end_with?(SKILL_ARM)
      def checks_passed = checks.count { |check| check[:pass] }
      def failed_checks = checks.reject { |check| check[:pass] }
    end

    attr_reader :rows

    # results is the JSON promptfoo writes with -o results.json.
    def self.parse(results)
      rows = JSON.parse(results).dig("results", "results").map do |result|
        checks = Array(result.dig("gradingResult", "componentResults")).map do |check|
          { name: check_name(check["assertion"]), pass: check["pass"] == true, reason: check["reason"].to_s }
        end
        Row.new(result.dig("provider", "label") || result.dig("provider", "id"), result.dig("testCase", "description"),
                result["success"] == true, checks, result["error"], result["cost"].to_f)
      end
      new(rows)
    rescue JSON::ParserError, NoMethodError, TypeError => e
      raise Error, "FAIL: can't read promptfoo's results: #{e.message}"
    end

    # A check's name: its function for our javascript assertions
    # (file://assertions.js:deploysNewApp), else its type and value.
    def self.check_name(assertion)
      value = assertion&.fetch("value", nil)
      return value[/:(\w+)\z/, 1] if value.is_a?(String) && value.start_with?("file://")

      [assertion&.fetch("type", nil), value].compact.join(" ")
    end

    def initialize(rows) = @rows = rows

    # Whether every run with the skill passed every check.
    def passed? = rows.select(&:skill?).all?(&:pass)

    # The report, as lines: a line per arm, then each failed run with the
    # skill and why.
    def lines
      width = rows.map { |row| row.arm.size }.max.to_i
      summary = rows.group_by(&:arm).map do |arm, runs|
        checks = runs.sum { |run| run.checks.size }
        format("%-#{width}s  tests %d/%d  checks %d/%d  cost $%.2f", arm, runs.count(&:pass), runs.size,
               runs.sum(&:checks_passed), checks, runs.sum(&:cost))
      end
      ["Pass rates (the baseline runs without the skill, for comparison):", *summary, *failures]
    end

    private

    def failures
      failed = rows.select(&:skill?).reject(&:pass)
      return [] if failed.empty?

      ["", "Failed with the skill:"] + failed.flat_map do |row|
        why = row.failed_checks.map { |check| "    #{check[:name]}: #{check[:reason]}" }
        why << "    error: #{row.error}" if row.error
        ["  #{row.arm}: #{row.test}", *why]
      end
    end
  end
end
