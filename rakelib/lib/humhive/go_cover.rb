# The checks behind `rake go:cover` (rakelib/go.rake): the root Go module's
# tests reach 100% of statements and 100% of branches (ADR 0016), in the
# normal build and in the end-to-end test build (`-tags e2e`, D29), whose
# tagged files only count there.
#
# Statements: one `go test -coverpkg=<measured packages> <packages>` run per
# build, so a package's code counts when any package's tests reach it, the
# godog scenarios in features/ included. <packages> is every package `go list
# ./...` lists, less the quality suite in quality/ and below: its scenarios
# check quality requirements, not coverage, so they don't count toward the
# 100% (ADR 0026; Testing levels in docs/code-design.md). The two profiles are merged, a block
# counting as covered if either build covered it, so a file in only one
# build needs covering there. The profiles are read here rather than through
# `go tool cover -func`, whose rounded total shows 99.96% as 100.0%.
#
# Branches: gobco in branch mode (`go tool gobco -branch`, pinned in go.mod's
# tool block), once per measured package. gobco instruments one package at a
# time and counts only that package's own tests, so every package needs its
# own tests to reach each branch; the godog scenarios don't count here.
# gobco reads every Go file in the package's directory whatever its build
# tags, so a package whose files differ between the builds is run again
# with the tag (`-test -tags=e2e`), adding to the first run's counts through
# a shared `-stats` file, and the second report is the one read. (For the
# same reason, a tagged file can't redefine something an untagged one
# defines, nor use anything only another package's tagged files define: gobco
# type-checks it against the untagged build.) gobco exits 0 below 100%, so
# its "Branch coverage: n/m" line is read.
#
# Measured packages: every package in the module (`go list ./...`, which
# would leave out any nested module) with Go files in either
# build, except the quality suite's and generated ones: a package whose non-test Go files all carry
# Go's "// Code generated ... DO NOT EDIT." header
# (https://go.dev/s/generatedcode) is left out. That's gqlgen's
# internal/gql/generated today. Its code is rewritten from schema.graphql on
# every `go generate`, and is tested through the resolvers and the API tests
# rather than line by line.

require "open3"
require "tmpdir"
require_relative "error"

module Humhive
  class GoCover
    # Go's marker for a generated file, before the package clause.
    GENERATED = %r{\A// Code generated .* DO NOT EDIT\.\z}
    BRANCHES = %r{^Branch coverage: (\d+)/(\d+)$}
    # The build tags of the end-to-end test build (D29), measured besides
    # the normal build.
    TAGS = %w[e2e].freeze
    # The quality suite's directory (ADR 0026), left out of the statement
    # run and the measured packages.
    QUALITY = "quality"

    # files are the package's Go files in a build, and tests its test files.
    Package = Data.define(:import_path, :dir, :files, :tests)

    # root is the Go module's directory. go runs through open3 (Open3, or a
    # fake in the specs).
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      plain_all = packages
      plain = measured(plain_all)
      fail! "no Go packages to measure in #{@root}" if plain.empty?
      tagged_all = packages(TAGS)
      tagged = measured(tagged_all)
      check_statements([[[], plain_all, plain], [TAGS, tagged_all, tagged]])
      check_branches(plain, tagged)
      @out.puts "go coverage: 100% of statements and branches, with and without -tags #{TAGS.join(',')}"
    end

    # The module's packages with Go files in the build with tags, less the
    # quality suite's and the generated ones.
    def measured_packages(tags = []) = measured(packages(tags))

    # The module's packages in the build with tags, test-only ones included,
    # less the quality suite's.
    def packages(tags = [])
      format = "{{.ImportPath}}\t{{.Dir}}\t{{join .GoFiles \",\"}}\t{{join .TestGoFiles \",\"}},{{join .XTestGoFiles \",\"}}"
      listing = go!("list", *tag_flags(tags), "-f", format, "./...")
      listing.lines(chomp: true).reject(&:empty?).filter_map do |line|
        import_path, dir, files, tests = line.split("\t", 4)
        next if quality?(dir)

        Package.new(import_path, dir, files.to_s.split(","), tests.to_s.split(",").reject(&:empty?).sort)
      end
    end

    # Whether the package directory is the quality suite's or below it, both
    # sides resolved through symlinks as in relative.
    def quality?(dir)
      dir = File.realpath(dir) if File.directory?(dir)
      quality = File.join(File.realpath(@root), QUALITY)
      dir == quality || dir.start_with?(File.join(quality, ""))
    end

    # Whether the Go file at path has the generated-code header before its
    # package clause.
    def generated?(path)
      File.foreach(path, chomp: true) do |line|
        return true if line.match?(GENERATED)
        return false if line.start_with?("package ")
      end
      false
    end

    # Statements covered and in all, and the uncovered blocks, from a
    # coverage profile. A block listed more than once (by several test
    # binaries) counts once, covered if any run covered it.
    def self.statements(profile)
      blocks = {}
      profile.each_line(chomp: true) do |line|
        next if line.start_with?("mode:") || line.empty?

        block, statements, count = line.split
        covered = blocks.dig(block, :covered) || count.to_i.positive?
        blocks[block] = { statements: statements.to_i, covered: covered }
      end
      total = blocks.values.sum { |b| b[:statements] }
      covered = blocks.values.select { |b| b[:covered] }.sum { |b| b[:statements] }
      [covered, total, blocks.reject { |_, b| b[:covered] }.keys]
    end

    private

    # The packages with non-test Go files that aren't all generated.
    def measured(packages)
      packages.reject { |package| package.files.empty? || package.files.all? { |file| generated?(File.join(package.dir, file)) } }
    end

    # builds are [tags, the packages whose tests run, the measured packages].
    def check_statements(builds)
      Dir.mktmpdir("humhive-cover") do |tmp|
        profiles = builds.each_with_index.map do |(tags, packages, measuring), i|
          profile = File.join(tmp, "cover#{i}.out")
          coverpkg = measuring.map(&:import_path).join(",")
          go!("test", *tag_flags(tags), "-coverpkg=#{coverpkg}", "-coverprofile=#{profile}", *packages.map(&:import_path))
          File.read(profile)
        end
        covered, total, uncovered = self.class.statements(profiles.join("\n"))
        @out.puts "statements: #{covered}/#{total}"
        unless covered == total
          fail! "statement coverage is #{covered}/#{total}, want 100%; not covered:\n  #{uncovered.join("\n  ")}"
        end
      end
    end

    # Runs gobco on each package in the normal build, and again with the tags
    # where its files differ (or it's only in the tagged build), the runs
    # adding up through one stats file per package.
    def check_branches(plain, tagged)
      covered = total = 0
      untagged = plain.to_h { |package| [package.import_path, package] }
      with_tags = tagged.to_h { |package| [package.import_path, package] }
      Dir.mktmpdir("humhive-gobco") do |tmp|
        (plain + tagged).uniq(&:import_path).each_with_index do |package, i|
          rel = "./#{relative(package.dir)}"
          stats = File.join(tmp, "#{i}.json")
          builds = []
          builds << [] if untagged.key?(package.import_path)
          builds << TAGS if with_tags.key?(package.import_path) && with_tags[package.import_path] != untagged[package.import_path]
          output = builds.map { |tags| go!("tool", "gobco", "-branch", "-stats", stats, *gobco_tag_flags(tags), rel) }.last
          match = output.match(BRANCHES)
          fail! "gobco printed no branch coverage for #{rel}:\n#{output}" unless match
          hit, all = match.captures.map(&:to_i)
          @out.puts "branches: #{hit}/#{all} in #{package.import_path}#{" (with -tags #{TAGS.join(',')} too)" if builds.size > 1}"
          fail! "branch coverage in #{rel} is #{hit}/#{all}, want 100%:\n#{output}" unless hit == all
          covered += hit
          total += all
        end
      end
      @out.puts "branches: #{covered}/#{total}"
    end

    def tag_flags(tags) = tags.empty? ? [] : ["-tags=#{tags.join(',')}"]

    # gobco passes -test's option on to go test.
    def gobco_tag_flags(tags) = tags.empty? ? [] : ["-test", "-tags=#{tags.join(',')}"]

    # dir relative to the module root, as gobco takes it. go list reports
    # physical directories, so both sides are resolved through symlinks.
    def relative(dir)
      root = File.realpath(@root)
      dir = File.realpath(dir)
      return "." if dir == root

      rel = dir.delete_prefix(File.join(root, ""))
      fail! "package directory #{dir} isn't inside the module at #{root}" if rel == dir
      rel
    end

    # Runs go with args in the module, failing with its output if it fails.
    def go!(*args)
      output, ok = capture("go", *args)
      fail! "go #{args.join(' ')} failed:\n#{output}" unless ok
      output
    end

    # Runs in the module's physical directory, with PWD to match: go trusts an
    # inherited PWD that names the same directory, so through a symlink it
    # would report the symlinked path while gobco, which copies the module,
    # resolves the real one, and they'd disagree about where files are.
    def capture(*command)
      root = File.realpath(@root)
      output, status = @open3.capture2e({ "PWD" => root }, *command, chdir: root)
      [output, status.success?]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
