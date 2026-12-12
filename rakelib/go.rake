# go vet, run by the pre-commit hook in lefthook.yml (which runs gofmt
# itself).
#
# The task takes Go files as task arguments, relative to where rake runs:
#   rake "go:vet[spikes/packaging/main.go,spikes/packaging/dns.go]"
# With none, it vets the packages of the Go files staged for commit, which is
# how the hook runs it. The check is in lib/humhive/go_vet.rb.

require_relative "lib/humhive/error"
require_relative "lib/humhive/go_files"
require_relative "lib/humhive/go_vet"

namespace :go do
  desc "Run go vet on each package holding one of the Go files (default: staged files)"
  task :vet do |_task, args|
    root, files = Humhive::GoFiles.find(args.extras, base: Rake.original_dir)
    Humhive::GoVet.new(files, root:).run
  rescue Humhive::Error => e
    abort e.message
  end
end
