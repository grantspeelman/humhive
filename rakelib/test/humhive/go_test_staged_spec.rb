require_relative "../spec_helper"
require_relative "../../lib/humhive/go_test_staged"
require "open3"
require "stringio"

describe Humhive::GoTestStaged do
  # A fake `go list -e`: answers with a line per package argument, its
  # directory and the counts of its Go, test and external test files
  # (counts[dir], "1 0 0" by default). A directory go doesn't find gets an
  # empty Dir, as go list -e gives it. Records every command.
  class FakeGoList
    attr_reader :commands, :counts
    attr_accessor :ok

    def initialize(root)
      @root = root
      @commands = []
      @counts = {}
      @ok = true
    end

    def call(*command)
      @commands << command
      return ["go list broke", false] unless ok

      lines = command.drop(5).map do |arg|
        dir = arg.delete_prefix("./")
        path = File.join(@root, dir)
        File.directory?(path) ? "#{File.expand_path(path)}\t#{counts.fetch(dir, '1 0 0')}\n" : "\t0 0 0\n"
      end
      [lines.join, true]
    end
  end

  let(:out) { StringIO.new }
  let(:commands) { [] }
  let(:staged) { [] }
  let(:go_list) { FakeGoList.new(dir) }
  let(:runner) { ->(*command) { commands << command && true } }
  let(:check) { Humhive::GoTestStaged.new(root: dir, out: out, staged: -> { staged }, capture: go_list, run: runner) }

  describe "run" do
    before do
      write("main.go", "package main\n")
      write("internal/core/core.go", "package core\n")
      write("internal/web/web.go", "package web\n")
      write("features/features_test.go", "package features\n")
    end

    it "tests the packages with staged Go files, each once" do
      staged.replace(%w[internal/web/web.go internal/core/core.go internal/core/core_test.go])
      check.run
      _(go_list.commands).must_equal [["go", "list", "-e", "-f", Humhive::GoTestStaged::LIST_FORMAT, "./internal/core", "./internal/web"]]
      _(commands).must_equal [%w[go test ./internal/core ./internal/web]]
      _(out.string).must_equal "go test ./internal/core ./internal/web\n"
    end

    it "tests the root package for a Go file at the root" do
      staged.replace(%w[main.go])
      check.run
      _(commands).must_equal [%w[go test .]]
    end

    it "tests features/ for a staged feature file" do
      staged.replace(%w[features/apps.feature])
      go_list.counts["features"] = "0 1 0"
      check.run
      _(commands).must_equal [%w[go test ./features]]
    end

    it "runs nothing and succeeds when no staged file maps to a package" do
      staged.replace(%w[README.md go.mod docs/apps.feature spikes/packaging/main.go internal/core/testdata/x.go])
      check.run
      _(go_list.commands).must_be_empty
      _(commands).must_be_empty
      _(out.string).must_equal "go test: no staged Go packages\n"
    end

    it "skips a directory that's gone" do
      staged.replace(%w[internal/gone/gone.go internal/core/core.go])
      check.run
      _(go_list.commands.first.last).must_equal "./internal/core"
      _(commands).must_equal [%w[go test ./internal/core]]
    end

    it "skips a directory with no Go files in the plain build" do
      # Left with only ignored (_x.go) or e2e-tagged files, say.
      staged.replace(%w[internal/web/web.go internal/core/core.go])
      go_list.counts["internal/web"] = "0 0 0"
      check.run
      _(commands).must_equal [%w[go test ./internal/core]]
    end

    it "runs nothing when go list finds no packages to test" do
      staged.replace(%w[internal/web/web.go])
      go_list.counts["internal/web"] = "0 0 0"
      check.run
      _(commands).must_be_empty
      _(out.string).must_equal "go test: no staged Go packages\n"
    end

    it "fails when go list fails" do
      staged.replace(%w[internal/core/core.go])
      go_list.ok = false
      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: go list failed:\ngo list broke"
    end

    it "fails when go test fails" do
      staged.replace(%w[internal/core/core.go])
      failing = Humhive::GoTestStaged.new(root: dir, out: out, staged: -> { staged }, capture: go_list, run: ->(*) { false })
      error = _ { failing.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: go test ./internal/core"
    end

    it "fails when go can't be run" do
      staged.replace(%w[internal/core/core.go])
      missing = Humhive::GoTestStaged.new(root: dir, out: out, staged: -> { staged }, capture: go_list, run: ->(*) { nil })
      _ { missing.run }.must_raise Humhive::Error
    end
  end

  describe "candidates" do
    def candidates(*paths) = Humhive::GoTestStaged.candidates(paths)

    it "leaves out what go leaves out of the module" do
      _(candidates("spikes/x/a.go", "a/testdata/b.go", "a/_old/c.go", "a/.hidden/d.go")).must_be_empty
    end

    it "keeps a directory whose own name only starts like an ignored one" do
      _(candidates("_x.go", "testdata.go", "a/testdatax/b.go")).must_equal %w[. a/testdatax]
    end

    it "takes feature files in features/ only" do
      _(candidates("features/a.feature", "features/sub/b.feature", "e2e/c.feature", "features/README.md")).must_equal %w[features]
    end
  end

  describe "the staged files from git" do
    def git(*args)
      output, status = Open3.capture2e("git", *args, chdir: dir)
      raise output unless status.success?
    end

    it "lists added, changed, deleted and both sides of renamed files" do
      git("init", "-q")
      git("config", "user.email", "spec@example.com")
      git("config", "user.name", "spec")
      write("a/a.go", "package a\n")
      write("a/keep.go", "package a\n")
      write("b/b.go", "package b\nvar X = 1\n")
      write("c/c.go", "package c\n")
      git("add", ".")
      git("-c", "commit.gpgsign=false", "commit", "-q", "-m", "start")
      write("b/b.go", "package b\nvar X = 2\n")
      FileUtils.mkdir_p(File.join(dir, "d"))
      git("mv", "a/a.go", "d/a.go")
      git("rm", "-q", "c/c.go")
      write("e/new file.go", "package e\n")
      git("add", ".")

      # c/ is gone after the deletion; a/ keeps a Go file after the move.
      real = Humhive::GoTestStaged.new(root: dir, out: out, capture: go_list, run: runner)
      real.run
      _(commands).must_equal [%w[go test ./a ./b ./d ./e]]
    end
  end
end
