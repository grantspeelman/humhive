# The check behind `rake flutter:cover` (rakelib/flutter.rake): the Flutter
# store page's widget and unit tests (frontend/test/) cover 100% of the lines
# in its hand-written code (D7 in plans/first-workflow-skeleton.md).
#
# It runs `flutter test --coverage` in frontend/ and reads the LCOV report it
# writes (coverage/lcov.info), counting each DA (line, hits) record.
#
# Measured: every Dart file under lib/ except generated ones. A file counts
# as generated only if it is named *.graphql.dart (graphql_codegen's output,
# from lib/graphql/*.graphql and schema.graphql) or *.g.dart (build_runner's
# usual suffix) AND starts with build_runner's marker comment,
# "// GENERATED CODE - DO NOT MODIFY BY HAND" (frontend/build.yaml sets it
# for graphql_codegen). Their code is rewritten on every
# `dart run build_runner build`, and is tested through the adapters that use
# it rather than line by line.
#
# Every measured file must appear in the report, with all its lines hit. The
# Dart VM only reports files a test loaded, so the run adds one more test
# file, written to .dart_tool/humhive_cover/ (ignored by git) and removed
# after, that imports every measured library (`part of` files can't be
# imported on their own; they come with their library). A measured file
# still missing from the report counts as uncovered: that includes a file
# with no executable code (only abstract interfaces, say), so put such
# declarations beside code that uses them. A measured file that mentions
# coverage:ignore (Flutter honours ignore-line, ignore-start/-end and
# ignore-file comments) fails the check, so nothing can opt out.

require "fileutils"
require "open3"
require_relative "error"

module Humhive
  class FlutterCover
    # Generated files: left out of the measure when they have both.
    GENERATED_SUFFIXES = %w[.graphql.dart .g.dart].freeze
    GENERATED_MARKER = "// GENERATED CODE - DO NOT MODIFY BY HAND"
    IGNORE = "coverage:ignore"
    # The extra test that loads every measured file, relative to the project,
    # in a directory of its own that the run removes.
    LOADER_DIR = ".dart_tool/humhive_cover"
    LOADER = "#{LOADER_DIR}/load_all_test.dart"
    REPORT = "coverage/lcov.info"

    # root is the Flutter project's directory. run(*command) returns the
    # command's combined output and whether it succeeded; specs pass a fake.
    def initialize(root:, out: $stdout, run: method(:capture))
      @root = root
      @out = out
      @run = run
    end

    def run
      files = measured_files
      fail! "no Dart files to measure in #{File.join(@root, 'lib')}" if files.empty?

      ignoring = files.select { |path| File.read(File.join(@root, path)).include?(IGNORE) }
      unless ignoring.empty?
        fail! "#{IGNORE} isn't allowed; remove it from:\n  #{ignoring.join("\n  ")}"
      end

      report = test_with_coverage(files)
      lines = self.class.lines(report).select { |path, _| files.include?(path) }
      missing = files - lines.keys
      covered, total, uncovered = self.class.tally(lines)
      uncovered += missing.map { |path| "#{path}: not in the coverage report (no test loaded it, or it has no executable code)" }
      @out.puts "lines: #{covered}/#{total} in #{lines.size} of #{files.size} files"
      fail! "the coverage report has no lines for the measured files" if total.zero?
      unless covered == total && missing.empty?
        fail! "line coverage is #{covered}/#{total}, want 100% of every file; not covered:\n  #{uncovered.join("\n  ")}"
      end
      @out.puts "flutter coverage: 100% of lines"
    end

    # The Dart files under lib/ to measure, relative to the project (as LCOV
    # names them), sorted: every one but the generated ones.
    def measured_files
      Dir.glob("lib/**/*.dart", base: @root).sort.reject { |path| generated?(path) }
    end

    # Whether the file at path (relative to the project) is generated: it has
    # a generated suffix and starts with the marker, before any code.
    def generated?(path)
      return false unless GENERATED_SUFFIXES.any? { |suffix| path.end_with?(suffix) }

      File.foreach(File.join(@root, path), chomp: true) do |line|
        return true if line.strip == GENERATED_MARKER
        return false unless line.strip.empty? || line.start_with?("//")
      end
      false
    end

    # The lines LCOV reports for each file: { "lib/a.dart" => { 3 => 1, 4 => 0 } }.
    # A line reported twice counts as covered if either report covered it.
    def self.lines(report)
      files = {}
      current = nil
      report.each_line(chomp: true) do |line|
        if line.start_with?("SF:")
          current = files[line.delete_prefix("SF:")] ||= {}
        elsif line == "end_of_record"
          current = nil
        elsif current && (data = line.match(/\ADA:(\d+),(\d+)/))
          number, hits = data.captures.map(&:to_i)
          current[number] = (current[number] || 0) + hits
        end
      end
      files
    end

    # Lines covered and in all, and each file's uncovered lines as
    # "lib/a.dart: 4, 7-9".
    def self.tally(files)
      covered = total = 0
      uncovered = []
      files.sort.each do |path, lines|
        total += lines.size
        covered += lines.count { |_, hits| hits.positive? }
        missed = lines.select { |_, hits| hits.zero? }.keys.sort
        uncovered << "#{path}: #{ranges(missed)}" unless missed.empty?
      end
      [covered, total, uncovered]
    end

    # 4, 7, 8, 9 as "4, 7-9".
    def self.ranges(numbers)
      numbers.slice_when { |a, b| b != a + 1 }
             .map { |run| run.size == 1 ? run.first.to_s : "#{run.first}-#{run.last}" }
             .join(", ")
    end
    private_class_method :ranges

    private

    # Runs the tests, with the loader, and returns the LCOV report. A report
    # left from an earlier run is removed first, so it can't be read instead.
    def test_with_coverage(files)
      report = File.join(@root, REPORT)
      FileUtils.rm_f(report)
      libraries = files.reject { |path| part?(File.join(@root, path)) }
      loader = File.join(@root, LOADER)
      FileUtils.mkdir_p(File.dirname(loader))
      File.write(loader, self.class.loader_source(package_name, libraries))
      begin
        output, ok = @run.call("flutter", "test", "--coverage", "test", LOADER)
      ensure
        FileUtils.rm_rf(File.join(@root, LOADER_DIR))
      end
      fail! "flutter test failed:\n#{output}" unless ok
      fail! "flutter test wrote no #{REPORT}:\n#{output}" unless File.file?(report)
      File.read(report)
    end

    # A test file that imports each of files (under lib/) and runs no tests.
    def self.loader_source(package, files)
      imports = files.each_with_index.map do |path, i|
        "import 'package:#{package}/#{path.delete_prefix('lib/')}' as lib#{i};"
      end
      <<~DART
        // Written by rake flutter:cover, which removes it after the run: it
        // loads every measured file, so one no test imports still counts.
        // ignore_for_file: unused_import
        #{imports.join("\n")}

        void main() {}
      DART
    end

    # The package's name, from the `name:` line of its pubspec.yaml.
    def package_name
      pubspec = File.join(@root, "pubspec.yaml")
      fail! "no pubspec.yaml in #{@root}" unless File.file?(pubspec)
      name = File.foreach(pubspec).lazy.map { |line| line[/\Aname:\s*(\w+)/, 1] }.find(&:itself)
      fail! "pubspec.yaml in #{@root} has no name" unless name
      name
    end

    def part?(path)
      File.foreach(path).any? { |line| line.match?(/\A\s*part\s+of\b/) }
    end

    # Runs in the project's directory.
    def capture(*command)
      output, status = Open3.capture2e(*command, chdir: @root)
      [output, status.success?]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
