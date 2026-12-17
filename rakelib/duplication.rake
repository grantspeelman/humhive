# The duplication gate: fails when a clone jscpd finds in the tree has a
# fragment on a line the change adds or edits. CI runs it on every change
# (.github/workflows/duplication.yml). The check is in
# lib/humhive/duplication.rb, and jscpd's settings in .jscpd.json.

require_relative "lib/humhive/error"
require_relative "lib/humhive/duplication"

desc "Check the change adds or extends no copied code (jscpd), compared with the merge-base of HEAD and " \
     "origin/main, or the base given (rake \"duplication[<commit>]\", or DUP_BASE)"
task :duplication, [:base] do |_task, args|
  base = args[:base] || ENV.fetch("DUP_BASE", nil)
  Humhive::Duplication.new(root: File.expand_path("..", __dir__), base: base).run
rescue Humhive::Error => e
  abort e.message
end
