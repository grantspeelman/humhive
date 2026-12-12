require_relative "../spec_helper"

describe Humhive::GoFmt do
  it "passes formatted files silently" do
    write("pkg/ok.go", formatted)

    _ { Humhive::GoFmt.new(["pkg/ok.go"], root: dir).run }.must_be_silent
  end

  it "passes no files silently" do
    _ { Humhive::GoFmt.new([], root: Dir.pwd).run }.must_be_silent
  end

  it "fails on unformatted files and lists them as given" do
    write("ok.go", formatted)
    write("pkg/bad.go", unformatted)

    error, out, = raising_error { Humhive::GoFmt.new(["ok.go", "pkg/bad.go"], root: dir).run }

    _(error.message).must_equal "Run gofmt -w on the files above"
    _(out).must_equal "pkg/bad.go\n"
  end

  it "fails on a file it can't parse with the parse error" do
    write("pkg/broken.go", unparseable)

    error, = raising_error { Humhive::GoFmt.new(["pkg/broken.go"], root: dir).run }

    _(error.message).must_match(%r{\Apkg/broken\.go:3:6: })
    _(error.message).wont_include "Run gofmt -w"
  end

  describe "without gofmt" do
    it "says it isn't on PATH" do
      write("ok.go", formatted)

      error, = with_path(dir) { raising_error { Humhive::GoFmt.new(["ok.go"], root: dir).run } }

      _(error.message).must_equal "gofmt not found on PATH"
    end
  end
end
