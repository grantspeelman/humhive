# The text every reviewer definition in .claude/agents/ shares
# (docs/review-process.md): the "What you get", "How you review" and "Your
# report" sections. Each file keeps its own copy, as a subagent sees only
# its own file, so a spec (rakelib/test/humhive/reviewer_definitions_spec.rb)
# checks the copies still match.
#
# Within "Your report", the reviewer's name in the template heading and the
# lines that are each reviewer's own (what is blocking, and the one-line
# pass) don't count, nor do blank lines around a section.

module Humhive
  class ReviewerDefinitions
    SECTIONS = ["What you get", "How you review", "Your report"].freeze
    TEMPLATE_HEADING = /^## .+ review · round N$/
    OWN_LINES = /^- (Blocking is |If nothing in the change |You review every change)/

    # The shared text of one definition, by section, or nil if it lacks a
    # shared section.
    def self.shared(markdown)
      found = sections(markdown)
      return nil unless SECTIONS.all? { |name| found.key?(name) }

      report = found["Your report"].sub(TEMPLATE_HEADING, "## <Name> review · round N")
      found["Your report"] = report.lines.reject { |line| line.match?(OWN_LINES) }.join
      SECTIONS.to_h { |name| [name, found[name].strip] }
    end

    # Each `## ` section's body, by heading. A `## ` line inside a fenced
    # code block, such as the report template's heading, is body text.
    def self.sections(markdown)
      found = {}
      current = nil
      fenced = false
      markdown.each_line do |line|
        fenced = !fenced if line.start_with?("```")
        if !fenced && line.start_with?("## ")
          current = found[line.delete_prefix("## ").chomp] = +""
        elsif current
          current << line
        end
      end
      found
    end

    # The files (paths) whose shared text is missing or differs from the
    # text most of them have, each with what's wrong; empty when all match.
    def self.mismatched(paths)
      texts = paths.to_h { |path| [path, shared(File.read(path, encoding: Encoding::UTF_8))] }
      # On a tie, max_by keeps the first in path order; that's intended.
      common = texts.values.compact.tally.max_by(&:last)&.first
      texts.filter_map do |path, text|
        next if text && text == common

        [path, text ? "differs in #{SECTIONS.reject { |name| text[name] == common[name] }.join(', ')}"
                    : "lacks a section of #{SECTIONS.join(', ')}"]
      end.to_h
    end
  end
end
