require_relative "../test_helper"

class GoFmtTest < Minitest::Test
  include TestHelpers

  def test_formatted_files_pass
    in_tmpdir do |dir|
      write(dir, "pkg/ok.go", FORMATTED)

      assert_silent { Humhive::GoFmt.new(["pkg/ok.go"], root: dir).run }
    end
  end

  def test_no_files_pass
    assert_silent { Humhive::GoFmt.new([], root: Dir.pwd).run }
  end

  def test_unformatted_files_fail_and_are_listed_as_given
    in_tmpdir do |dir|
      write(dir, "ok.go", FORMATTED)
      write(dir, "pkg/bad.go", UNFORMATTED)

      error, out, = raising_error { Humhive::GoFmt.new(["ok.go", "pkg/bad.go"], root: dir).run }

      assert_equal "Run gofmt -w on the files above", error.message
      assert_equal "pkg/bad.go\n", out
    end
  end

  def test_unparseable_file_fails_with_the_parse_error
    in_tmpdir do |dir|
      write(dir, "pkg/broken.go", UNPARSEABLE)

      error, = raising_error { Humhive::GoFmt.new(["pkg/broken.go"], root: dir).run }

      assert_match(/\Apkg\/broken\.go:3:6: /, error.message)
      refute_includes error.message, "Run gofmt -w"
    end
  end

  def test_missing_gofmt
    in_tmpdir do |dir|
      write(dir, "ok.go", FORMATTED)

      error, = with_path(dir) { raising_error { Humhive::GoFmt.new(["ok.go"], root: dir).run } }

      assert_equal "gofmt not found on PATH", error.message
    end
  end
end
