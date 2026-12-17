require_relative "../spec_helper"
require_relative "../../lib/humhive/doc_links"
require "stringio"

describe Humhive::DocLinks do
  # The files the fake git ls-files lists (NUL-separated).
  let(:tracked) { [] }
  let(:open3) { FakeOpen3.new.on("git", "ls-files") { [tracked.map { |path| "#{path}\0" }.join, 0] } }
  let(:out) { StringIO.new }

  # Writes each file and tracks it.
  def track(files)
    files.each do |path, content|
      write(path, content)
      tracked << path
    end
  end

  def check = Humhive::DocLinks.new(root: dir, out: out, open3: open3)

  # The failure check raises, or nil when it passes.
  def failure
    check.run
    nil
  rescue Humhive::Error => e
    e.message
  end

  describe ".slug" do
    it "makes GitHub's anchor for a heading" do
      {
        "What runs today" => "what-runs-today",
        "Later slices (agreed, out of scope for this plan)" => "later-slices-agreed-out-of-scope-for-this-plan",
        "5. Start the sandbox" => "5-start-the-sandbox",
        "Appendix: the Wi-Fi method" => "appendix-the-wi-fi-method",
        "Predictions for questions 2–4" => "predictions-for-questions-24",
        "A & B" => "a--b",
        "The `rake docs:links` task" => "the-rake-docslinks-task",
        "`go_cover.rb` and `snake_case`" => "go_coverrb-and-snake_case",
        "`*args` and `__init__`, not __init__" => "args-and-__init__-not-init",
        "`` a `tick` ``" => "a-tick",
        "Why **not** _this_ one" => "why-not-this-one",
        "See [the plan](plans/x.md) first" => "see-the-plan-first",
        "<a name=\"x\"></a>Tagged heading" => "tagged-heading",
        "Café über naïve" => "café-über-naïve",
        "What's next?" => "whats-next",
        "Escaped \\#hash" => "escaped-hash",
        "Tom &amp; Jerry" => "tom--jerry",
        "A&nbsp;B &ndash; C&hellip; &copy;" => "ab--c-",
        "See [foo](foo_(bar).md) now" => "see-foo-now",
        "foo_bar_" => "foo_bar_",
        "x² and ½" => "x-and-",
        "a <scr<b>ipt> b" => "a-ipt-b"
      }.each do |heading, want|
        _(Humhive::DocLinks.slug(heading)).must_equal want, heading
      end
    end
  end

  describe ".anchors" do
    it "numbers repeated headings -1, -2 in order" do
      text = "# Notes\n\n## Results\n\n## Results\n\n### Results\n"

      _(Humhive::DocLinks.anchors(text).to_a).must_equal %w[notes results results-1 results-2]
    end

    it "skips a number a real heading already took" do
      text = "## Results\n\n## Results 1\n\n## Results\n"

      _(Humhive::DocLinks.anchors(text).to_a).must_equal %w[results results-1 results-2]
    end

    it "reads Setext headings and ATX ones with closing hashes" do
      text = "Big title\n=========\n\nSmaller one\n---\n\n## Closed ##\n\n- a list item\n---\n"

      _(Humhive::DocLinks.anchors(text).to_a).must_equal %w[big-title smaller-one closed]
    end

    it "counts a heading with an empty slug when numbering repeats" do
      _(Humhive::DocLinks.anchors("# !!!\n\n# ???\n").to_a).must_equal ["-1"]
    end

    it "reads headings in block quotes, numbering them with the rest" do
      _(Humhive::DocLinks.anchors("> ## Quoted\n\n## Quoted\n").to_a).must_equal %w[quoted quoted-1]
    end

    it "keeps reading headings after <!-- in a code span" do
      _(Humhive::DocLinks.anchors("Write `<!--` to open a comment.\n\n## After\n").to_a).must_equal ["after"]
    end

    it "takes the original text of a heading, code and all" do
      _(Humhive::DocLinks.anchors("## The `<!--` marker\n").to_a).must_equal ["the----marker"]
    end

    it "leaves out headings in code fences and front matter, and keeps HTML names and ids" do
      text = <<~MD
        ---
        paths: ["x/**"]
        ---

        # Real

        ```markdown
        # Not a heading
        ```

        ~~~~
        ## Nor this
        ~~~~

        <a name="custom"></a>
        <div id="box">x</div>
      MD

      _(Humhive::DocLinks.anchors(text).to_a.sort).must_equal %w[box custom real]
    end
  end

  describe ".links" do
    it "finds inline links, images, reference definitions and HTML links, with their lines" do
      text = <<~MD
        See [the plan](plans/a.md) and ![a picture](<img/a b.png> "Title").

        [ref]: docs/ref.md "Ref"
        [^1]: a footnote, not a link
        <img src="logo.svg"> and <a href='page.md'>page</a>
        [nested ![badge](b.svg)](c.md)
      MD

      _(Humhive::DocLinks.links(text, "README.md").map { |l| [l.line, l.target] }).must_equal [
        [1, "plans/a.md"], [1, "img/a b.png"], [3, "docs/ref.md"], [5, "logo.svg"], [5, "page.md"],
        [6, "b.svg"], [6, "c.md"]
      ]
    end

    it "ignores links in code fences, inline code and HTML comments" do
      text = <<~MD
        ```
        [fenced](a.md)
        ```
        ~~~ruby
        [tilde](b.md)
        ~~~
        Use `[code](c.md)` or ``[double `tick`](d.md)``.
        <!-- [comment](e.md)
        still [comment](f.md) -->
        [real](g.md)
      MD

      _(Humhive::DocLinks.links(text, "x.md").map(&:target)).must_equal ["g.md"]
    end

    def targets(text) = Humhive::DocLinks.links(text, "x.md").map(&:target)

    it "keeps checking after <!-- in a code span" do
      _(targets("Write `<!--` to open an HTML comment.\n[after](a.md)\n")).must_equal ["a.md"]
    end

    it "takes a code span running onto the next line as code" do
      _(targets("Use `[a](x.md)\nstill code` and [b](y.md)\n")).must_equal ["y.md"]
    end

    it "doesn't let a code span run from one list item into the next" do
      _(targets("- `foo\n- [li](gone1.md) `bar`\n")).must_equal ["gone1.md"]
    end

    it "doesn't let a code span run from one table row into the next" do
      _(targets("| `foo | x |\n| [row](gone2.md) | `bar` |\n")).must_equal ["gone2.md"]
    end

    it "reads fences and reference definitions in block quotes" do
      _(targets("> ```\n> [in](x.md)\n> ```\n> [q]: y.md\n> > [deep](z.md)\n")).must_equal %w[y.md z.md]
    end

    it "takes a fence indented in a list item as a fence" do
      _(targets("- item\n\n      ```\n      [in](x.md)\n      ```\n\n[out](z.md)\n")).must_equal ["z.md"]
    end

    it "reads a target with two levels of parentheses" do
      _(targets("[p](q(b(c)).md)\n")).must_equal ["q(b(c)).md"]
    end

    it "doesn't take escaped brackets for a link" do
      _(targets("\\[not a link\\](x.md) and [real](y.md)\n")).must_equal ["y.md"]
    end

    it "doesn't take a [r]: line right after paragraph text for a definition" do
      _(targets("Some text\n[r]: x.md\n\n[s]: y.md\n")).must_equal ["y.md"]
    end

    it "decodes HTML entities in targets" do
      _(targets("[a](a&amp;b.md) <a href=\"c&amp;d.md\">x</a>\n")).must_equal ["a&b.md", "c&d.md"]
    end
  end

  describe "run" do
    it "passes with a summary when every link leads somewhere" do
      track("README.md" => "# Humhive\n\n[plan](plans/a.md), [docs](docs/), [top](#humhive)\n",
            "plans/a.md" => "# A\n\n[back](../README.md)\n",
            "docs/b.md" => "# B\n")

      _(failure).must_be_nil
      _(out.string).must_equal "docs:links: 4 links checked in 3 Markdown files (0 external, not checked), none broken\n"
      _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
        [:capture3, %w[git ls-files -z], { chdir: dir, stdin_data: "" }]
      ]
    end

    it "fails naming the file, line and target of a broken relative link" do
      track("docs/a.md" => "# A\n\nFine: [b](b.md)\nBroken: [c](c.md)\n", "docs/b.md" => "# B\n")

      message = failure
      _(message).must_include "FAIL: 1 broken link in Markdown files:\n"
      _(message).must_include "  docs/a.md:4: c.md (no such file: docs/c.md)\n"
      _(message).wont_include "b.md ("
      _(out.string).must_equal ""
    end

    it "counts every broken link" do
      track("a.md" => "[x](x.md) [y](y.md)\n")

      _(failure).must_include "FAIL: 2 broken links"
    end

    it "fails for an anchor the target has no heading for, and passes a good one" do
      track("a.md" => "[good](b.md#later-slices-agreed-out-of-scope-for-this-plan)\n[bad](b.md#later-slices)\n",
            "b.md" => "# B\n\n## Later slices (agreed, out of scope for this plan)\n")

      message = failure
      _(message).must_include "a.md:2: b.md#later-slices (no heading or anchor #later-slices in b.md)"
      _(message).must_include "FAIL: 1 broken link"
    end

    it "checks anchors for headings with backticks and repeats" do
      track("a.md" => "[a](b.md#the-rake-docslinks-task) [b](b.md#notes-1) [c](b.md#notes-2)\n",
            "b.md" => "## The `rake docs:links` task\n\n## Notes\n\n## Notes\n")

      _(failure).must_include "a.md:1: b.md#notes-2 (no heading or anchor #notes-2 in b.md)"
    end

    it "checks same-file anchors, including Setext headings" do
      track("a.md" => "Title\n=====\n\n[up](#title) [nowhere](#nowhere)\n")

      message = failure
      _(message).must_include "a.md:4: #nowhere (no heading or anchor #nowhere in a.md)"
      _(message).must_include "FAIL: 1 broken link"
    end

    it "compares anchors exactly, after percent-decoding" do
      track("a.md" => "# Café\n\n[ok](#caf%C3%A9) [case](#Café)\n")

      message = failure
      _(message).must_include "a.md:3: #Café (no heading"
      _(message).must_include "FAIL: 1 broken link"
    end

    it "skips external targets" do
      track("a.md" => "[w](https://example.com/x.md) [m](mailto:a@b.c) [p](//cdn.example/x) <a href=\"http://x\">x</a>\n")

      _(failure).must_be_nil
      _(out.string).must_include "0 links checked in 1 Markdown file (4 external, not checked)"
    end

    it "ignores links in code" do
      track("a.md" => "```\n[gone](gone.md)\n```\n\n`[gone](gone.md)`\n")

      _(failure).must_be_nil
    end

    it "counts an untracked target as broken, and doesn't check an untracked file" do
      track("a.md" => "[draft](draft.md)\n")
      write("draft.md", "[nowhere](nowhere.md)\n")

      message = failure
      _(message).must_include "a.md:1: draft.md (draft.md isn't tracked by git)"
      _(message).wont_include "nowhere"
    end

    it "takes a directory holding a tracked file, and fails for one that holds none" do
      track("a.md" => "[docs](docs) [slash](docs/) [root](/) [up](./) [empty](empty/)\n", "docs/x/b.md" => "# B\n")
      FileUtils.mkdir_p(File.join(dir, "empty"))

      message = failure
      _(message).must_include "a.md:1: empty/ (no tracked file in empty/)"
      _(message).must_include "FAIL: 1 broken link"
    end

    it "resolves a leading slash against the root and fails for a path leaving the repository" do
      track("docs/a.md" => "[root](/README.md) [out](../../etc/passwd) [spaced](my%20file.go)\n",
            "README.md" => "# R\n", "docs/my file.go" => "package x\n")

      message = failure
      _(message).must_include "docs/a.md:1: ../../etc/passwd (outside the repository)"
      _(message).must_include "FAIL: 1 broken link"
    end

    it "checks links to code files, and their line anchors" do
      track("a.md" => "[f](main.go) [l](main.go#L3) [r](main.go#L2-L3) [past](main.go#L4) " \
                      "[range](main.go#L1-L9) [other](main.go#anything) [gone](gone.go)\n",
            "main.go" => "package main\n\nfunc main() {}\n")

      message = failure
      _(message).must_include "a.md:1: main.go#L4 (main.go has 3 lines, not 4)"
      _(message).must_include "a.md:1: main.go#L1-L9 (main.go has 3 lines, not 9)"
      _(message).must_include "a.md:1: gone.go (no such file: gone.go)"
      _(message).must_include "FAIL: 3 broken links"
    end

    it "checks line anchors on a Markdown file shown as source, and lower-case ones" do
      track("a.md" => "[ok](t.md?plain=1#L2) [past](t.md?plain=1#L3) [lower](main.go#l4)\n",
            "t.md" => "# T\n\n", "main.go" => "package main\n")

      message = failure
      _(message).must_include "a.md:1: t.md?plain=1#L3 (t.md has 2 lines, not 3)"
      _(message).must_include "a.md:1: main.go#l4 (main.go has 1 line, not 4)"
      _(message).must_include "FAIL: 2 broken links"
    end

    it "fails for a file linked with a trailing slash" do
      track("a.md" => "[x](sub/x.md/)\n", "sub/x.md" => "# X\n")

      _(failure).must_include "a.md:1: sub/x.md/ (sub/x.md is a file, not a directory)"
    end

    it "checks reference definitions" do
      track("a.md" => "See [the plan][plan].\n\n[plan]: plans/missing.md\n[ok]: a.md#a\n# A\n")

      message = failure
      _(message).must_include "a.md:3: plans/missing.md (no such file: plans/missing.md)"
      _(message).must_include "FAIL: 1 broken link"
    end

    it "takes a tracked file deleted from the working tree as gone" do
      track("a.md" => "[b](b.md)\n")
      tracked << "b.md"

      _(failure).must_include "a.md:1: b.md (no such file: b.md)"
    end

    it "fails when git ls-files fails" do
      open3.on("git", "ls-files") { ["", 128, "fatal: not a git repository\n"] }

      _(failure).must_include "git ls-files -z failed (exit 128):\nfatal: not a git repository"
    end

    it "fails when git can't be run" do
      open3.on("git") { raise Errno::ENOENT, "git" }

      _(failure).must_include "couldn't run git ls-files -z: No such file or directory - git"
    end
  end

  describe "with real git" do
    it "lists the tracked files in the repository" do
      system("git", "-C", dir, "init", "-q", exception: true)
      write("a.md", "[b](b.md)\n")
      write("b.md", "# B\n")
      system("git", "-C", dir, "add", "a.md", "b.md", exception: true)
      write("c.md", "[gone](gone.md)\n")

      Humhive::DocLinks.new(root: dir, out: out).run
      _(out.string).must_equal "docs:links: 1 link checked in 2 Markdown files (0 external, not checked), none broken\n"
    end
  end
end
