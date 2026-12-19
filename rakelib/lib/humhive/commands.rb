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
    # is installed there at its version already and what's installed is
    # what the lockfile says (lockfile_installed?).
    def npm_ci(dir, packages, label)
      installed = packages.all? do |name, version|
        file = path(dir, "node_modules", name, "package.json")
        File.file?(file) && JSON.parse(File.read(file))["version"] == version
      end
      return if installed && lockfile_installed?(dir)

      @out.puts "#{label}: installing #{dir}'s packages (npm ci)"
      command!({}, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund", chdir: path(dir))
    end

    # Whether dir's node_modules holds what its package-lock.json locks, by
    # npm's own record of what it installed (node_modules/.package-lock.json):
    # every package locked is installed at its locked version, but optional
    # ones (another platform's builds), which may be left out. True when dir
    # has no lockfile, as there's nothing to compare with.
    def lockfile_installed?(dir)
      lock = path(dir, "package-lock.json")
      return true unless File.file?(lock)

      record = path(dir, "node_modules", ".package-lock.json")
      return false unless File.file?(record)

      installed = JSON.parse(File.read(record)).fetch("packages", {})
      JSON.parse(File.read(lock)).fetch("packages", {}).all? do |key, entry|
        key.empty? || (installed[key] ? installed[key]["version"] == entry["version"] : entry["optional"] == true)
      end
    rescue JSON::ParserError
      false
    end

    def path(*parts) = File.join(@root, *parts)

    # Runs command, failing with its output if it fails. spawn holds more
    # options for Process.spawn, like unsetenv_others.
    def command!(env, *command, chdir:, capture: true, **spawn)
      output, ok = execute(env, *command, chdir: chdir, capture: capture, **spawn)
      fail! "#{command.join(' ')} failed#{":\n#{output}" unless output.empty?}" unless ok
    end

    # The command's combined output and whether it succeeded; with capture:
    # false the output goes to out as it arrives, and is "".
    def execute(env, *command, chdir:, capture:, **spawn)
      if capture
        output, status = @open3.capture2e(env, *command, chdir: chdir, **spawn)
        [output, status.success?]
      else
        ["", Streaming.run(@open3, @out, env, *command, chdir: chdir, **spawn)]
      end
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
