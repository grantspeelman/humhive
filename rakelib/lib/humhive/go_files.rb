# Which Go files the go:fmt and go:vet tasks (rakelib/go.rake) check, as
# paths relative to a root directory.

require "open3"
require "pathname"
require_relative "error"

module Humhive
  module GoFiles
    # Returns [root, files]. With file_args (task arguments, relative to base,
    # the directory rake was started in; Rake runs tasks from the Rakefile's
    # directory), those files, relative to the repository root, or to base
    # outside a repository. With none, the Go files staged for commit,
    # relative to the repository root; that needs a repository.
    def self.find(file_args, base:)
      base = utf8(base)
      root = repository_root(base)
      return [root || base, relative(file_args, base, root || base)] unless file_args.empty?

      raise Error, "#{base} isn't in a git repository, so there are no staged files" unless root

      [root, staged(root)]
    end

    def self.relative(file_args, base, root)
      file_args.map do |file|
        Pathname(File.expand_path(utf8(file), base)).relative_path_from(root).to_s
      end
    end

    # -z: NUL-separated and never quoted, whatever core.quotePath says.
    # Added, copied, modified or renamed; a deleted file has nothing to check.
    def self.staged(root)
      out = git(root, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR", "--", "*.go")
      out.split("\0").map { |path| utf8(path) }
    end

    # The root of the git repository dir is in, or nil when dir isn't in one.
    # Any other failure (say, a repository git won't use because someone else
    # owns it) is an error, not "no repository".
    def self.repository_root(dir)
      utf8(git(dir, "rev-parse", "--show-toplevel")).chomp
    rescue Error => e
      raise unless e.message.include?("not a git repository")
    end

    # git's output as bytes, whatever the locale: a non-ASCII file name would
    # otherwise be invalid in, say, US-ASCII, the default with no LANG set.
    # LC_ALL=C keeps git's messages in English, so repository_root can tell
    # "not a git repository" apart. A failure raises Error with git's message.
    def self.git(dir, *args)
      out, err, status = Open3.capture3({ "LC_ALL" => "C" }, "git", *args, chdir: dir, binmode: true)
      return out if status.success?

      message = err.force_encoding(Encoding::UTF_8).scrub.strip
      raise Error, "git #{args.first} failed in #{dir}: #{message}"
    end

    # File names are bytes to git and the file system; read them as UTF-8,
    # whatever Ruby's default encoding is.
    def self.utf8(string)
      name = string.b.force_encoding(Encoding::UTF_8)
      raise Error, "#{name.inspect} isn't valid UTF-8" unless name.valid_encoding?

      name
    end

    private_class_method :relative, :staged, :repository_root, :git, :utf8
  end
end
