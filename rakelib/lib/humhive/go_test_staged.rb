# The check behind `rake go:test_staged` (rakelib/go.rake), which the
# pre-commit hook runs (lefthook.yml): `go test` on the root Go module's
# packages that have staged Go files, and on ./features (the godog
# scenarios) when a feature file in features/ is staged, or ./quality (the
# quality scenarios, ADR 0030) when one in quality/ is. Only those
# packages: not the whole module, and not the packages that import them,
# to keep the hook quick. CI runs everything. The plain build only, without
# -tags e2e.
#
# Only staged Go files and the feature files in features/ and quality/ pick
# packages. A staged testdata file, go.mod or go.sum, embedded file or
# schema.graphql change triggers no tests on its own.
#
# The quality suite runs in a go test of its own, with -count=1: its
# scenarios build humhive and run it, which go test's cache can't see, so a
# cached pass could hide a change to the store.
#
# The staged files come from git (`git diff --cached --name-only`), with
# renames split into a deletion and an addition, so a file moved out of a
# package counts for both packages. Paths go leaves out are skipped:
# directories named testdata or starting with "." or "_". A Go file at the
# repository root is package ".". The directories left are then asked of
# `go list -e`, and only those with Go files or test files
# in the plain build are tested: a directory whose last Go file was deleted,
# or that has only files go ignores (_x.go, .x.go) or only files for another
# build (//go:build e2e), has nothing to test, and go test would fail on it.
#
# go test runs on the working tree, not on what's staged, so changes that
# aren't staged count too.

require "open3"
require_relative "error"
require_relative "streaming"

module Humhive
  class GoTestStaged
    FEATURES = "features"
    QUALITY = "quality"
    LIST_FORMAT = "{{.Dir}}\t{{len .GoFiles}} {{len .TestGoFiles}} {{len .XTestGoFiles}}"

    # root is the repository root, where the root Go module is. Every
    # command runs through open3 (Open3, or a fake in the specs), in root;
    # go test's output goes to out as it arrives.
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      packages = testable(self.class.candidates(git_staged))
      if packages.empty?
        @out.puts "go test: no staged Go packages"
        return
      end

      quality, others = packages.partition { |package| package == "./#{QUALITY}" }
      commands = []
      commands << ["go", "test", *others] unless others.empty?
      commands << ["go", "test", "-count=1", *quality] unless quality.empty?
      commands.each do |command|
        @out.puts command.join(" ")
        raise Error, "FAIL: #{command.join(' ')}" unless stream_in_root(*command)
      end
    end

    # The directories, relative to the root ("." for the root), that the
    # staged paths call for, sorted.
    def self.candidates(paths)
      paths.filter_map do |path|
        next if ignored?(path)

        if path.end_with?(".go")
          File.dirname(path)
        elsif path.end_with?(".feature")
          [FEATURES, QUALITY].find { |suite| path.start_with?("#{suite}/") }
        end
      end.uniq.sort
    end

    # Whether go leaves path out of the root module's packages.
    def self.ignored?(path)
      parts = path.split("/")
      parts[0...-1].any? { |part| part == "testdata" || part.start_with?(".", "_") }
    end

    private

    # The candidate directories that still exist and that go list finds Go
    # or test files in, in the plain build, as ./-relative package paths.
    def testable(dirs)
      dirs = dirs.select { |dir| File.directory?(File.join(@root, dir)) }
      return [] if dirs.empty?

      args = dirs.map { |dir| package(dir) }
      output, ok = capture_in_root("go", "list", "-e", "-f", LIST_FORMAT, *args)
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
      output, status = @open3.capture2e(*command, chdir: @root)
      [output, status.success?]
    end

    def stream_in_root(*command) = Streaming.run(@open3, @out, *command, chdir: @root)
  end
end
