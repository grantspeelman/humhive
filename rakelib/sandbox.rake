# Checks that the Docker Sandbox environment (.sandbox/) is fit for humhive.
# Run it from the workspace root, inside the sandbox:
#   sbx exec <sandbox> bash -c 'cd "$WORKSPACE_DIR" && rake sandbox:smoke'
# CI (.github/workflows/sbx-ci.yml) runs it in plain Docker, on Docker's shell
# workload with the kit's overlay copied on top, so the checks that need a
# real sandbox (network policy, SSH agent) only run where IS_SANDBOX=1.
# The checks are in lib/humhive/sandbox_smoke_test.rb.

require_relative "lib/humhive/error"
require_relative "lib/humhive/sandbox_smoke_test"

namespace :sandbox do
  desc "Check the sandbox environment works (run inside the sandbox, from the workspace root)"
  task :smoke do
    Humhive::SandboxSmokeTest.new.run
  rescue Humhive::Error => e
    abort e.message
  end
end
