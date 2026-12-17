require_relative "../spec_helper"
require_relative "../../lib/humhive/doc_links"
require "json"
require "stringio"

describe Humhive::DocLinks do
  let(:out) { StringIO.new }
  # git ls-files lists two Markdown files; npm ci installs the pinned
  # packages; remark passes.
  let(:open3) do
    FakeOpen3.new
      .on("git", "ls-files") { "README.md\0docs/a b.md\0" }
      .on("npm", "ci") do
        installed
        "added 174 packages\n"
      end
  end
  let(:check) { Humhive::DocLinks.new(root: dir, out: out, open3: open3) }
  let(:remark) { "tools/remark/node_modules/.bin/remark" }

  def installed(cli: "12.0.1", plugin: "13.1.0")
    write("tools/remark/node_modules/remark-cli/package.json", JSON.generate("version" => cli))
    write("tools/remark/node_modules/remark-validate-links/package.json", JSON.generate("version" => plugin))
  end

  before do
    write("tools/remark/package.json",
          JSON.generate("devDependencies" => { "remark-cli" => "12.0.1", "remark-validate-links" => "13.1.0" }))
  end

  it "runs remark with its settings over the tracked Markdown files, with a summary" do
    installed
    check.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:capture3, ["git", "ls-files", "-z", "--", "*.md"], { chdir: dir, stdin_data: "" }],
      [:capture3, [remark, "--rc-path", "tools/remark/.remarkrc.json", "--frail", "--quiet", "--no-stdout",
                   "--no-color", "README.md", "docs/a b.md"], { chdir: dir, stdin_data: "" }]
    ]
    _(out.string).must_equal "docs:links: 2 Markdown files checked with remark-validate-links, no broken links\n"
  end

  it "installs remark with npm ci when the pinned versions aren't installed" do
    installed(plugin: "13.0.0")
    check.run

    npm = open3.calls.find { |c| c.command.first == "npm" }
    _(npm.command).must_equal %w[npm ci --ignore-scripts --no-audit --no-fund]
    _(npm.options).must_equal(chdir: File.join(dir, "tools/remark"))
    _(out.string).must_include "docs:links: installing remark (npm ci in tools/remark)\n"
  end

  it "fails with remark's report and a hint when a link leads nowhere" do
    installed
    report = "README.md\n3:1-3:16 warning Cannot find file `nope.md` missing-file remark-validate-links:missing-file\n"
    open3.on(remark) { ["", 1, report] }

    error = _ { check.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: remark-validate-links found links that lead nowhere " \
                                "(tools/remark/.remarkrc.json):\n#{report}" \
                                "Point each at a file that exists, and a heading it has (GitHub's anchor for it)."
    _(out.string).must_equal ""
  end

  it "fails when git ls-files fails" do
    open3.on("git", "ls-files") { ["", 128, "fatal: not a git repository\n"] }

    error = _ { check.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: git ls-files failed (exit 128):\nfatal: not a git repository\n"
  end

  it "fails when npm ci fails" do
    open3.on("npm", "ci") { ["npm error network\n", 1] }

    error = _ { check.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: npm ci in tools/remark failed:\nnpm error network\n"
  end

  it "fails when npm or remark can't be run" do
    open3.on("npm") { raise Errno::ENOENT, "npm" }
    _(_ { check.run }.must_raise(Humhive::Error).message).must_include "couldn't run npm (is mise's Node installed?"

    installed
    open3.on(remark) { raise Errno::ENOENT, remark }
    _(_ { check.run }.must_raise(Humhive::Error).message).must_include "couldn't run remark: No such file or directory"
  end
end
