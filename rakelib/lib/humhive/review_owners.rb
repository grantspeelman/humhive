# The rules in REVIEWOWNERS, at the repository root: which reviewer
# sub-agents a change needs, by the paths it changes. The file's header
# describes the format; in short, every matching line adds its reviewers,
# a `!` line takes them off, lines apply in order, and a `# reason` makes a
# reviewer listed by that reason instead of by its paths.

require_relative "error"

module Humhive
  class ReviewOwners
    FILE = "REVIEWOWNERS"
    AGENTS = ".claude/agents"
    # The reviewer that every path needs and no line may take off.
    ALWAYS = "code-reviewer"
    EVERY_PATH = "**/*"
    FNMATCH = File::FNM_PATHNAME | File::FNM_DOTMATCH | File::FNM_EXTGLOB
    NAME = /\A[a-z][a-z0-9-]*\z/

    # One rule: pattern adds reviewers (or takes them off, for a `!` line),
    # for reason when it has one.
    Line = Data.define(:number, :pattern, :remove, :reviewers, :reason)
    # Why a reviewer runs: the reasons of the lines with one that called
    # for it, and the paths (sorted) that lines without one called for it on.
    Need = Data.define(:reasons, :paths)

    attr_reader :lines

    # The rules in root's REVIEWOWNERS, each reviewer checked against the
    # definitions in root's .claude/agents/.
    def self.load(root)
      path = File.join(root, FILE)
      raise Error, "FAIL: no #{FILE} in #{root}" unless File.file?(path)

      known = Dir[File.join(root, AGENTS, "*.md")].map { |file| File.basename(file, ".md") }
      parse(File.read(path, encoding: Encoding::UTF_8), known: known)
    end

    # The rules in text. known is the reviewers that have a definition, or
    # nil to take any name (for a base commit's rules, whose reviewers the
    # change may have deleted).
    def self.parse(text, known:)
      lines = text.each_line.with_index(1).filter_map do |line, number|
        line = line.strip
        parse_line(line, number, known) unless line.empty? || line.start_with?("#")
      end
      unless lines.any? { |line| !line.remove && line.pattern == EVERY_PATH && line.reviewers.include?(ALWAYS) }
        fail!("no `#{EVERY_PATH} #{ALWAYS}` line, so some paths would go unreviewed")
      end
      new(lines)
    end

    def self.parse_line(line, number, known)
      rule, reason = line.split(/\s+#/, 2).map(&:strip)
      pattern, *reviewers = rule.split
      remove = pattern.start_with?("!")
      pattern = pattern.delete_prefix("!") if remove
      fail!("line #{number}: no pattern: #{line}") if pattern.empty?
      fail!("line #{number}: no reviewers: #{line}") if reviewers.empty?
      fail!("line #{number}: a `!` line takes no reason: #{line}") if remove && reason
      fail!("line #{number}: an empty reason: #{line}") if reason&.empty?
      reviewers.each do |reviewer|
        fail!("line #{number}: #{reviewer.inspect} isn't a reviewer name: #{line}") unless reviewer.match?(NAME)
        fail!("line #{number}: no #{AGENTS}/#{reviewer}.md for #{reviewer}") unless known.nil? || known.include?(reviewer)
        fail!("line #{number}: #{ALWAYS} can't be taken off a path: #{line}") if remove && reviewer == ALWAYS
      end
      Line.new(number, pattern, remove, reviewers, reason)
    end

    def self.fail!(message) = raise(Error, "FAIL: #{FILE} #{message}")

    def initialize(lines)
      @lines = lines
    end

    # Every reviewer, in the order they first appear.
    def reviewers = lines.flat_map(&:reviewers).uniq

    # The reviewers paths call for, in reviewers order, each with its Need.
    def required(paths)
      reasons = Hash.new { |hash, key| hash[key] = [] }
      triggers = Hash.new { |hash, key| hash[key] = [] }
      paths.uniq.sort.each do |path|
        sources(path).each do |reviewer, why|
          why.compact.each { |reason| reasons[reviewer] |= [reason] }
          triggers[reviewer] << path if why.include?(nil)
        end
      end
      reviewers.filter_map do |reviewer|
        next unless reasons.key?(reviewer) || triggers.key?(reviewer)

        [reviewer, Need.new(reasons.fetch(reviewer, []), triggers.fetch(reviewer, []))]
      end.to_h
    end

    def self.match?(pattern, path) = File.fnmatch?(pattern, path, FNMATCH)

    private

    # For one path, the reviewers the lines leave it with, each with the
    # reasons of the lines that added it (nil for a line without one).
    def sources(path)
      found = {}
      lines.each do |line|
        next unless self.class.match?(line.pattern, path)

        line.reviewers.each do |reviewer|
          line.remove ? found.delete(reviewer) : (found[reviewer] ||= []) << line.reason
        end
      end
      found
    end
  end
end
