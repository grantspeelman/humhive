# The evals of the skill `humhive install` adds to Claude Code
# (internal/install/skill/SKILL.md): promptfoo in evals/skill/, against
# real Claude models and the e2e build's `humhive mcp`. The work is in
# lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/skill_eval"

namespace :skill do
  desc "Run the skill evals (evals/skill/) with haiku, or the models given (rake \"skill:eval[all]\" for " \
       "haiku, sonnet and opus; rake \"skill:eval[sonnet,opus]\"); they need ANTHROPIC_API_KEY and cost money"
  task :eval, [:models] do |_task, args|
    models = [args[:models], *args.extras].compact
    Humhive::SkillEval.new(root: File.expand_path("..", __dir__), models: models).run
  rescue Humhive::Error => e
    abort e.message
  end

  desc "Test the skill evals' own checks (evals/skill/test/, with node --test); free, no API key needed"
  task :test do
    dir = File.expand_path("../evals/skill", __dir__)
    sh "node", "--test", "test/*.test.js", chdir: dir
  end
end
