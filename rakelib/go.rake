# Go checks, run by the pre-commit hook in lefthook.yml.
#
# Each task takes Go files as task arguments, relative to where rake runs:
#   rake "go:fmt[spikes/packaging/main.go,spikes/packaging/dns.go]"
# With none, it checks the Go files staged for commit, which is how the hook
# runs it.

require "open3"

module Humhive
  module GoFiles
    # The files given as task arguments, or else the staged Go files.
    def self.from(args)
      # Rake runs tasks from the Rakefile's directory; the arguments are
      # relative to the directory rake was started in.
      unless args.extras.empty?
        return args.extras.map { |file| File.expand_path(file, Rake.original_dir) }
      end

      # Staged paths are relative to the repository root, where the Rakefile is.
      out, status = Open3.capture2("git", "diff", "--cached", "--name-only", "-z",
                                   "--diff-filter=ACMR", "--", "*.go")
      abort "git diff --cached failed" unless status.success?
      out.split("\0")
    end
  end
end

namespace :go do
  desc "Fail on Go files gofmt would change or can't parse (default: staged files)"
  task :fmt do |_task, args|
    files = Humhive::GoFiles.from(args)
    next if files.empty?

    # gofmt -l prints the files it would change; a file it can't parse is
    # reported on stderr and makes it exit non-zero.
    begin
      unformatted, errors, status = Open3.capture3("gofmt", "-l", *files)
    rescue Errno::ENOENT
      abort "gofmt not found on PATH"
    end
    next if status.success? && unformatted.empty?

    abort(errors.empty? ? "gofmt failed" : errors.chomp) if unformatted.empty?

    $stderr.print errors
    print unformatted
    abort "Run gofmt -w on the files above"
  end

  desc "Run go vet on each package holding one of the Go files (default: staged files)"
  task :vet do |_task, args|
    # go vet runs inside each package's directory, so it finds the right
    # module wherever it lives (for example backend/ with its own go.mod).
    dirs = Humhive::GoFiles.from(args).map { |file| File.dirname(file) }.uniq
    failed = dirs.select { |dir| Dir.exist?(dir) }.reject do |dir|
      vetted = system("go", "vet", ".", chdir: dir)
      # system returns nil when the command can't be run at all.
      abort "go not found on PATH" if vetted.nil?
      vetted
    end

    abort "go vet failed in #{failed.join(', ')}" unless failed.empty?
  end
end
