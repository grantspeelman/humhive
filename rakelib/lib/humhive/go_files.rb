# Which Go files the go:fmt and go:vet tasks (rakelib/go.rake) check.

require "open3"

module Humhive
  module GoFiles
    # The files given as task arguments, or else the Go files staged for
    # commit.
    def self.from(file_args)
      # Rake runs tasks from the Rakefile's directory; the arguments are
      # relative to the directory rake was started in.
      unless file_args.empty?
        return file_args.map { |file| File.expand_path(file, Rake.original_dir) }
      end

      # Staged paths are relative to the repository root, where the Rakefile is.
      out, status = Open3.capture2("git", "diff", "--cached", "--name-only", "-z",
                                   "--diff-filter=ACMR", "--", "*.go")
      abort "git diff --cached failed" unless status.success?
      out.split("\0")
    end
  end
end
