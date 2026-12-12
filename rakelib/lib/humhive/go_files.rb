# Which Go files the go:fmt and go:vet tasks (rakelib/go.rake) check.

require "open3"
require_relative "error"

module Humhive
  module GoFiles
    # The files given as task arguments, resolved against base (the directory
    # rake was started in; Rake runs tasks from the Rakefile's directory), or
    # else the Go files staged for commit in the repository base is in. Either
    # way, absolute paths.
    def self.from(file_args, base:)
      return file_args.map { |file| File.expand_path(file, base) } unless file_args.empty?

      root = git(base, "rev-parse", "--show-toplevel").chomp
      # -z: NUL-separated and never quoted, whatever core.quotePath says.
      # Added, copied, modified or renamed; a deleted file has nothing to check.
      staged = git(root, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR", "--", "*.go")
      staged.split("\0").map { |path| File.join(root, path) }
    end

    def self.git(dir, *args)
      out, status = Open3.capture2("git", *args, chdir: dir)
      raise Error, "git #{args.first} failed in #{dir}" unless status.success?

      out
    end
    private_class_method :git
  end
end
