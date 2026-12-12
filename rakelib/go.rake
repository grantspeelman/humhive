# Go checks, run by the pre-commit hook in lefthook.yml.
#
# Each task takes Go files as task arguments, relative to where rake runs:
#   rake "go:fmt[spikes/packaging/main.go,spikes/packaging/dns.go]"
# With none, it checks the Go files staged for commit, which is how the hook
# runs it. The checks are in lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/go_files"
require_relative "lib/humhive/go_fmt"
require_relative "lib/humhive/go_vet"

namespace :go do
  desc "Fail on Go files gofmt would change or can't parse (default: staged files)"
  task :fmt do |_task, args|
    root = Humhive::GoFiles.root(Rake.original_dir)
    Humhive::GoFmt.new(Humhive::GoFiles.from(args.extras, base: Rake.original_dir, root:), root:).run
  rescue Humhive::Error => e
    abort e.message
  end

  desc "Run go vet on each package holding one of the Go files (default: staged files)"
  task :vet do |_task, args|
    root = Humhive::GoFiles.root(Rake.original_dir)
    Humhive::GoVet.new(Humhive::GoFiles.from(args.extras, base: Rake.original_dir, root:), root:).run
  rescue Humhive::Error => e
    abort e.message
  end
end
