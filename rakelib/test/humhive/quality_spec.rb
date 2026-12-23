require_relative "../spec_helper"
require_relative "../../lib/humhive/quality"
require "stringio"

describe Humhive::Quality do
  let(:open3) { FakeOpen3.new }
  let(:out) { StringIO.new }
  let(:quality) { Humhive::Quality.new(root: dir, out: out, open3: open3) }

  it "runs the quality scenarios in the repository, uncached, with their output as it comes" do
    open3.on("go", output: "ok  \tgithub.com/grantspeelman/humhive/quality\t12.3s\n")

    quality.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:popen2e, %w[go test -count=1 ./quality/], { chdir: dir }]
    ]
    _(out.string).must_equal "quality: go test -count=1 ./quality/\n" \
                             "ok  \tgithub.com/grantspeelman/humhive/quality\t12.3s\n" \
                             "quality: passed\n"
  end

  it "fails when a scenario fails" do
    open3.on("go", output: "--- FAIL: TestQuality\n", status: 1)

    error = _ { quality.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: go test -count=1 ./quality/"
    _(out.string).must_include "--- FAIL: TestQuality"
    _(out.string).wont_include "passed"
  end
end
