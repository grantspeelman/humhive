require_relative "../spec_helper"
require_relative "../../lib/humhive/release_build"
require "stringio"

describe Humhive::ReleaseBuild do
  # A fake for go build: records each command and where it ran, and fails
  # when told to.
  class FakeReleaseGo
    attr_reader :commands
    attr_accessor :fail

    def initialize = @commands = []

    def call(*command, chdir:)
      @commands << [command, chdir]
      fail ? ["compile error", false] : ["", true]
    end
  end

  let(:go) { FakeReleaseGo.new }
  let(:out) { StringIO.new }
  let(:build) { Humhive::ReleaseBuild.new(root: dir, out: out, run: go) }

  it "builds bin/humhive in the repository once the page is built" do
    write("internal/storepage/dist/index.html", "<html>")

    build.run

    _(go.commands).must_equal [[%w[go build -o bin/humhive ./cmd/humhive], dir]]
    _(out.string).must_include "with the store page"
  end

  it "fails without the page, before building" do
    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "rake page:build"
    _(go.commands).must_be_empty
  end

  it "fails when go build fails, with its output" do
    write("internal/storepage/dist/index.html", "<html>")
    go.fail = true

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "compile error"
  end

  it "runs real commands in the given directory" do
    output, ok = Humhive::ReleaseBuild.new(root: dir).send(:capture, "pwd", chdir: dir)

    _(ok).must_equal true
    _(File.realpath(output.chomp)).must_equal File.realpath(dir)
  end
end
