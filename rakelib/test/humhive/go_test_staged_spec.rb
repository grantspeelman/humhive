require_relative "../spec_helper"
require_relative "../../lib/humhive/go_test_staged"
require "open3"
require "stringio"

describe Humhive::GoTestStaged do
  let(:out) { StringIO.new }
  let(:staged) { [] }
  let(:counts) { {} }
  let(:open3) do
    FakeOpen3.new
      .on("git", "diff") { staged.map { |path| "#{path}\0" }.join }
      .on("go", "list") { |call| go_list(call.command.drop(5)) }
      .on("go", "test", output: "ok  \texample.com/m/internal/core\t0.1s\n")
  end
  let(:check) { Humhive::GoTestStaged.new(root: dir, out: out, open3: open3) }

  # What `go list -e` answers: a line per package argument, its directory
  # and the counts of its Go, test and external test files (counts[dir],
  # "1 0 0" by default). A directory go doesn't find gets an empty Dir.
  def go_list(args)
    args.map do |arg|
      rel = arg.delete_prefix("./")
      path = File.join(dir, rel)
      File.directory?(path) ? "#{File.expand_path(path)}\t#{counts.fetch(rel, '1 0 0')}\n" : "\t0 0 0\n"
    end.join
  end

  def go_lists = open3.commands.select { |c| c.first(2) == %w[go list] }
  def go_tests = open3.calls.select { |c| c.command.first(2) == %w[go test] }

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
      _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
        [:capture2e, %w[git diff --cached --name-only --no-renames -z], { chdir: dir }],
        [:capture2e, ["go", "list", "-e", "-f", Humhive::GoTestStaged::LIST_FORMAT, "./internal/core", "./internal/web"],
         { chdir: dir }],
        [:popen2e, %w[go test ./internal/core ./internal/web], { chdir: dir }]
      ]
      _(out.string).must_equal "go test ./internal/core ./internal/web\nok  \texample.com/m/internal/core\t0.1s\n"
    end

    it "tests the root package for a Go file at the root" do
      staged.replace(%w[main.go])
      check.run
      _(go_tests.map(&:command)).must_equal [%w[go test .]]
    end

    it "tests features/ for a staged feature file" do
      staged.replace(%w[features/apps.feature])
      counts["features"] = "0 1 0"
      check.run
      _(go_tests.map(&:command)).must_equal [%w[go test ./features]]
    end

    it "tests quality/ for a staged quality scenario" do
      write("quality/quality_test.go", "package quality\n")
      staged.replace(%w[quality/store_api.feature])
      counts["quality"] = "0 1 0"
      check.run
      _(go_tests.map(&:command)).must_equal [%w[go test -count=1 ./quality]]
    end

    it "tests quality/ uncached in a run of its own, after the other packages" do
      write("quality/quality_test.go", "package quality\n")
      staged.replace(%w[internal/web/web.go quality/store_test.go])
      check.run
      _(go_tests.map(&:command)).must_equal [%w[go test ./internal/web], %w[go test -count=1 ./quality]]
    end

    it "stops before quality/ when the other packages fail" do
      write("quality/quality_test.go", "package quality\n")
      staged.replace(%w[internal/web/web.go quality/store_test.go])
      open3.on("go", "test", status: 1)
      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: go test ./internal/web"
      _(go_tests.map(&:command)).must_equal [%w[go test ./internal/web]]
    end

    it "runs nothing and succeeds when no staged file maps to a package" do
      staged.replace(%w[README.md go.mod docs/apps.feature internal/core/testdata/x.go])
      check.run
      _(open3.commands).must_equal [%w[git diff --cached --name-only --no-renames -z]]
      _(out.string).must_equal "go test: no staged Go packages\n"
    end

    it "skips a directory that's gone" do
      staged.replace(%w[internal/gone/gone.go internal/core/core.go])
      check.run
      _(go_lists.first.last).must_equal "./internal/core"
      _(go_tests.map(&:command)).must_equal [%w[go test ./internal/core]]
    end

    it "skips a directory with no Go files in the plain build" do
      # Left with only ignored (_x.go) or e2e-tagged files, say.
      staged.replace(%w[internal/web/web.go internal/core/core.go])
      counts["internal/web"] = "0 0 0"
      check.run
      _(go_tests.map(&:command)).must_equal [%w[go test ./internal/core]]
    end

    it "runs nothing when go list finds no packages to test" do
      staged.replace(%w[internal/web/web.go])
      counts["internal/web"] = "0 0 0"
      check.run
      _(go_tests).must_be_empty
      _(out.string).must_equal "go test: no staged Go packages\n"
    end

    it "fails when go list fails" do
      staged.replace(%w[internal/core/core.go])
      open3.on("go", "list", output: "go list broke", status: 1)
      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: go list failed:\ngo list broke"
    end

    it "fails when go test fails" do
      staged.replace(%w[internal/core/core.go])
      open3.on("go", "test", output: "--- FAIL: TestX\nFAIL\n", status: 1)
      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: go test ./internal/core"
      _(out.string).must_equal "go test ./internal/core\n--- FAIL: TestX\nFAIL\n"
    end

    it "fails when go test can't be started" do
      staged.replace(%w[internal/core/core.go])
      open3.on("go", "test") { raise Errno::ENOENT, "go" }
      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: go test ./internal/core"
    end

    it "fails when git diff fails, with its output" do
      open3.on("git", "diff", output: "fatal: not a git repository", status: 128)
      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: git diff --cached failed:\nfatal: not a git repository"
      _(go_lists).must_be_empty
    end

    it "splits git's -z output, keeping paths with spaces and other characters whole" do
      # Without -z, git would quote the second path ("internal/caf\303\251/y.go").
      write("internal/odd dir/x.go", "package odd\n")
      write("internal/café/y.go", "package cafe\n")
      open3.on("git", "diff", output: "internal/odd dir/x.go\0internal/café/y.go\0")
      check.run
      _(go_tests.map(&:command)).must_equal [["go", "test", "./internal/café", "./internal/odd dir"]]
    end
  end

  describe "candidates" do
    def candidates(*paths) = Humhive::GoTestStaged.candidates(paths)

    it "leaves out what go leaves out of the module" do
      _(candidates("a/testdata/b.go", "a/_old/c.go", "a/.hidden/d.go")).must_be_empty
    end

    it "keeps a directory whose own name only starts like an ignored one" do
      _(candidates("_x.go", "testdata.go", "a/testdatax/b.go")).must_equal %w[. a/testdatax]
    end

    it "takes feature files in features/ and quality/ only" do
      _(candidates("features/a.feature", "features/sub/b.feature", "e2e/c.feature", "features/README.md",
                   "quality/d.feature", "quality/README.md")).must_equal %w[features quality]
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

      # Real git, through the fake. c/ is gone after the deletion; a/ keeps
      # a Go file after the move.
      open3.on("git") do |call|
        output, status = Open3.capture2e(*call.command, **call.options)
        [output, status]
      end
      check.run
      _(go_tests.map(&:command)).must_equal [%w[go test ./a ./b ./d ./e]]
    end
  end
end
