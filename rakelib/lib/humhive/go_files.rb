# Which Go files the go:fmt and go:vet tasks (rakelib/go.rake) check.

require "open3"
require_relative "error"

module Humhive
  module GoFiles
    # The files given as task arguments, resolved against base (the directory
    # rake was started in; Rake runs tasks from the Rakefile's directory), or
    # else the Go files staged for commit.
    def self.from(file_args, base:)
      return file_args.map { |file| File.expand_path(file, base) } unless file_args.empty?

      # Staged paths are relative to the repository root, where the Rakefile is.
      out, status = Open3.capture2("git", "diff", "--cached", "--name-only", "-z",
                                   "--diff-filter=ACMR", "--", "*.go")
      raise Error, "git diff --cached failed" unless status.success?
      out.split("\0")
    end
  end
end
