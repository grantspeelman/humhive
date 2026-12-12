# Which Go files the go:fmt and go:vet tasks (rakelib/go.rake) check, as
# paths relative to the repository root.

require "open3"
require "pathname"
require_relative "error"

module Humhive
  module GoFiles
    # The root of the git repository dir is in.
    def self.root(dir)
      utf8(git(dir, "rev-parse", "--show-toplevel")).chomp
    end

    # The files given as task arguments, resolved against base (the directory
    # rake was started in; Rake runs tasks from the Rakefile's directory), or
    # else the Go files staged for commit. Either way relative to root.
    def self.from(file_args, base:, root:)
      unless file_args.empty?
        return file_args.map do |file|
          path = File.expand_path(utf8(file), utf8(base))
          Pathname(path).relative_path_from(utf8(root)).to_s
        end
      end

      # -z: NUL-separated and never quoted, whatever core.quotePath says.
      # Added, copied, modified or renamed; a deleted file has nothing to check.
      staged = git(root, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR", "--", "*.go")
      staged.split("\0").map { |path| utf8(path) }
    rescue EncodingError, ArgumentError => e
      raise Error, "can't read the Go file names: #{e.message}"
    end

    # git's output as bytes, whatever the locale: a non-ASCII file name would
    # otherwise be invalid in, say, US-ASCII, the default with no LANG set.
    def self.git(dir, *args)
      out, status = Open3.capture2("git", *args, chdir: dir, binmode: true)
      raise Error, "git #{args.first} failed in #{dir}" unless status.success?

      out
    end

    # File names are bytes to git and the file system; read them as UTF-8,
    # whatever Ruby's default encoding is.
    def self.utf8(string)
      string.b.force_encoding(Encoding::UTF_8)
    end

    private_class_method :git, :utf8
  end
end
