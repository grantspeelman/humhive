require_relative "../test_helper"

class GoFmtTest < Minitest::Test
  include TestHelpers

  def test_formatted_files_pass
    in_tmpdir do |dir|
      file = write(dir, "ok.go", FORMATTED)

      out, err = capture_subprocess_io { Humhive::GoFmt.new([file]).run }

      assert_empty out
      assert_empty err
    end
  end

  def test_no_files_pass
    Humhive::GoFmt.new([]).run
  end

  def test_unformatted_files_fail_and_are_listed
    in_tmpdir do |dir|
      good = write(dir, "ok.go", FORMATTED)
      bad = write(dir, "bad.go", UNFORMATTED)

      error = nil
      out, = capture_io do
        error = assert_raises(Humhive::Error) { Humhive::GoFmt.new([good, bad]).run }
      end

      assert_equal "Run gofmt -w on the files above", error.message
      assert_equal "#{bad}\n", out
    end
  end

  def test_unparseable_file_fails_with_the_parse_error
    in_tmpdir do |dir|
      broken = write(dir, "broken.go", UNPARSEABLE)

      error = assert_raises(Humhive::Error) { Humhive::GoFmt.new([broken]).run }

      assert_includes error.message, broken
      refute_includes error.message, "Run gofmt -w"
    end
  end

  def test_missing_gofmt
    in_tmpdir do |dir|
      file = write(dir, "ok.go", FORMATTED)

      error = with_path(dir) do
        assert_raises(Humhive::Error) { Humhive::GoFmt.new([file]).run }
      end

      assert_equal "gofmt not found on PATH", error.message
    end
  end
end
