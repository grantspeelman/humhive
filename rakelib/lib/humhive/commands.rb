# What the classes that run the e2e build share (E2e, SkillEval): running
# commands through open3 (Open3, or a fake in the specs), installing a
# directory's npm packages, and building the e2e binary. A class that
# includes it sets @root (the repository), @out and @open3.

require "json"
require_relative "error"
require_relative "streaming"

module Humhive
  module Commands
    # The e2e build of humhive (`go build -tags e2e`, D29 in
    # plans/first-workflow-skeleton.md), which serves on a local fake
    # tailnet over HTTPS on 127.0.0.1.
    E2E_BINARY = "bin/humhive-e2e"

    private

    # Builds E2E_BINARY, saying so on out after "<label>: ".
    def build_e2e(label)
      @out.puts "#{label}: building #{E2E_BINARY} with -tags e2e"
      command!({}, "go", "build", "-tags", "e2e", "-o", E2E_BINARY, "./cmd/humhive", chdir: @root)
    end

    # Installs the packages of dir (relative to the repository) from its
    # package-lock.json (npm ci), unless each of packages (name => version)
    # is installed there at its version already.
    def npm_ci(dir, packages, label)
      installed = packages.all? do |name, version|
        file = path(dir, "node_modules", name, "package.json")
        File.file?(file) && JSON.parse(File.read(file))["version"] == version
      end
      return if installed

      @out.puts "#{label}: installing #{dir}'s packages (npm ci)"
      command!({}, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund", chdir: path(dir))
    end

    def path(*parts) = File.join(@root, *parts)

    def command!(env, *command, chdir:, capture: true)
      output, ok = execute(env, *command, chdir: chdir, capture: capture)
      fail! "#{command.join(' ')} failed#{":\n#{output}" unless output.empty?}" unless ok
    end

    # The command's combined output and whether it succeeded; with capture:
    # false the output goes to out as it arrives, and is "".
    def execute(env, *command, chdir:, capture:)
      if capture
        output, status = @open3.capture2e(env, *command, chdir: chdir)
        [output, status.success?]
      else
        ["", Streaming.run(@open3, @out, env, *command, chdir: chdir)]
      end
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
