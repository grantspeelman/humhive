require_relative "../spec_helper"
require_relative "../../lib/humhive/flutter_cover"
require "stringio"

describe Humhive::FlutterCover do
  # A fake `flutter`: on `flutter test`, records the command and the loader
  # test it was given, then writes the report (unless it's nil) and answers
  # with the output and success it was set up with.
  class FakeFlutter
    attr_reader :commands, :loader
    attr_accessor :report, :ok

    def initialize(root)
      @root = root
      @commands = []
      @ok = true
    end

    def call(*command)
      @commands << command
      @loader = File.read(File.join(@root, command.last))
      if report
        FileUtils.mkdir_p(File.join(@root, "coverage"))
        File.write(File.join(@root, "coverage/lcov.info"), report)
      end
      [ok ? "All tests passed!" : "Some tests failed.", ok]
    end
  end

  let(:flutter) { FakeFlutter.new(dir) }
  let(:out) { StringIO.new }
  let(:cover) { Humhive::FlutterCover.new(root: dir, out: out, run: flutter) }

  before do
    write("pubspec.yaml", "# The app.\nname: store\ndescription: x\n")
    write("lib/main.dart", "void main() {}\n")
    write("lib/src/page.dart", "class Page {}\n")
    write("lib/graphql/apps.graphql.dart", "// generated\n")
    write("lib/src/model.g.dart", "// generated\n")
  end

  def record(path, lines)
    "SF:#{path}\n#{lines.map { |n, hits| "DA:#{n},#{hits}" }.join("\n")}\nLF:#{lines.size}\nend_of_record\n"
  end

  describe "measured_files" do
    it "takes the Dart files under lib/, less generated and part files" do
      write("lib/src/piece.dart", "part of 'page.dart';\n")
      write("lib/README.md", "not Dart\n")

      _(cover.measured_files).must_equal %w[lib/main.dart lib/src/page.dart]
    end
  end

  describe ".lines" do
    it "reads each file's lines, summing hits for a line reported twice" do
      report = record("lib/a.dart", 1 => 0, 2 => 3) + record("lib/b.dart", 5 => 0) +
               record("lib/a.dart", 1 => 1)

      _(Humhive::FlutterCover.lines(report)).must_equal(
        "lib/a.dart" => { 1 => 1, 2 => 3 }, "lib/b.dart" => { 5 => 0 }
      )
    end

    it "reads DA records that carry a checksum" do
      _(Humhive::FlutterCover.lines("SF:lib/a.dart\nDA:3,2,abc123\nend_of_record\n"))
        .must_equal("lib/a.dart" => { 3 => 2 })
    end
  end

  describe ".tally" do
    it "counts lines and lists each file's uncovered ones as ranges" do
      files = {
        "lib/b.dart" => { 1 => 1, 2 => 0 },
        "lib/a.dart" => { 4 => 0, 7 => 0, 8 => 0, 9 => 0, 10 => 2 }
      }

      _(Humhive::FlutterCover.tally(files)).must_equal [2, 7, ["lib/a.dart: 4, 7-9", "lib/b.dart: 2"]]
    end
  end

  describe ".loader_source" do
    it "imports each file through the package, with its own prefix" do
      source = Humhive::FlutterCover.loader_source("store", %w[lib/main.dart lib/src/page.dart])

      _(source).must_include "import 'package:store/main.dart' as lib0;"
      _(source).must_include "import 'package:store/src/page.dart' as lib1;"
      _(source).must_include "void main() {}"
    end
  end

  describe "run" do
    it "passes at 100% of the measured lines, ignoring generated files" do
      flutter.report = record("lib/main.dart", 1 => 1) + record("lib/src/page.dart", 1 => 2, 2 => 1) +
                       record("lib/graphql/apps.graphql.dart", 1 => 0, 2 => 0)

      cover.run

      _(out.string).must_include "lines: 3/3"
      _(out.string).must_include "100% of lines"
      _(flutter.commands).must_equal [["flutter", "test", "--coverage", "test", Humhive::FlutterCover::LOADER]]
      _(flutter.loader).must_include "import 'package:store/src/page.dart'"
      _(flutter.loader).wont_include "apps.graphql.dart"
      _(File.exist?(File.join(dir, Humhive::FlutterCover::LOADER))).must_equal false
    end

    it "fails below 100%, naming the uncovered lines" do
      flutter.report = record("lib/main.dart", 1 => 1) + record("lib/src/page.dart", 1 => 0, 2 => 0, 3 => 1)

      error = _ { cover.run }.must_raise Humhive::Error
      _(error.message).must_include "line coverage is 2/4"
      _(error.message).must_include "lib/src/page.dart: 1-2"
    end

    it "fails when the tests fail, and still removes the loader" do
      flutter.ok = false

      error = _ { cover.run }.must_raise Humhive::Error
      _(error.message).must_include "flutter test failed"
      _(error.message).must_include "Some tests failed."
      _(File.exist?(File.join(dir, Humhive::FlutterCover::LOADER))).must_equal false
    end

    it "doesn't read a report left by an earlier run" do
      write("coverage/lcov.info", record("lib/main.dart", 1 => 1))

      error = _ { cover.run }.must_raise Humhive::Error
      _(error.message).must_include "wrote no coverage/lcov.info"
    end

    it "fails when there's nothing to measure" do
      FileUtils.rm_rf(File.join(dir, "lib"))

      error = _ { cover.run }.must_raise Humhive::Error
      _(error.message).must_include "no Dart files to measure"
    end

    it "fails without a package name" do
      write("pubspec.yaml", "description: x\n")

      error = _ { cover.run }.must_raise Humhive::Error
      _(error.message).must_include "has no name"
    end
  end

  it "runs real commands in the project directory" do
    output, ok = Humhive::FlutterCover.new(root: dir).send(:capture, "pwd")

    _(ok).must_equal true
    _(File.realpath(output.chomp)).must_equal File.realpath(dir)
  end
end
