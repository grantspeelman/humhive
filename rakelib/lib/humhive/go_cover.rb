# The checks behind `rake go:cover` (rakelib/go.rake): the root Go module's
# tests reach 100% of statements and 100% of branches (D7 in
# plans/first-workflow-skeleton.md).
#
# Statements: one `go test -coverpkg=<measured packages> ./...` run, so a
# package's code counts when any package's tests reach it, the godog
# scenarios in features/ included. The profile is read here rather than
# through `go tool cover -func`, whose rounded total shows 99.96% as 100.0%.
#
# Branches: gobco in branch mode (`go tool gobco -branch`, pinned in go.mod's
# tool block), once per measured package. gobco instruments one package at a
# time and counts only that package's own tests, so every package needs its
# own tests to reach each branch; the godog scenarios don't count here.
# gobco exits 0 below 100%, so its "Branch coverage: n/m" line is read.
#
# Measured packages: every package in the module (`go list ./...`, which
# leaves out the nested modules under spikes/) with Go files, except
# generated ones: a package whose non-test Go files all carry Go's
# "// Code generated ... DO NOT EDIT." header (https://go.dev/s/generatedcode)
# is left out. That's gqlgen's internal/gql/generated today. Its code is
# rewritten from schema.graphql on every `go generate`, and is tested
# through the resolvers and the API tests rather than line by line.

require "open3"
require "tmpdir"
require_relative "error"

module Humhive
  class GoCover
    # Go's marker for a generated file, before the package clause.
    GENERATED = %r{\A// Code generated .* DO NOT EDIT\.\z}
    BRANCHES = %r{^Branch coverage: (\d+)/(\d+)$}

    Package = Data.define(:import_path, :dir, :files)

    # root is the Go module's directory. run(*command) returns the command's
    # combined output and whether it succeeded; specs pass a fake.
    def initialize(root:, out: $stdout, run: method(:capture))
      @root = root
      @out = out
      @run = run
    end

    def run
      packages = measured_packages
      fail! "no Go packages to measure in #{@root}" if packages.empty?
      check_statements(packages)
      check_branches(packages)
      @out.puts "go coverage: 100% of statements and branches"
    end

    # The module's packages with Go files, less the generated ones.
    def measured_packages
      listing = go!("list", "-f", "{{.ImportPath}}\t{{.Dir}}\t{{join .GoFiles \",\"}}", "./...")
      listing.lines(chomp: true).reject(&:empty?).filter_map do |line|
        import_path, dir, files = line.split("\t", 3)
        files = files.to_s.split(",")
        next if files.empty?
        next if files.all? { |file| generated?(File.join(dir, file)) }

        Package.new(import_path, dir, files)
      end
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

    def check_statements(packages)
      Dir.mktmpdir("humhive-cover") do |tmp|
        profile = File.join(tmp, "cover.out")
        coverpkg = packages.map(&:import_path).join(",")
        go!("test", "-coverpkg=#{coverpkg}", "-coverprofile=#{profile}", "./...")
        covered, total, uncovered = self.class.statements(File.read(profile))
        @out.puts "statements: #{covered}/#{total}"
        unless covered == total
          fail! "statement coverage is #{covered}/#{total}, want 100%; not covered:\n  #{uncovered.join("\n  ")}"
        end
      end
    end

    def check_branches(packages)
      covered = total = 0
      packages.each do |package|
        rel = "./#{relative(package.dir)}"
        output = go!("tool", "gobco", "-branch", rel)
        match = output.match(BRANCHES)
        fail! "gobco printed no branch coverage for #{rel}:\n#{output}" unless match
        hit, all = match.captures.map(&:to_i)
        @out.puts "branches: #{hit}/#{all} in #{package.import_path}"
        fail! "branch coverage in #{rel} is #{hit}/#{all}, want 100%:\n#{output}" unless hit == all
        covered += hit
        total += all
      end
      @out.puts "branches: #{covered}/#{total}"
    end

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
      output, ok = @run.call("go", *args)
      fail! "go #{args.join(' ')} failed:\n#{output}" unless ok
      output
    end

    # Runs in the module's physical directory, with PWD to match: go trusts an
    # inherited PWD that names the same directory, so through a symlink it
    # would report the symlinked path while gobco, which copies the module,
    # resolves the real one, and they'd disagree about where files are.
    def capture(*command)
      root = File.realpath(@root)
      output, status = Open3.capture2e({ "PWD" => root }, *command, chdir: root)
      [output, status.success?]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
