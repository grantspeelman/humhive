# The link check: every relative link and heading anchor in a tracked
# Markdown file must lead somewhere, with anchors made by GitHub's slug rules.
# CI runs it on every change, docs-only ones too (.github/workflows/docs.yml).
# The check is in lib/humhive/doc_links.rb.

require_relative "lib/humhive/error"
require_relative "lib/humhive/doc_links"

namespace :docs do
  desc "Check every link and anchor in the tracked Markdown files leads to a tracked file and a heading it has"
  task :links do
    Humhive::DocLinks.new(root: File.expand_path("..", __dir__)).run
  rescue Humhive::Error => e
    abort e.message
  end
end
