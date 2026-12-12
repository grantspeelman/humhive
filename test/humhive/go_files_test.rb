require_relative "../test_helper"

class GoFilesTest < Minitest::Test
  include TestHelpers

  def test_explicit_files_relative_to_the_repository_root
    in_tmpdir do |dir|
      git_repo(dir)
      FileUtils.mkdir_p(File.join(dir, "sub"))

      root, files = Humhive::GoFiles.find(["main.go", "../top.go", File.join(dir, "pkg/a.go")],
                                          base: File.join(dir, "sub"))

      # git resolves symlinks in the root (macOS's /var is /private/var).
      assert_equal File.realpath(dir), root
      assert_equal ["sub/main.go", "top.go", "pkg/a.go"], files
    end
  end

  def test_explicit_files_outside_a_repository
    in_tmpdir do |dir|
      root, files = Humhive::GoFiles.find(["a.go", "pkg/b.go"], base: dir)

      assert_equal dir, root
      assert_equal ["a.go", "pkg/b.go"], files
    end
  end

  def test_staged_files_need_a_repository
    in_tmpdir do |dir|
      error = assert_raises(Humhive::Error) { Humhive::GoFiles.find([], base: dir) }

      assert_equal "#{dir} isn't in a git repository, so there are no staged files", error.message
    end
  end

  # A repository git refuses to use is an error with git's reason, not "no
  # repository", for explicit files as well as staged ones.
  def test_repository_owned_by_someone_else
    in_tmpdir do |dir|
      git_repo(dir)

      with_env("GIT_TEST_ASSUME_DIFFERENT_OWNER" => "1") do
        [["a.go"], []].each do |file_args|
          error = assert_raises(Humhive::Error) { Humhive::GoFiles.find(file_args, base: dir) }

          assert_match(/\Agit rev-parse failed in #{Regexp.escape(dir)}: fatal: detected dubious ownership/, error.message)
        end
      end
    end
  end

  # Only git's own message decides "no repository", not a path that happens
  # to contain the same words.
  def test_repository_in_a_directory_named_like_the_message
    in_tmpdir do |tmp|
      dir = git_repo(File.join(tmp, "not a git repository").tap { |path| FileUtils.mkdir_p(path) })

      with_env("GIT_TEST_ASSUME_DIFFERENT_OWNER" => "1") do
        error = assert_raises(Humhive::Error) { Humhive::GoFiles.find(["a.go"], base: dir) }

        assert_match(/dubious ownership/, error.message)
      end
    end
  end

  def test_unreadable_index
    in_tmpdir do |dir|
      git_repo(dir)
      File.write(File.join(dir, ".git/index"), "not an index")

      error = assert_raises(Humhive::Error) { Humhive::GoFiles.find([], base: dir) }

      assert_match(/\Agit diff failed in #{Regexp.escape(dir)}: fatal: .*index/, error.message)
    end
  end

  def test_staged_go_files_only
    in_tmpdir do |dir|
      git_repo(dir)
      # Different contents, so git's rename detection pairs only the rename.
      write(dir, "kept.go", go_source("kept"))
      write(dir, "deleted.go", go_source("deleted"))
      write(dir, "old_name.go", go_source("renamed"))
      git(dir, "add", ".")
      git(dir, "commit", "-q", "-m", "start")

      write(dir, "kept.go", go_source("kept, changed"))  # modified
      write(dir, "pkg/added.go", go_source("added"))     # added
      write(dir, "notes.txt", "not Go")                  # not Go
      git(dir, "rm", "-q", "deleted.go")                 # deleted
      git(dir, "mv", "old_name.go", "new_name.go")       # renamed
      git(dir, "add", "kept.go", "pkg/added.go", "notes.txt")
      write(dir, "untracked.go", go_source("untracked")) # not staged

      _, files = Humhive::GoFiles.find([], base: dir)

      assert_equal %w[kept.go new_name.go pkg/added.go], files.sort
    end
  end

  # Staged paths are relative to the repository root, even when rake starts
  # in a subdirectory.
  def test_staged_files_from_a_subdirectory
    in_tmpdir do |dir|
      git_repo(dir)
      write(dir, "top.go", FORMATTED)
      write(dir, "sub/inner.go", FORMATTED)
      git(dir, "add", ".")

      root, files = Humhive::GoFiles.find([], base: File.join(dir, "sub"))

      assert_equal File.realpath(dir), root
      assert_equal ["sub/inner.go", "top.go"], files.sort
    end
  end

  def test_nothing_staged
    in_tmpdir do |dir|
      git_repo(dir)

      _, files = Humhive::GoFiles.find([], base: dir)

      assert_empty files
    end
  end

  # git -z output is never quoted, so a space or a non-ASCII name comes back
  # as it is, whichever way core.quotePath is set.
  def test_unusual_names_with_quote_path_on
    assert_unusual_names_staged(quote_path: "true")
  end

  def test_unusual_names_with_quote_path_off
    assert_unusual_names_staged(quote_path: "false")
  end

  # With no locale (LANG and LC_ALL unset, as in CI's container) Ruby reads
  # subprocess output as US-ASCII, where a non-ASCII name is invalid.
  def test_unusual_names_without_a_utf8_locale
    with_default_external(Encoding::US_ASCII) { assert_unusual_names_staged(quote_path: "true") }
  end

  def test_names_that_are_not_utf8
    error = assert_raises(Humhive::Error) { Humhive::GoFiles.find(["bad\xFF.go"], base: Dir.pwd) }

    assert_equal "\"bad\\xFF.go\" isn't valid UTF-8", error.message
  end

  private

  def assert_unusual_names_staged(quote_path:)
    in_tmpdir do |dir|
      git_repo(dir)
      git(dir, "config", "core.quotePath", quote_path)
      write(dir, "with space.go", FORMATTED)
      write(dir, "héllo.go", FORMATTED)
      git(dir, "add", ".")

      root, files = Humhive::GoFiles.find([], base: dir)

      assert_equal ["héllo.go", "with space.go"], files.sort
      assert(files.all? { |file| file.encoding == Encoding::UTF_8 && file.valid_encoding? })
      files.each { |file| assert File.exist?(File.join(root, file)), "#{file} doesn't exist" }
    end
  end
end
