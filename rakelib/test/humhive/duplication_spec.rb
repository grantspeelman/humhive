require_relative "../spec_helper"
require_relative "../../lib/humhive/duplication"
require "json"
require "stringio"

describe Humhive::Duplication do
  # A fake git and jscpd, for FakeOpen3 to answer with. git rev-parse
  # resolves the names in commits, merge-base answers merge_base, diff
  # answers diff and ls-files untracked (NUL-separated); each git command
  # also writes git_stderr to stderr. jscpd writes report (a list of clones,
  # each [[path, first, last], [path, first, last]]) as its JSON report,
  # unless jscpd_fails. Fails the git subcommands in failing.
  class FakeTools
    attr_reader :open3
    attr_accessor :commits, :merge_base, :diff, :untracked, :report, :jscpd_fails, :no_report, :git_stderr, :failing

    def initialize
      @open3 = FakeOpen3.new.on("git") { |call| git(call.command) }.on("jscpd") { |call| jscpd(call.command) }
      @commits = { "origin/main" => "a" * 40, "HEAD" => "c" * 40 }
      @merge_base = "b" * 40
      @diff = ""
      @untracked = []
      @report = []
      @git_stderr = ""
      @failing = []
    end

    def commands = open3.commands

    def git(command)
      return ["#{command[1]} out\n", 128, "#{command[1]} broke\n"] if failing.include?(command[1])

      if command[1] == "rev-parse"
        sha = commits[command.last.delete_suffix("^{commit}")]
        return sha ? ["#{sha}\n", 0, git_stderr] : ["", 1, git_stderr]
      end

      output = case command[1]
               when "merge-base" then "#{merge_base}\n"
               when "diff" then diff
               when "ls-files" then untracked.map { |path| "#{path}\0" }.join
               when "hash-object" then "4b825dc642cb6eb9a060e54bf8d69288fbee4904\n"
               end
      [output, 0, git_stderr]
    end

    def jscpd(command)
      return ["jscpd: starting\n", 1, "jscpd: boom\n"] if jscpd_fails
      return "nothing written" if no_report

      duplicates = report.map do |(first, second)|
        { "format" => "go", "lines" => first[2] - first[1] + 1, "tokens" => 99,
          "firstFile" => { "name" => first[0], "start" => first[1], "end" => first[2] },
          "secondFile" => { "name" => second[0], "start" => second[1], "end" => second[2] } }
      end
      output = command[command.index("--output") + 1]
      File.write(File.join(output, "jscpd-report.json"), JSON.generate("duplicates" => duplicates, "statistics" => {}))
      ""
    end

    def git_commands = commands.select { |c| c.first == "git" }
  end

  let(:tools) { FakeTools.new }
  let(:out) { StringIO.new }

  def check(base: nil) = Humhive::Duplication.new(root: dir, base: base, out: out, open3: tools.open3)

  # A diff that edits internal/core/service.go lines 140-165.
  def service_diff
    <<~DIFF
      diff --git a/internal/core/service.go b/internal/core/service.go
      index 1111111..2222222 100644
      --- a/internal/core/service.go
      +++ b/internal/core/service.go
      @@ -138,0 +140,26 @@ func (s *Service) Pages() {
      +func addressSlug(name string) string {
    DIFF
  end

  describe ".changed_lines" do
    it "reads each file's added and edited lines from the hunks" do
      diff = <<~DIFF
        diff --git a/a.go b/a.go
        index 1111111..2222222 100644
        --- a/a.go
        +++ b/a.go
        @@ -3 +3 @@ func a() {
        -	x := 1
        +	x := 2
        @@ -10,2 +11,3 @@
        -old
        -old
        +new
        +new
        +new
        @@ -20,4 +21,0 @@
        -gone
        diff --git a/new.go b/new.go
        new file mode 100644
        --- /dev/null
        +++ b/new.go
        @@ -0,0 +1,2 @@
        +package x
        +
        diff --git a/dead.go b/dead.go
        deleted file mode 100644
        --- a/dead.go
        +++ /dev/null
        @@ -1,2 +0,0 @@
        -package x
        -
      DIFF

      _(Humhive::Duplication.changed_lines(diff)).must_equal("a.go" => [3..3, 11..13, 21..22], "new.go" => [1..2])
    end

    it "doesn't take an added line that looks like a header for one" do
      diff = <<~DIFF
        diff --git a/a.txt b/a.txt
        --- a/a.txt
        +++ b/a.txt
        @@ -1,0 +2,2 @@
        +++ b/other.txt
        +@@ -1 +1 @@
      DIFF

      _(Humhive::Duplication.changed_lines(diff)).must_equal("a.txt" => [2..3])
    end

    # git ends a path with a space with a tab, quoted or not (<TAB> here).
    it "reads a renamed file under its new name, a quoted path and one with a space" do
      diff = <<~'DIFF'.gsub("<TAB>", "\t")
        diff --git a/old.go b/new.go
        similarity index 90%
        rename from old.go
        rename to new.go
        --- a/old.go
        +++ b/new.go
        @@ -5 +5 @@
        +x
        diff --git "a/caf\303\251 \"x\".go" "b/caf\303\251 \"x\".go"
        --- "a/caf\303\251 \"x\".go"<TAB>
        +++ "b/caf\303\251 \"x\".go"<TAB>
        @@ -1 +1 @@
        +y
        diff --git a/x y.go b/x y.go
        --- a/x y.go<TAB>
        +++ b/x y.go<TAB>
        @@ -2 +2 @@
        +z
      DIFF

      _(Humhive::Duplication.changed_lines(diff)).must_equal("new.go" => [5..5], "café \"x\".go" => [1..1],
                                                             "x y.go" => [2..2])
    end

    it "counts the two lines that meet where lines were only deleted" do
      diff = <<~DIFF
        diff --git a/a.go b/a.go
        --- a/a.go
        +++ b/a.go
        @@ -1 +0,0 @@
        -top
        @@ -8 +7,0 @@
        -the one line that differed
      DIFF

      _(Humhive::Duplication.changed_lines(diff)).must_equal("a.go" => [1..1, 7..8])
    end

    it "reads lines that aren't UTF-8" do
      diff = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1 @@\n+\xff\xfe\n".b

      _(Humhive::Duplication.changed_lines(diff)).must_equal("a.go" => [1..1])
    end
  end

  describe ".overlapping" do
    let(:found) do
      fragments = [Humhive::Duplication::Fragment.new("a.go", 10, 20), Humhive::Duplication::Fragment.new("b.go", 30, 40)]
      Humhive::Duplication::Clone.new("go", 11, 60, fragments)
    end

    it "keeps a clone with either fragment on a changed line, ends included" do
      {
        { "a.go" => [20..25] } => true,
        { "a.go" => [1..10] } => true,
        { "a.go" => [12..12] } => true,
        { "b.go" => [35..36] } => true,
        { "b.go" => [1..] } => true,
        { "a.go" => [1..9, 21..29] } => false,
        { "b.go" => [41..50] } => false,
        { "c.go" => [1..] } => false,
        {} => false
      }.each do |changes, want|
        _(Humhive::Duplication.overlapping([found], changes).any?).must_equal want, changes.inspect
      end
    end
  end

  describe ".clones" do
    it "reads both fragments of each clone" do
      json = JSON.generate("duplicates" => [{
        "format" => "dart", "lines" => 6, "tokens" => 70,
        "firstFile" => { "name" => "./a.dart", "start" => 1, "end" => 6 },
        "secondFile" => { "name" => "b/c.dart", "start" => 8, "end" => 13 }
      }])

      _(Humhive::Duplication.clones(json)).must_equal [
        Humhive::Duplication::Clone.new("dart", 6, 70, [Humhive::Duplication::Fragment.new("a.dart", 1, 6),
                                                         Humhive::Duplication::Fragment.new("b/c.dart", 8, 13)])
      ]
    end

    it "fails on a report it can't read" do
      ["not json", "{}", %({"duplicates": [{"firstFile": {}}]})].each do |json|
        error = _ { Humhive::Duplication.clones(json) }.must_raise Humhive::Error
        _(error.message).must_include "couldn't read jscpd's report"
      end
    end
  end

  describe "run" do
    it "passes when no clone is on a changed line, with a summary" do
      tools.diff = service_diff
      tools.report = [[["internal/core/a_test.go", 1, 9], ["internal/core/b_test.go", 5, 13]],
                      [["internal/core/service.go", 100, 120], ["internal/core/name.go", 1, 21]]]

      check.run

      _(out.string).must_equal "duplication: 2 clones in the tree, none on the lines changed since bbbbbbbbbbbb, " \
                               "the merge-base of origin/main and HEAD (1 file)\n"
      jscpd = tools.commands.find { |c| c.first == "jscpd" }
      _(jscpd.first(6)).must_equal %w[jscpd --config .jscpd.json --silent --reporters json]
      _(jscpd.last).must_equal "."
    end

    it "fails naming both places of a clone on a changed line" do
      tools.diff = service_diff
      tools.report = [[["internal/core/name.go", 52, 77], ["internal/core/service.go", 144, 169]],
                      [["internal/core/a_test.go", 1, 9], ["internal/core/b_test.go", 5, 13]]]

      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_include "FAIL: 1 clone has a fragment on lines changed since bbbbbbbbbbbb, " \
                                    "the merge-base of origin/main and HEAD"
      _(error.message).must_include "\n  internal/core/name.go:52-77 and internal/core/service.go:144-169 (changed) " \
                                    "(go, 26 lines, 99 tokens)\n"
      _(error.message).wont_include "a_test.go"
      _(out.string).must_equal ""
    end

    it "counts every line of an untracked file as changed" do
      tools.untracked = ["internal/core/copy.go"]
      tools.report = [[["internal/core/name.go", 52, 77], ["internal/core/copy.go", 3, 28]]]

      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_include "internal/core/copy.go:3-28 (changed)"
    end

    it "diffs the working tree against the base, with no context lines" do
      check.run

      _(tools.git_commands).must_include ["git", "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-textconv",
                                          "--find-renames", "--src-prefix=a/", "--dst-prefix=b/", "b" * 40, "--"]
      _(tools.git_commands).must_include %w[git ls-files --others --exclude-standard -z]
    end

    it "runs every command in the repository, with no input" do
      check.run

      _(tools.open3.calls.map { |c| [c.method, c.env, c.options] }.uniq).must_equal [
        [:capture3, nil, { chdir: dir, stdin_data: "" }]
      ]
    end

    it "keeps git's stderr out of the output it reads" do
      tools.diff = service_diff
      tools.untracked = ["internal/core/copy.go"]
      tools.git_stderr = "warning: noise\n+++ b/stray.go\n@@ -1 +1 @@\n"
      duplication = check

      base, = duplication.resolve_base
      _(base).must_equal "b" * 40
      _(duplication.changed_lines(base)).must_equal("internal/core/service.go" => [140..165],
                                                    "internal/core/copy.go" => [1..])
    end

    it "fails when a git command fails, with its stdout and stderr" do
      tools.failing << "ls-files"

      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_equal "FAIL: git ls-files --others --exclude-standard -z failed:\nls-files out\nls-files broke\n"
    end

    it "fails when jscpd fails, with its stdout and stderr" do
      tools.jscpd_fails = true

      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_include "jscpd failed"
      _(error.message).must_include "jscpd: starting\njscpd: boom\n"
    end

    it "fails when jscpd can't start, saying why" do
      tools.open3.on("jscpd") { raise Errno::ENOENT, "jscpd" }

      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_include "jscpd failed (is mise's jscpd installed? `mise install`):\n" \
                                    "No such file or directory - jscpd"
    end

    it "fails when jscpd writes no report" do
      tools.no_report = true

      error = _ { check.run }.must_raise Humhive::Error
      _(error.message).must_include "jscpd wrote no jscpd-report.json"
    end
  end

  describe "resolve_base" do
    it "is the merge-base of HEAD and origin/main by default" do
      _(check.resolve_base).must_equal ["b" * 40, "bbbbbbbbbbbb, the merge-base of origin/main and HEAD"]
      _(tools.git_commands).must_include %w[git merge-base origin/main HEAD]
    end

    it "falls back to main without origin/main" do
      tools.commits = { "main" => "a" * 40 }

      _(check.resolve_base.last).must_include "the merge-base of main and HEAD"
    end

    it "fails without origin/main or main" do
      tools.commits = {}

      error = _ { check.resolve_base }.must_raise Humhive::Error
      _(error.message).must_include "no origin/main or main to compare with"
    end

    it "uses the base given, ignoring blank ones" do
      tools.commits["1234abc"] = "1" * 40

      _(check(base: " 1234abc\n").resolve_base.last).must_include "the merge-base of 1234abc and HEAD"
      _(check(base: "").resolve_base.last).must_include "the merge-base of origin/main and HEAD"
    end

    it "fails for a base that isn't a commit here" do
      error = _ { check(base: "deadbeef").resolve_base }.must_raise Humhive::Error
      _(error.message).must_include "deadbeef isn't a commit in this clone"
    end

    it "takes an all-zero base as HEAD's parent" do
      tools.commits["HEAD~1"] = "9" * 40

      _(check(base: "0" * 40).resolve_base).must_equal ["9" * 40, "HEAD's parent 999999999999 (the base was all zeros)"]
    end

    it "takes an all-zero base as the empty tree when HEAD has no parent" do
      base, label = check(base: "0" * 40).resolve_base

      _(base).must_equal "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
      _(label).must_include "HEAD has no parent"
    end
  end

  describe "with real git" do
    def git(*args) = system("git", "-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com", *args,
                            out: File::NULL, err: File::NULL) || raise("git #{args.join(' ')} failed")

    it "finds the lines changed since the base, uncommitted and untracked ones too" do
      git("init", "-q", "-b", "main")
      write("a.txt", "1\n2\n3\n4\n5\n")
      write("gone.txt", "x\n")
      git("add", ".")
      git("commit", "-q", "-m", "base")
      git("checkout", "-q", "-b", "topic")
      write("a.txt", "1\n2\nthree\n4\n5\n6\n")
      git("commit", "-q", "-am", "edit")
      write("a.txt", "one\n2\nthree\n4\n5\n6\n")
      File.delete(File.join(dir, "gone.txt"))
      write("new.txt", "n\n")
      write(".gitignore", "ignored.txt\n")
      write("ignored.txt", "i\n")
      # A setting that changes the b/ prefix of a plain git diff (to w/ here).
      git("config", "diff.mnemonicPrefix", "true")
      duplication = Humhive::Duplication.new(root: dir, out: out)

      base, = duplication.resolve_base
      _(duplication.changed_lines(base)).must_equal("a.txt" => [1..1, 3..3, 6..6], "new.txt" => [1..], ".gitignore" => [1..])
    end

    it "runs commands in the repository, keeping stderr out of a success's output" do
      output, ok = Humhive::Duplication.new(root: dir).send(:capture, "sh", "-c", "pwd; echo noise >&2")

      _(ok).must_equal true
      _(File.realpath(output.chomp)).must_equal File.realpath(dir)
    end

    it "says why a command didn't run" do
      output, ok = Humhive::Duplication.new(root: dir).send(:capture, "humhive-no-such-command")

      _(ok).must_equal false
      _(output).must_include "humhive-no-such-command"
    end
  end
end
