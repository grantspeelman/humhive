# The check behind `rake flutter:cover` (rakelib/flutter.rake): the Flutter
# store page's widget and unit tests (frontend/test/) cover 100% of the lines
# in its hand-written code (D7 in plans/first-workflow-skeleton.md).
#
# It runs `flutter test --coverage` in frontend/ and reads the LCOV report it
# writes (coverage/lcov.info), counting each DA (line, hits) record.
#
# Measured: every Dart file under lib/ except generated ones, which are files
# named *.graphql.dart (graphql_codegen's output, from lib/graphql/*.graphql
# and schema.graphql) or *.g.dart (build_runner's usual suffix). Their code is
# rewritten on every `dart run build_runner build`, and is tested through the
# adapters that use it rather than line by line.
#
# The Dart VM only reports files a test loaded, so a file no test imports
# would be missing rather than uncovered. To catch that, the run adds one
# more test file, written to .dart_tool/ (ignored by git) and removed after,
# that imports every measured file. A file that still has no lines in the
# report has no executable code (say, only abstract interfaces), which is
# fine. `part of` files can't be imported on their own and come with their
# library.

require "fileutils"
require "open3"
require_relative "error"

module Humhive
  class FlutterCover
    # Generated files: left out of the measure.
    GENERATED = %w[.graphql.dart .g.dart].freeze
    # The extra test that loads every measured file, relative to the project.
    LOADER = ".dart_tool/humhive_cover/load_all_test.dart"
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

      report = test_with_coverage(files)
      lines = self.class.lines(report).select { |path, _| files.include?(path) }
      covered, total, uncovered = self.class.tally(lines)
      @out.puts "lines: #{covered}/#{total}"
      unless covered == total
        fail! "line coverage is #{covered}/#{total}, want 100%; not covered:\n  #{uncovered.join("\n  ")}"
      end
      @out.puts "flutter coverage: 100% of lines"
    end

    # The Dart files under lib/ to measure, relative to the project (as LCOV
    # names them), sorted: not generated, not `part of` another library.
    def measured_files
      Dir.glob("lib/**/*.dart", base: @root).sort.reject do |path|
        generated?(path) || part?(File.join(@root, path))
      end
    end

    def generated?(path) = GENERATED.any? { |suffix| path.end_with?(suffix) }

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
      loader = File.join(@root, LOADER)
      FileUtils.mkdir_p(File.dirname(loader))
      File.write(loader, self.class.loader_source(package_name, files))
      begin
        output, ok = @run.call("flutter", "test", "--coverage", "test", LOADER)
      ensure
        FileUtils.rm_f(loader)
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
