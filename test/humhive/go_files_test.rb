require_relative "../test_helper"

class GoFilesTest < Minitest::Test
  include TestHelpers

  def test_root_of_the_repository
    in_tmpdir do |dir|
      git_repo(dir)
      FileUtils.mkdir_p(File.join(dir, "sub"))

      assert_equal dir, Humhive::GoFiles.root(File.join(dir, "sub"))
    end
  end

  def test_outside_a_repository
    in_tmpdir do |dir|
      error, _, err = raising_error { Humhive::GoFiles.root(dir) }

      assert_equal "git rev-parse failed in #{dir}", error.message
      assert_match(/not a git repository/, err)
    end
  end

  def test_explicit_files_relative_to_the_root
    files = Humhive::GoFiles.from(["main.go", "../top.go", "/work/repo/pkg/a.go"],
                                  base: "/work/repo/sub", root: "/work/repo")

    assert_equal ["sub/main.go", "top.go", "pkg/a.go"], files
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

      files = Humhive::GoFiles.from([], base: dir, root: dir)

      assert_equal %w[kept.go new_name.go pkg/added.go], files.sort
    end
  end

  def test_nothing_staged
    in_tmpdir do |dir|
      git_repo(dir)

      assert_empty Humhive::GoFiles.from([], base: dir, root: dir)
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

  private

  def assert_unusual_names_staged(quote_path:)
    in_tmpdir do |dir|
      git_repo(dir)
      git(dir, "config", "core.quotePath", quote_path)
      write(dir, "with space.go", FORMATTED)
      write(dir, "héllo.go", FORMATTED)
      git(dir, "add", ".")

      files = Humhive::GoFiles.from([], base: dir, root: dir)

      assert_equal ["héllo.go", "with space.go"], files.sort
      assert(files.all? { |file| file.encoding == Encoding::UTF_8 && file.valid_encoding? })
      files.each { |file| assert File.exist?(File.join(dir, file)), "#{file} doesn't exist" }
    end
  end
end
