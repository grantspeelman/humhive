# What the checks that compare a change with a base commit share
# (Duplication, Reviewers): their initializer, finding the base, and
# running commands in the repository.

require "open3"
require_relative "error"

module Humhive
  module GitBase
    # The base to compare with when none is given, the first that exists.
    DEFAULT_BASES = %w[origin/main main].freeze

    # root is the repository. base is the commit to compare with (nil, or
    # blank, for the default). Output goes to out, and commands run through
    # open3 (Open3, or a fake in the specs).
    def initialize(root:, base: nil, out: $stdout, open3: Open3)
      @root = root
      @base = base.to_s.strip.empty? ? nil : base.to_s.strip
      @out = out
      @open3 = open3
    end

    private

    # The merge-base of HEAD and name, or of HEAD and origin/main (else
    # main) when name is nil, and how to name it. usage says how to give a
    # base, for the message when there's no default; hint says what to do
    # when name isn't a commit.
    def merge_base_with(name, usage:, hint:)
      name ||= DEFAULT_BASES.find { |candidate| commit(candidate) }
      fail! "no #{DEFAULT_BASES.join(' or ')} to compare with; give a base: #{usage}" unless name
      fail! "#{name} isn't a commit in this clone (#{hint})" unless commit(name)
      base = git!("merge-base", name, "HEAD").strip
      [base, "#{short(base)}, the merge-base of #{name} and HEAD"]
    end

    # The commit name resolves to, or nil.
    def commit(name)
      output, ok = capture("git", "rev-parse", "--verify", "--quiet", "#{name}^{commit}")
      ok ? output.strip : nil
    end

    def short(sha) = sha[0, 12]

    # Runs git with args in the repository, failing with its output if it fails.
    def git!(*args)
      output, ok = capture("git", *args)
      fail! "git #{args.join(' ')} failed:\n#{output}" unless ok
      output
    end

    # Runs in the repository with no input. The output is stdout only, so
    # git's warnings can't get into what's read; stderr is added when it
    # fails.
    def capture(*command)
      stdout, stderr, status = @open3.capture3(*command, chdir: @root, stdin_data: "")
      status.success? ? [stdout, true] : [stdout + stderr, false]
    rescue SystemCallError => e
      [e.message, false]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
