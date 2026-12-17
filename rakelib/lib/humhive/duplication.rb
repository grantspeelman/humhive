# The check behind `rake duplication` (rakelib/duplication.rake): a change
# mustn't add or extend copied code. jscpd (pinned in mise.toml) scans the
# whole tree, so a copy of code the change didn't touch is found too, and the
# check fails only for a clone with a fragment on a line the change adds or
# edits. Clones already in the tree, including ones in files the change
# touches but on lines it leaves alone, don't fail it.
#
# The change runs from a base commit to the working tree: what `git diff
# <base>` shows (committed, staged and unstaged edits to tracked files), plus
# every line of each untracked file git doesn't ignore. The base is the
# merge-base of HEAD and the commit given (the task's argument or DUP_BASE),
# or of HEAD and origin/main (else main) when none is given, so locally it's
# what your branch changes. ci.yml's duplication job (duplication.yml) gives
# the base for each event: for a pull request HEAD^1, the first parent of
# GitHub's merge commit that is checked out (so the change is exactly the PR
# as it would merge), a push's `before` and a merge queue's base_sha. A base
# of all zeros, which GitHub sends for a push that creates the branch, stands
# for HEAD's parent, or for nothing (every line counts as changed) when HEAD
# has none. Where the change only deletes
# lines, the two lines that now meet count as changed, as the deletion can
# join two blocks into one copy.
#
# What jscpd scans and leaves out is in .jscpd.json at the repository root,
# so a hand run (`jscpd .`) sees the same: generated code (gqlgen's
# internal/gql/generated/, graphql_codegen's *.graphql.dart, build_runner's
# *.g.dart), lockfiles (*.lock, go.sum, package-lock.json, aube-lock.yaml and
# .mise/locks/), the spikes (spikes/, docs/spikes/), testdata/, Markdown, and
# build and tool output (node_modules, vendor, .dart_tool, build, bin,
# coverage, the store page's dist/, Playwright's reports, .cache) besides what
# .gitignore ignores. jscpd doesn't follow symlinks, so
# frontend/lib/graphql/schema.graphql (a link to schema.graphql) isn't a copy.
# Tests are scanned like any other code. The size of a clone is jscpd's
# default: at least 50 tokens over at least 5 lines.

require "json"
require "open3"
require "tmpdir"
require_relative "error"

module Humhive
  class Duplication
    # The base to compare with when none is given, the first that exists.
    DEFAULT_BASES = %w[origin/main main].freeze
    # GitHub's `before` for a push that created the branch.
    NO_COMMIT = /\A0+\z/
    HUNK = /\A@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@/
    CONFIG = ".jscpd.json"
    REPORT = "jscpd-report.json"

    # A clone jscpd found: its fragments (two, in different places or the
    # same file), the language and its size.
    Clone = Data.define(:format, :lines, :tokens, :fragments)
    # Lines first to last of path (relative to the repository), inclusive.
    Fragment = Data.define(:path, :first, :last)

    # root is the repository. base is the commit to compare with (nil for the
    # default). run(*command) returns the command's output and whether it
    # succeeded; specs pass a fake.
    def initialize(root:, base: nil, out: $stdout, run: method(:capture))
      @root = root
      @base = base.to_s.strip.empty? ? nil : base.to_s.strip
      @out = out
      @run = run
    end

    def run
      base, label = resolve_base
      changes = changed_lines(base)
      clones = scan
      offending = self.class.overlapping(clones, changes)
      unless offending.empty?
        listing = offending.map { |clone| "  #{self.class.describe(clone, changes)}" }
        fail! "#{offending.size} #{offending.size == 1 ? 'clone has' : 'clones have'} a fragment on lines " \
              "changed since #{label} (jscpd, #{CONFIG}):\n#{listing.join("\n")}\n" \
              "Move the shared code into one place and use it from both, rather than copying it."
      end
      @out.puts "duplication: #{clones.size} clones in the tree, none on the lines changed since #{label} " \
                "(#{changes.size} #{changes.size == 1 ? 'file' : 'files'})"
    end

    # The commit to diff the working tree against, and how to name it.
    def resolve_base
      if @base&.match?(NO_COMMIT)
        parent = commit("HEAD~1")
        return [parent, "HEAD's parent #{short(parent)} (the base was all zeros)"] if parent

        return [empty_tree, "the empty tree (the base was all zeros and HEAD has no parent)"]
      end

      name = @base || DEFAULT_BASES.find { |candidate| commit(candidate) }
      fail! "no #{DEFAULT_BASES.join(' or ')} to compare with; give a base: rake \"duplication[<commit>]\" or DUP_BASE=<commit>" unless name
      fail! "#{name} isn't a commit in this clone (CI needs the history: fetch-depth 0)" unless commit(name)
      base = git!("merge-base", name, "HEAD").strip
      [base, "#{short(base)}, the merge-base of #{name} and HEAD"]
    end

    # The lines the change adds or edits, by path: a list of line ranges for
    # each file, an endless range for a whole untracked file.
    def changed_lines(base)
      changes = self.class.changed_lines(git!("diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-textconv",
                                              "--find-renames", "--src-prefix=a/", "--dst-prefix=b/", base, "--"))
      untracked = git!("ls-files", "--others", "--exclude-standard", "-z").dup.force_encoding(Encoding::UTF_8)
      untracked.split("\0").reject(&:empty?).each do |path|
        changes[path] = [1..]
      end
      changes
    end

    # Runs jscpd over the tree with its JSON reporter and reads the clones.
    def scan
      Dir.mktmpdir("humhive-jscpd") do |tmp|
        output, ok = @run.call("jscpd", "--config", CONFIG, "--silent", "--reporters", "json", "--output", tmp, ".")
        fail! "jscpd failed (is mise's jscpd installed? `mise install`):\n#{output}" unless ok
        report = File.join(tmp, REPORT)
        fail! "jscpd wrote no #{REPORT}:\n#{output}" unless File.file?(report)
        self.class.clones(File.read(report, encoding: Encoding::UTF_8))
      end
    end

    # The added or edited lines in `git diff --unified=0` output, by the
    # file's path after the change. A hunk's "+start,count" gives them; for
    # count 0 (lines only deleted after line start) it's the two lines that
    # now meet there, start and start+1 (just line 1 at the top of the file).
    # The diff is read as bytes, as edited lines needn't be valid UTF-8; the
    # paths are UTF-8, as in jscpd's report.
    def self.changed_lines(diff)
      changes = {}
      path = nil
      header = false
      diff.b.each_line(chomp: true) do |line|
        if line.start_with?("diff --git ")
          header = true
          path = nil
        elsif header && line.start_with?("+++ ")
          # git ends the line with a tab when the path has a space.
          target = line.delete_prefix("+++ ").delete_suffix("\t")
          path = target == "/dev/null" ? nil : unquote(target).force_encoding(Encoding::UTF_8).delete_prefix("b/")
        elsif (hunk = line.match(HUNK))
          header = false
          first = hunk[1].to_i
          count = (hunk[2] || "1").to_i
          next unless path

          # Lines only deleted after line `first`: the lines either side
          # now meet, which can join two blocks into one copy.
          (changes[path] ||= []) << (count.positive? ? first..(first + count - 1) : [first, 1].max..(first + 1))
        end
      end
      changes
    end

    # A path as git prints it: as is, or in double quotes with C escapes
    # when it has unusual characters. Returns its bytes.
    def self.unquote(path)
      path = path.b
      return path unless path.start_with?('"') && path.end_with?('"')

      escapes = { "n" => "\n", "t" => "\t", '"' => '"', "\\" => "\\", "a" => "\a", "b" => "\b", "f" => "\f",
                  "r" => "\r", "v" => "\v" }
      path[1..-2].gsub(/\\([0-7]{3}|.)/n) { escapes[$1] || $1.to_i(8).chr }
    end

    # The clones in jscpd's JSON report.
    def self.clones(json)
      JSON.parse(json).fetch("duplicates").map do |dup|
        fragments = %w[firstFile secondFile].map do |key|
          file = dup.fetch(key)
          Fragment.new(file.fetch("name").delete_prefix("./"), file.fetch("start"), file.fetch("end"))
        end
        Clone.new(dup["format"], dup["lines"], dup["tokens"], fragments)
      end
    rescue JSON::ParserError, KeyError, NoMethodError, TypeError => e
      raise Error, "FAIL: couldn't read jscpd's report: #{e.message}"
    end

    # The clones with a fragment on a changed line.
    def self.overlapping(clones, changes)
      clones.select { |clone| clone.fragments.any? { |fragment| changed?(fragment, changes) } }
    end

    def self.changed?(fragment, changes)
      changes.fetch(fragment.path, []).any? do |range|
        range.begin <= fragment.last && (range.end.nil? || fragment.first <= range.end)
      end
    end

    # One line for a clone: both places, the changed ones marked.
    def self.describe(clone, changes)
      places = clone.fragments.map do |fragment|
        "#{fragment.path}:#{fragment.first}-#{fragment.last}#{' (changed)' if changed?(fragment, changes)}"
      end
      "#{places.join(' and ')} (#{clone.format}, #{clone.lines} lines, #{clone.tokens} tokens)"
    end

    private

    # The commit name resolves to, or nil.
    def commit(name)
      output, ok = @run.call("git", "rev-parse", "--verify", "--quiet", "#{name}^{commit}")
      ok ? output.strip : nil
    end

    def empty_tree = git!("hash-object", "-t", "tree", "--stdin").strip

    def short(sha) = sha[0, 12]

    # Runs git with args in the repository, failing with its output if it fails.
    def git!(*args)
      output, ok = @run.call("git", *args)
      fail! "git #{args.join(' ')} failed:\n#{output}" unless ok
      output
    end

    # Runs in the repository with no input. The output is stdout only, so
    # git's warnings can't get into a diff; stderr is added when it fails.
    def capture(*command)
      stdout, stderr, status = Open3.capture3(*command, chdir: @root, stdin_data: "")
      status.success? ? [stdout, true] : [stdout + stderr, false]
    rescue SystemCallError => e
      [e.message, false]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
