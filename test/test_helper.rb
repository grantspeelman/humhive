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

# Run from a git hook, git points these at the repository being committed to;
# the tests' git commands must use their own temporary repositories instead.
%w[
  GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR GIT_NAMESPACE GIT_PREFIX
].each { |name| ENV.delete(name) }
# Every git command, the tests' and the code's, ignores the user's and the
# system's config (a global safe.directory, say, would change the results).
ENV["GIT_CONFIG_GLOBAL"] = File::NULL
ENV["GIT_CONFIG_NOSYSTEM"] = "1"

module TestHelpers
  FORMATTED = "package demo\n\nfunc Demo() {}\n"
  UNFORMATTED = "package demo\n\nfunc  Demo( ) {  }\n"
  UNPARSEABLE = "package demo\n\nfunc {\n"

  # A small Go source file, different enough from any other name's that git
  # never takes one for a rename of another.
  def go_source(name)
    "package demo\n\n#{(1..6).map { |i| "// #{name} #{i}\n" }.join}"
  end

  # Runs the block in a new empty directory (its real path), removed
  # afterwards.
  def in_tmpdir
    Dir.mktmpdir("humhive-test") { |dir| yield File.realpath(dir) }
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

  # A new git repository in dir.
  def git_repo(dir)
    git(dir, "init", "-q")
    dir
  end

  # Runs git in dir and fails the test if it fails. Returns its standard
  # output.
  def git(dir, *args)
    out, err, status = Open3.capture3("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
                                      *args, chdir: dir)
    assert status.success?, "git #{args.join(' ')} failed:\n#{err}"
    out
  end

  # Runs the block, which must raise Humhive::Error, and returns the error
  # and what was written to stdout and stderr (by Ruby or by subprocesses).
  def raising_error(&block)
    error = nil
    out, err = capture_subprocess_io { error = assert_raises(Humhive::Error, &block) }
    [error, out, err]
  end

  # Runs the block with PATH set to path, restoring it afterwards.
  def with_path(path, &)
    with_env("PATH" => path, &)
  end

  # Runs the block with the given environment variables set, restoring them
  # afterwards.
  def with_env(vars)
    old = vars.keys.to_h { |name| [name, ENV.fetch(name, nil)] }
    ENV.update(vars)
    yield
  ensure
    ENV.update(old)
  end

  # Runs the block with Ruby's default external encoding set to encoding, as
  # it is with no locale (LANG and LC_ALL unset), restoring it afterwards.
  def with_default_external(encoding)
    old = Encoding.default_external
    silently { Encoding.default_external = encoding }
    yield
  ensure
    silently { Encoding.default_external = old }
  end

  # Setting Encoding.default_external warns under -w.
  def silently
    verbose = $VERBOSE
    $VERBOSE = nil
    yield
  ensure
    $VERBOSE = verbose
  end
end
