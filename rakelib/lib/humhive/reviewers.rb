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
# nothing goes unreviewed. A change needs every reviewer that either its
# own REVIEWOWNERS or the base commit's calls for, so it can add reviewers
# to its own review but can't take any off. When the base has no REVIEWOWNERS,
# or one that doesn't parse, a note says so and the change's own rules
# apply alone.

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

      required = required(base, paths)
      @out.puts "#{count(required.size, 'reviewer')} for the #{count(paths.size, 'file')} changed since #{label}:"
      required.each do |reviewer, need|
        @out.puts "", [reviewer, *("(#{need.reasons.join('; ')})" unless need.reasons.empty?)].join(" ")
        need.paths.each { |path| @out.puts "  #{path}" }
      end
    end

    # The reviewers paths call for under the change's rules and base's
    # together, the change's in its order then base's others, each with the
    # reasons and paths of both.
    def required(base, paths)
      ours = owners.required(paths)
      theirs = base_owners(base)&.required(paths) || {}
      (ours.keys | theirs.keys).to_h do |reviewer|
        mine, other = ours[reviewer], theirs[reviewer]
        next [reviewer, mine || other] unless mine && other

        [reviewer, ReviewOwners::Need.new(mine.reasons | other.reasons, (mine.paths | other.paths).sort)]
      end
    end

    # The rules in base's REVIEWOWNERS, any reviewer name taken, as the
    # change may delete one's definition; nil, with a note, when base has
    # none or it doesn't parse.
    def base_owners(base)
      file = ReviewOwners::FILE
      if git!("ls-tree", "--name-only", base, "--", file).strip.empty?
        @out.puts "Note: #{short(base)} has no #{file}, so only this change's rules apply.", ""
        return
      end
      ReviewOwners.parse(git!("show", "#{base}:#{file}").dup.force_encoding(Encoding::UTF_8), known: nil)
    rescue Error => e
      raise unless e.message.start_with?("FAIL: #{file} ")

      @out.puts "Note: #{short(base)}'s #{file} doesn't parse (#{e.message.delete_prefix('FAIL: ')}), " \
                "so only this change's rules apply.", ""
      nil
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
