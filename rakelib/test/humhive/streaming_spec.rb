require_relative "../spec_helper"
require_relative "../../lib/humhive/streaming"
require "open3"
require "stringio"

describe Humhive::Streaming do
  # An out that records each write.
  class RecordingOut
    attr_reader :writes

    def initialize = @writes = []
    def write(text) = @writes << text
    def flush = nil
  end

  let(:out) { StringIO.new }

  it "copies the output to out and answers whether the command succeeded" do
    open3 = FakeOpen3.new.on("go", output: "ok\n")

    _(Humhive::Streaming.run(open3, out, { "X" => "1" }, "go", "test", chdir: dir)).must_equal true
    _(out.string).must_equal "ok\n"
    _(open3.calls.map { |c| [c.method, c.env, c.command, c.options] })
      .must_equal [[:popen2e, { "X" => "1" }, %w[go test], { chdir: dir }]]
  end

  it "answers false for a command that fails, after copying its output" do
    open3 = FakeOpen3.new.on("go", output: "FAIL\n", status: 2)

    _(Humhive::Streaming.run(open3, out, "go", "test")).must_equal false
    _(out.string).must_equal "FAIL\n"
  end

  it "answers false for a command that can't be started" do
    open3 = FakeOpen3.new.on("go") { raise Errno::ENOENT, "go" }

    _(Humhive::Streaming.run(open3, out, "go", "test")).must_equal false
  end

  it "writes a real command's output, stdout and stderr, as it arrives" do
    recording = RecordingOut.new

    ok = Humhive::Streaming.run(Open3, recording, "sh", "-c", "printf a; printf b >&2; sleep 0.5; printf c; pwd",
                                chdir: dir)

    _(ok).must_equal true
    text = recording.writes.join
    _(text).must_match(/\Aabc/)
    _(File.realpath(text.delete_prefix("abc").chomp)).must_equal File.realpath(dir)
    # What came before the command slept was written before what came after.
    _(recording.writes.first).must_match(/\Aab?\z/)
  end

  it "answers false for a real command a signal killed" do
    _(Humhive::Streaming.run(Open3, out, "sh", "-c", "kill -9 $$")).must_equal false
  end

  it "gives a real command an empty stdin" do
    _(Humhive::Streaming.run(Open3, out, "sh", "-c", "cat; echo done")).must_equal true
    _(out.string).must_equal "done\n"
  end
end
