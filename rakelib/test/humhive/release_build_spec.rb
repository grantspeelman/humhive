require_relative "../spec_helper"
require_relative "../../lib/humhive/release_build"
require "stringio"

describe Humhive::ReleaseBuild do
  let(:open3) { FakeOpen3.new }
  let(:out) { StringIO.new }
  let(:build) { Humhive::ReleaseBuild.new(root: dir, out: out, open3: open3) }

  it "builds bin/humhive in the repository once the page is built" do
    write("internal/storepage/dist/index.html", "<html>")

    build.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:capture2e, %w[go build -o bin/humhive ./cmd/humhive], { chdir: dir }]
    ]
    _(out.string).must_equal "build: go build -o bin/humhive ./cmd/humhive\nbuild: bin/humhive, with the store page\n"
  end

  it "fails without the page, before building" do
    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "rake page:build"
    _(open3.calls).must_be_empty
  end

  it "fails when go build fails, with its output" do
    write("internal/storepage/dist/index.html", "<html>")
    open3.on("go", output: "compile error", status: 1)

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: go build -o bin/humhive ./cmd/humhive failed:\ncompile error"
    _(out.string).wont_include "with the store page"
  end
end
