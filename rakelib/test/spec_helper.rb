# Loaded by every spec: minitest's spec DSL, the classes under test, and
# helpers for throwaway git repositories and Go modules. Each spec that uses
# `dir` gets its own temporary directory, removed when it ends.

require "minitest/autorun"
require "minitest/spec"
require "fileutils"
require "open3"
require "tmpdir"

require_relative "../lib/humhive/error"
require_relative "../lib/humhive/go_files"
require_relative "../lib/humhive/go_fmt"
require_relative "../lib/humhive/go_vet"

# Run from a git hook, git points these at the repository being committed to;
# the specs' git commands must use their own temporary repositories instead.
%w[
  GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR GIT_NAMESPACE GIT_PREFIX
].each { |name| ENV.delete(name) }
# Every git command, the specs' and the code's, ignores the user's and the
# system's config (a global safe.directory, say, would change the results).
ENV["GIT_CONFIG_GLOBAL"] = File::NULL
ENV["GIT_CONFIG_NOSYSTEM"] = "1"

module SpecHelpers
  # Go source gofmt leaves alone, would change, and can't parse.
  def formatted = "package demo\n\nfunc Demo() {}\n"
  def unformatted = "package demo\n\nfunc  Demo( ) {  }\n"
  def unparseable = "package demo\n\nfunc {\n"

  # A new empty directory for this spec (its real path: git resolves
  # symlinks, and macOS's /var is /private/var), removed after it.
  def dir
    @dir ||= File.realpath(Dir.mktmpdir("humhive-spec"))
  end

  def teardown
    FileUtils.remove_entry(@dir) if @dir
    super
  end

  # A small Go source file, different enough from any other name's that git
  # never takes one for a rename of another.
  def go_source(name)
    "package demo\n\n#{(1..6).map { |i| "// #{name} #{i}\n" }.join}"
  end

  # Writes content to root/path, creating directories, and returns the path.
  def write(path, content, root: dir)
    full = File.join(root, path)
    FileUtils.mkdir_p(File.dirname(full))
    File.write(full, content)
    full
  end

  # A Go module with no dependencies.
  def go_module(root = dir)
    write("go.mod", "module example.com/demo\n\ngo 1.27\n", root:)
  end

  # A new git repository in path (created if need be); returns path.
  def git_repo(path = dir)
    FileUtils.mkdir_p(path)
    git("init", "-q", repo: path)
    path
  end

  # Runs git in repo and fails the spec if it fails. Returns its standard
  # output.
  def git(*args, repo: dir)
    out, err, status = Open3.capture3("git", "-c", "user.name=Test", "-c", "user.email=test@example.com",
                                      *args, chdir: repo)
    _(status.success?).must_equal true, "git #{args.join(' ')} failed:\n#{err}"
    out
  end

  # Runs the block, which must raise Humhive::Error, and returns the error
  # and what was written to stdout and stderr (by Ruby or by subprocesses).
  def raising_error(&block)
    error = nil
    out, err = capture_subprocess_io { error = _(&block).must_raise(Humhive::Error) }
    [error, out, err]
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

  # Runs the block with PATH set to path.
  def with_path(path, &)
    with_env("PATH" => path, &)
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

Minitest::Spec.include SpecHelpers
