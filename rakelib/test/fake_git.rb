# A fake git for the specs of the classes that compare a change with a base
# commit (lib/humhive/git_base.rb), answering through a FakeOpen3
# (fake_open3.rb), its open3. rev-parse resolves the names in commits,
# merge-base answers merge_base, and any other subcommand answers from
# outputs, by subcommand. Each command also writes git_stderr to stderr.
# The subcommands in failing fail with exit status 128.

require_relative "fake_open3"

class FakeGit
  attr_reader :open3
  attr_accessor :commits, :merge_base, :git_stderr, :failing

  def initialize
    @open3 = FakeOpen3.new.on("git") { |call| git(call.command) }
    @commits = { "origin/main" => "a" * 40, "HEAD" => "c" * 40 }
    @merge_base = "b" * 40
    @git_stderr = ""
    @failing = []
  end

  # What subcommands other than rev-parse and merge-base print, by
  # subcommand; nothing for one not listed. A subclass gives its own.
  def outputs = {}

  def commands = open3.commands

  def git_commands = commands.select { |c| c.first == "git" }

  # Joins paths as git does with -z.
  def self.nul(paths) = paths.map { |path| "#{path}\0" }.join

  private

  def git(command)
    subcommand = command[1]
    return ["#{subcommand} out\n", 128, "#{subcommand} broke\n"] if failing.include?(subcommand)

    if subcommand == "rev-parse"
      sha = commits[command.last.delete_suffix("^{commit}")]
      return sha ? ["#{sha}\n", 0, git_stderr] : ["", 1, git_stderr]
    end

    output = subcommand == "merge-base" ? "#{merge_base}\n" : outputs.fetch(subcommand, "")
    [output, 0, git_stderr]
  end
end
