# The rule behind `rake review:reviewers` (rakelib/review.rake): which
# reviewer sub-agents a change needs, from the paths it touches. The review
# process (docs/review-process.md) has the primary agent run this and spawn
# every reviewer it lists. The agent may add reviewers, never drop one.
#
# The change runs from a base commit to the working tree: the paths `git
# diff <base>` names (committed, staged and unstaged edits to tracked files,
# a rename as its old path deleted and its new one added), plus each
# untracked file git doesn't ignore, so it works before a commit. The base
# is the merge-base of HEAD and the commit given (the task's argument or
# REVIEW_BASE), or of HEAD and origin/main (else main) when none is given:
# what your branch changes.
#
# The rules are in REVIEWOWNERS at the repository root, read by
# ReviewOwners (review_owners.rb). code-reviewer matches every path, so
# nothing goes unreviewed.

require_relative "error"
require_relative "git_base"
require_relative "review_owners"

module Humhive
  class Reviewers
    include GitBase

    # owners is the rules (ReviewOwners), read from root's REVIEWOWNERS
    # when not given. The other options are GitBase's.
    def initialize(owners: nil, **options)
      super(**options)
      @owners = owners
    end

    def owners = @owners ||= ReviewOwners.load(@root)

    def run
      base, label = resolve_base
      paths = changed_paths(base)
      if paths.empty?
        @out.puts "No changes since #{label}, so no reviewers."
        return
      end

      required = owners.required(paths)
      @out.puts "#{count(required.size, 'reviewer')} for the #{count(paths.size, 'file')} changed since #{label}:"
      required.each do |reviewer, need|
        @out.puts "", [reviewer, *("(#{need.reasons.join('; ')})" unless need.reasons.empty?)].join(" ")
        need.paths.each { |path| @out.puts "  #{path}" }
      end
    end

    # The commit to compare the working tree with, and how to name it.
    def resolve_base = merge_base_with(@base, usage: "rake \"review:reviewers[<commit>]\" or REVIEW_BASE=<commit>",
                                              hint: "fetch it first, or give a commit `git log` shows")

    # The paths changed since base, tracked or not, sorted. --no-renames
    # lists a rename as its old path deleted and its new one added; -z keeps
    # paths with odd characters as they are.
    def changed_paths(base)
      tracked = git!("diff", "--name-only", "--no-renames", "-z", base, "--")
      untracked = git!("ls-files", "--others", "--exclude-standard", "-z")
      (tracked + untracked).dup.force_encoding(Encoding::UTF_8).split("\0").reject(&:empty?).uniq.sort
    end

    private

    def count(number, noun) = "#{number} #{noun}#{'s' unless number == 1}"
  end
end
