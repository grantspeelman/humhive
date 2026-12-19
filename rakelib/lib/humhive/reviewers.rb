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
# RULES is the one table of which paths call for which reviewer. A path is
# matched with File.fnmatch, where `**/` is any number of directories (none
# included) and `*` matches dotfiles too. code-reviewer matches every path,
# so nothing goes unreviewed. A catch-all row (one with a reason) is listed
# by its reason rather than by every path it matches; the other rows list
# the paths that called for them.

require_relative "error"
require_relative "git_base"

module Humhive
  class Reviewers
    include GitBase

    FNMATCH = File::FNM_PATHNAME | File::FNM_DOTMATCH | File::FNM_EXTGLOB

    # A path calls for reviewer if it matches one of paths and none of
    # except. A catch-all row gives the reason it calls for the reviewer,
    # listed instead of the many paths it matches.
    Rule = Data.define(:reviewer, :paths, :except, :reason) do
      def initialize(reviewer:, paths:, except: [], reason: nil)
        super
      end

      def match?(path) = Reviewers.any_match?(paths, path) && !Reviewers.any_match?(except, path)
    end

    # Source and test code: Go, Dart, TypeScript and JavaScript, Ruby (the
    # Rake tasks) and the godog features.
    CODE = %w[**/*.go **/*.dart **/*.ts **/*.js **/*.rb **/*.rake Rakefile **/*.feature].freeze
    # Anything rendered for a person: the store page's Flutter app, its
    # embedded build, and the pages the store serves around apps.
    PAGES = %w[frontend/**/* internal/storepage/**/* internal/web/**/*].freeze
    # What the pages rows leave out: docs, and the store page's dependency
    # files (pubspec.yaml, pubspec.lock, pubspec_overrides.yaml), which are
    # dependency-reviewer's.
    NOT_PAGES = %w[**/*.md frontend/pubspec*].freeze

    # Why a reviewer runs: the reasons of the catch-all rows that matched,
    # and the paths (sorted) that the other rows matched.
    Need = Data.define(:reasons, :paths)

    # The table, in the order the reviewers are listed. A reviewer may have
    # more than one row.
    RULES = [
      # Every change: does it do what was asked, and is it right.
      Rule.new(reviewer: "code-reviewer", paths: %w[**/*], reason: "every change"),
      # Everything that runs, configures or instructs, which is every file
      # but plain docs, plus the docs that steer agents, the threat model,
      # the ADRs (serving and identity rules among them) and the conventions
      # agents follow.
      Rule.new(reviewer: "security-reviewer", paths: %w[**/*], except: %w[**/*.md LICENSE],
               reason: "code, configuration or tooling changed"),
      Rule.new(reviewer: "security-reviewer",
               paths: %w[AGENTS.md CLAUDE.md .claude/**/* .sandbox/**/* internal/install/skill/**/*
                         docs/threat-model.md docs/review-process.md docs/adr/**/* docs/conventions/**/*]),
      # The tests and the code they prove, and the apps they load.
      Rule.new(reviewer: "test-reviewer", paths: CODE + %w[testdata/**/*]),
      # Business behaviour: the scenarios, the API they run through, the core.
      Rule.new(reviewer: "feature-reviewer",
               paths: %w[features/**/* schema.graphql internal/core/**/* internal/gql/**/*]),
      Rule.new(reviewer: "ui-reviewer", paths: PAGES, except: NOT_PAGES),
      # What people use: the pages, the CLI and installer, the API's names,
      # and the install and UX docs.
      Rule.new(reviewer: "ux-reviewer", paths: PAGES, except: NOT_PAGES),
      Rule.new(reviewer: "ux-reviewer",
               paths: %w[internal/cli/**/* internal/install/**/* cmd/**/* schema.graphql README.md docs/ux.md]),
      Rule.new(reviewer: "documentation-reviewer", paths: %w[**/*.md docs/**/* plans/**/*]),
      # Manifests, lockfiles and pins: Go, Dart, npm, mise, GitHub Actions,
      # the sandbox image, and the plugins and tools a session installs.
      Rule.new(reviewer: "dependency-reviewer",
               paths: %w[go.mod go.sum **/pubspec.yaml **/pubspec.lock **/pubspec_overrides.yaml **/package.json **/package-lock.json
                         **/aube-lock.yaml mise.toml mise.lock .mise/**/* .github/workflows/**/*
                         .sandbox/**/*.dockerfile .sandbox/**/*.sha256 .claude/settings.json
                         .claude/hooks/**/*]),
      # The store's structure: its Go packages and commands, the schema, the
      # store page's code, the ADRs and the architecture docs.
      # Tests, generated code and the page's build don't change it.
      Rule.new(reviewer: "architecture-reviewer",
               paths: %w[internal/**/* cmd/**/* schema.graphql frontend/lib/**/*],
               except: %w[**/*_test.go **/*.md internal/storepage/dist/**/* internal/gql/generated/**/*
                          frontend/lib/**/*.graphql.dart]),
      Rule.new(reviewer: "architecture-reviewer", paths: %w[docs/adr/**/* docs/architecture.md docs/code-design.md]),
      # How agents use Humhive and the instructions they follow: the MCP
      # server, what the skill it installs tells Claude, the agent
      # instructions and conventions, and everything in .claude/ but the
      # subagent definitions and skills, which are skill-and-agent-reviewer's.
      Rule.new(reviewer: "agent-experience-reviewer",
               paths: %w[internal/mcpserver/**/* internal/install/skill/**/* AGENTS.md CLAUDE.md .claude/**/*
                         docs/conventions/**/* docs/review-process.md],
               except: %w[.claude/agents/**/* .claude/skills/**/*]),
      # How skill files and subagent definitions are written.
      Rule.new(reviewer: "skill-and-agent-reviewer",
               paths: %w[**/SKILL.md .claude/skills/**/* internal/install/skill/**/* .claude/agents/**/*])
    ].freeze

    # Every reviewer, in the order they're listed.
    REVIEWERS = RULES.map(&:reviewer).uniq.freeze

    def run
      base, label = resolve_base
      paths = changed_paths(base)
      if paths.empty?
        @out.puts "No changes since #{label}, so no reviewers."
        return
      end

      required = self.class.required(paths)
      @out.puts "#{count(required.size, 'reviewer')} for the #{count(paths.size, 'file')} changed since #{label}:"
      required.each do |reviewer, need|
        @out.puts "", [reviewer, *("(#{need.reasons.join('; ')})" unless need.reasons.empty?)].join(" ")
        need.paths.each { |path| @out.puts "  #{path}" }
      end
    end

    # The reviewers paths call for, in REVIEWERS order, each with its Need.
    def self.required(paths)
      paths = paths.uniq.sort
      REVIEWERS.filter_map do |reviewer|
        catch_all, targeted = RULES.select { |rule| rule.reviewer == reviewer }.partition(&:reason)
        reasons = catch_all.select { |rule| paths.any? { |path| rule.match?(path) } }.map(&:reason)
        triggers = paths.select { |path| targeted.any? { |rule| rule.match?(path) } }
        [reviewer, Need.new(reasons, triggers)] unless reasons.empty? && triggers.empty?
      end.to_h
    end

    def self.any_match?(patterns, path) = patterns.any? { |pattern| File.fnmatch?(pattern, path, FNMATCH) }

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
