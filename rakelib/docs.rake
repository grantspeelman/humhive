# The link check: remark-validate-links checks that every relative link and
# heading anchor in a tracked Markdown file leads somewhere, with anchors made
# by GitHub's rules. CI runs it on every change, docs-only ones too
# (.github/workflows/docs.yml). The task is in lib/humhive/doc_links.rb, and
# remark's pins and settings in tools/remark/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/doc_links"

namespace :docs do
  desc "Check every link and heading anchor in the tracked Markdown files leads somewhere (remark-validate-links)"
  task :links do
    Humhive::DocLinks.new(root: File.expand_path("..", __dir__)).run
  rescue Humhive::Error => e
    abort e.message
  end
end
