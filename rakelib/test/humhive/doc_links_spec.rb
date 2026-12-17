require_relative "../spec_helper"
require_relative "../../lib/humhive/doc_links"
require "digest"
require "json"
require "stringio"

describe Humhive::DocLinks do
  let(:out) { StringIO.new }
  # git ls-files lists two Markdown files; npm ci succeeds; remark passes.
  let(:open3) do
    FakeOpen3.new
      .on("git", "ls-files") { "README.md\0docs/a b.md\0" }
      .on("npm", "ci") { "added 174 packages\n" }
  end
  let(:check) { Humhive::DocLinks.new(root: dir, out: out, open3: open3) }
  let(:remark) { "tools/remark/node_modules/.bin/remark" }
  let(:lockfile) { JSON.generate("lockfileVersion" => 3, "packages" => { "node_modules/remark-cli" => {} }) }
  let(:stamp) { File.join(dir, "tools/remark/node_modules/.humhive-lock-sha256") }

  # Marks node_modules as installed from the lockfile as it is now.
  def installed
    write("tools/remark/node_modules/.humhive-lock-sha256", "#{Digest::SHA256.hexdigest(lockfile)}\n")
  end

  def failure = _ { check.run }.must_raise(Humhive::Error).message

  before do
    write("tools/remark/package.json", JSON.generate("devDependencies" => { "remark-cli" => "12.0.1" }))
    write("tools/remark/package-lock.json", lockfile)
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

  it "installs remark with npm ci, then runs it, when nothing is installed" do
    check.run

    _(open3.commands.map(&:first)).must_equal ["git", "npm", remark]
    npm = open3.calls[1]
    _(npm.command).must_equal %w[npm ci --ignore-scripts --no-audit --no-fund]
    _(npm.options).must_equal(chdir: File.join(dir, "tools/remark"))
    _(File.read(stamp)).must_equal "#{Digest::SHA256.hexdigest(lockfile)}\n"
    _(out.string).must_include "docs:links: installing remark (npm ci in tools/remark)\n"
  end

  it "installs again when the lockfile changed since the last install" do
    installed
    write("tools/remark/package-lock.json", JSON.generate("lockfileVersion" => 3, "packages" => {}))
    check.run

    _(open3.commands.map(&:first)).must_equal ["git", "npm", remark]
  end

  it "fails when package.json or the lockfile is missing or isn't JSON" do
    File.delete(File.join(dir, "tools/remark/package-lock.json"))
    _(failure).must_include "FAIL: can't read tools/remark/package-lock.json (Errno::ENOENT"

    write("tools/remark/package-lock.json", lockfile)
    write("tools/remark/package.json", "{ not json")
    _(failure).must_include "FAIL: can't read tools/remark/package.json (JSON::ParserError"
  end

  it "fails with remark-validate-links's report and a hint when a link leads nowhere" do
    installed
    report = "README.md\n3:1-3:16 warning Cannot find file `nope.md` missing-file remark-validate-links:missing-file\n"
    open3.on(remark) { ["", 1, report] }

    _(failure).must_equal "FAIL: remark-validate-links found links that lead nowhere " \
                          "(tools/remark/.remarkrc.json):\n#{report}" \
                          "Point each at a file that exists, and a heading it has (GitHub's anchor for it)."
    _(out.string).must_equal ""
  end

  it "says remark failed, with its output, when the failure isn't a finding" do
    installed
    open3.on(remark) { ["", 1, "Error: Cannot find package 'remark-validate-links'\n"] }

    _(failure).must_equal "FAIL: remark failed (exit 1):\nError: Cannot find package 'remark-validate-links'\n"
  end

  it "fails when git ls-files fails or git can't be run" do
    open3.on("git", "ls-files") { ["", 128, "fatal: not a git repository\n"] }
    _(failure).must_equal "FAIL: git ls-files failed (exit 128):\nfatal: not a git repository\n"

    open3.on("git") { raise Errno::ENOENT, "git" }
    _(failure).must_equal "FAIL: couldn't run git: No such file or directory - git"
  end

  it "fails when npm ci fails, without marking anything installed" do
    open3.on("npm", "ci") { ["npm error network\n", 1] }

    _(failure).must_equal "FAIL: npm ci in tools/remark failed:\nnpm error network\n"
    _(File.exist?(stamp)).must_equal false
  end

  it "fails when npm or remark can't be run" do
    open3.on("npm") { raise Errno::ENOENT, "npm" }
    _(failure).must_include "couldn't run npm (is mise's Node installed?"

    installed
    open3.on(remark) { raise Errno::ENOENT, remark }
    _(failure).must_include "couldn't run remark: No such file or directory"
  end
end
