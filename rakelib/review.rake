# The review step's rule (docs/review-process.md): which reviewer sub-agents
# a change needs, from the paths it changes. The rules are in REVIEWOWNERS
# at the repository root; lib/humhive/reviewers.rb applies them.

require_relative "lib/humhive/error"
require_relative "lib/humhive/reviewers"

namespace :review do
  desc "List the reviewer sub-agents a change needs and the paths that call for each, compared with the " \
       "merge-base of HEAD and origin/main, or the base given (rake \"review:reviewers[<commit>]\", or REVIEW_BASE)"
  task :reviewers, [:base] do |_task, args|
    base = args[:base] || ENV.fetch("REVIEW_BASE", nil)
    Humhive::Reviewers.new(root: File.expand_path("..", __dir__), base: base).run
  rescue Humhive::Error => e
    abort e.message
  end
end
