require_relative "../test_helper"

class GoFilesTest < Minitest::Test
  include TestHelpers

  def test_explicit_files_resolve_against_base
    files = Humhive::GoFiles.from(["main.go", "pkg/a.go", "/abs/b.go"], base: "/work/repo/sub")

    assert_equal ["/work/repo/sub/main.go", "/work/repo/sub/pkg/a.go", "/abs/b.go"], files
  end

  def test_staged_go_files_only
    in_tmpdir do |dir|
      git(dir, "init", "-q")
      # Different contents, so git's rename detection pairs only the rename.
      write(dir, "kept.go", go_source("kept"))
      write(dir, "deleted.go", go_source("deleted"))
      write(dir, "old_name.go", go_source("renamed"))
      git(dir, "add", ".")
      git(dir, "commit", "-q", "-m", "start")

      write(dir, "kept.go", go_source("kept, changed")) # modified
      write(dir, "pkg/added.go", go_source("added"))    # added
      write(dir, "notes.txt", "not Go")                 # not Go
      git(dir, "rm", "-q", "deleted.go")                # deleted
      git(dir, "mv", "old_name.go", "new_name.go")      # renamed
      git(dir, "add", "kept.go", "pkg/added.go", "notes.txt")
      write(dir, "untracked.go", go_source("untracked")) # not staged

      files = Humhive::GoFiles.from([], base: dir)

      root = git(dir, "rev-parse", "--show-toplevel").chomp
      expected = %w[kept.go new_name.go pkg/added.go].map { |path| File.join(root, path) }
      assert_equal expected, files.sort
    end
  end

  # Paths come back from the repository root, even when rake starts in a
  # subdirectory.
  def test_staged_files_from_a_subdirectory
    in_tmpdir do |dir|
      git(dir, "init", "-q")
      write(dir, "top.go", FORMATTED)
      write(dir, "sub/inner.go", FORMATTED)
      git(dir, "add", ".")

      files = Humhive::GoFiles.from([], base: File.join(dir, "sub"))

      root = git(dir, "rev-parse", "--show-toplevel").chomp
      assert_equal [File.join(root, "sub/inner.go"), File.join(root, "top.go")], files.sort
    end
  end

  # git -z output is never quoted, so a space or a non-ASCII name comes back
  # as it is, whichever way core.quotePath is set.
  def test_unusual_file_names
    %w[true false].each do |quote_path|
      in_tmpdir do |dir|
        git(dir, "init", "-q")
        git(dir, "config", "core.quotePath", quote_path)
        write(dir, "with space.go", FORMATTED)
        write(dir, "héllo.go", FORMATTED)
        git(dir, "add", ".")

        files = Humhive::GoFiles.from([], base: dir)

        assert_equal ["héllo.go", "with space.go"], files.map { |file| File.basename(file) }.sort,
                     "core.quotePath=#{quote_path}"
        files.each { |file| assert File.exist?(file), "#{file} doesn't exist (core.quotePath=#{quote_path})" }
      end
    end
  end

  def test_nothing_staged
    in_tmpdir do |dir|
      git(dir, "init", "-q")

      assert_empty Humhive::GoFiles.from([], base: dir)
    end
  end

  def test_outside_a_repository
    in_tmpdir do |dir|
      error = nil
      _, err = capture_subprocess_io do
        error = assert_raises(Humhive::Error) { Humhive::GoFiles.from([], base: dir) }
      end

      assert_equal "git rev-parse failed in #{dir}", error.message
      assert_match(/not a git repository/, err)
    end
  end
end
