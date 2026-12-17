# The check behind `rake go:test_staged` (rakelib/go.rake), which the
# pre-commit hook runs (lefthook.yml): `go test` on the root Go module's
# packages that have staged Go files, and on ./features (the godog
# scenarios) when a feature file in features/ is staged. Only those
# packages: not the whole module, and not the packages that import them,
# to keep the hook quick. CI runs everything. The plain build only, without
# -tags e2e.
#
# Only staged Go files and features/*.feature files pick packages. A staged
# testdata file, go.mod or go.sum, embedded file or schema.graphql change
# triggers no tests on its own.
#
# The staged files come from git (`git diff --cached --name-only`), with
# renames split into a deletion and an addition, so a file moved out of a
# package counts for both packages. Paths go leaves out are skipped: spikes/
# (its own modules), and directories named testdata or starting with "." or
# "_". A Go file at the repository root is package ".". The directories left
# are then asked of `go list -e`, and only those with Go files or test files
# in the plain build are tested: a directory whose last Go file was deleted,
# or that has only files go ignores (_x.go, .x.go) or only files for another
# build (//go:build e2e), has nothing to test, and go test would fail on it.
#
# go test runs on the working tree, not on what's staged, so changes that
# aren't staged count too.

require "open3"
require_relative "error"

module Humhive
  class GoTestStaged
    FEATURES = "features"
    LIST_FORMAT = "{{.Dir}}\t{{len .GoFiles}} {{len .TestGoFiles}} {{len .XTestGoFiles}}"

    # root is the repository root, where the root Go module is. staged
    # returns the staged paths, relative to root. capture(*command) runs a
    # command in root and returns its combined output and whether it
    # succeeded; run(*command) runs one with its output going straight to
    # the terminal and returns whether it succeeded. Specs pass fakes.
    def initialize(root:, out: $stdout, staged: method(:git_staged), capture: method(:capture_in_root),
                   run: method(:system_in_root))
      @root = root
      @out = out
      @staged = staged
      @capture = capture
      @run = run
    end

    def run
      packages = testable(self.class.candidates(@staged.call))
      if packages.empty?
        @out.puts "go test: no staged Go packages"
        return
      end

      command = ["go", "test", *packages]
      @out.puts command.join(" ")
      raise Error, "FAIL: #{command.join(' ')}" unless @run.call(*command)
    end

    # The directories, relative to the root ("." for the root), that the
    # staged paths call for, sorted.
    def self.candidates(paths)
      paths.filter_map do |path|
        next if ignored?(path)

        if path.end_with?(".go")
          File.dirname(path)
        elsif path.start_with?("#{FEATURES}/") && path.end_with?(".feature")
          FEATURES
        end
      end.uniq.sort
    end

    # Whether go leaves path out of the root module's packages.
    def self.ignored?(path)
      parts = path.split("/")
      return true if parts.first == "spikes"

      parts[0...-1].any? { |part| part == "testdata" || part.start_with?(".", "_") }
    end

    private

    # The candidate directories that still exist and that go list finds Go
    # or test files in, in the plain build, as ./-relative package paths.
    def testable(dirs)
      dirs = dirs.select { |dir| File.directory?(File.join(@root, dir)) }
      return [] if dirs.empty?

      args = dirs.map { |dir| package(dir) }
      output, ok = @capture.call("go", "list", "-e", "-f", LIST_FORMAT, *args)
      raise Error, "FAIL: go list failed:\n#{output}" unless ok

      root = File.realpath(@root)
      found = output.lines(chomp: true).filter_map do |line|
        dir, counts = line.split("\t", 2)
        next if dir.to_s.empty? || counts.to_s.split.all?("0")

        dir = File.realpath(dir)
        dir == root ? "." : dir.delete_prefix(File.join(root, ""))
      end
      dirs.select { |dir| found.include?(dir) }.map { |dir| package(dir) }
    end

    def package(dir) = dir == "." ? "." : "./#{dir}"

    # --no-renames lists a rename as its old path deleted and its new one
    # added; -z keeps paths with odd characters as they are.
    def git_staged
      output, ok = capture_in_root("git", "diff", "--cached", "--name-only", "--no-renames", "-z")
      raise Error, "FAIL: git diff --cached failed:\n#{output}" unless ok

      output.split("\0").reject(&:empty?)
    end

    def capture_in_root(*command)
      output, status = Open3.capture2e(*command, chdir: @root)
      [output, status.success?]
    end

    def system_in_root(*command) = system(*command, chdir: @root)
  end
end
