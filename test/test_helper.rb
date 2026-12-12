# Loaded by every test: minitest, the classes under test, and helpers for
# throwaway git repositories and Go modules. Each test works in its own
# Dir.mktmpdir, removed when it ends.

require "minitest/autorun"
require "fileutils"
require "open3"
require "tmpdir"

require_relative "../rakelib/lib/humhive/error"
require_relative "../rakelib/lib/humhive/go_files"
require_relative "../rakelib/lib/humhive/go_fmt"
require_relative "../rakelib/lib/humhive/go_vet"

module TestHelpers
  FORMATTED = "package demo\n\nfunc Demo() {}\n".freeze
  UNFORMATTED = "package demo\n\nfunc  Demo( ) {  }\n".freeze
  UNPARSEABLE = "package demo\n\nfunc {\n".freeze

  # A small Go source file, different enough from any other name's that git
  # never takes one for a rename of another.
  def go_source(name)
    "package demo\n\n#{(1..6).map { |i| "// #{name} #{i}\n" }.join}"
  end

  # Runs the block in a new empty directory, removed afterwards.
  def in_tmpdir(&)
    Dir.mktmpdir("humhive-test", &)
  end

  # Writes content to dir/path, creating directories, and returns the path.
  def write(dir, path, content)
    full = File.join(dir, path)
    FileUtils.mkdir_p(File.dirname(full))
    File.write(full, content)
    full
  end

  # A Go module in dir with no dependencies.
  def go_module(dir)
    write(dir, "go.mod", "module example.com/demo\n\ngo 1.27\n")
  end

  # Runs git in dir, without the user's or system config, and fails the test
  # if it fails.
  def git(dir, *args)
    env = { "GIT_CONFIG_GLOBAL" => File::NULL, "GIT_CONFIG_NOSYSTEM" => "1" }
    out, status = Open3.capture2e(env, "git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
                                  *args, chdir: dir)
    assert status.success?, "git #{args.join(' ')} failed:\n#{out}"
    out
  end

  # Runs the block with PATH set to path, restoring it afterwards.
  def with_path(path)
    old = ENV.fetch("PATH", nil)
    ENV["PATH"] = path
    yield
  ensure
    ENV["PATH"] = old
  end
end
