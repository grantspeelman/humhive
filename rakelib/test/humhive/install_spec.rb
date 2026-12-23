require_relative "../spec_helper"
require_relative "../../lib/humhive/install"
require "rake"
require "stringio"

describe Humhive::Install do
  let(:open3) { FakeOpen3.new }
  let(:out) { StringIO.new }
  let(:install) { Humhive::Install.new(root: dir, out: out, open3: open3) }
  let(:binary) { File.join(dir, "bin/humhive") }

  it "runs bin/humhive install in the repository, with its output going to out" do
    open3.on(binary, output: "Started the humhive service\n")

    install.run

    _(open3.calls.map { |c| [c.method, c.command, c.options] }).must_equal [
      [:popen2e, [binary, "install"], { chdir: dir }]
    ]
    _(out.string).must_equal "install: bin/humhive install\nStarted the humhive service\n"
  end

  it "fails when the installer fails, saying what to do next" do
    open3.on(binary, output: "can't find claude\n", status: 1)

    error = _ { install.run }.must_raise Humhive::Error
    _(error.message).must_equal "FAIL: bin/humhive install didn't finish; fix what it says above, then run rake install again"
    _(out.string).must_include "can't find claude\n"
  end

  it "is the rake install task, which runs rake build first" do
    previous = Rake.application
    Rake.application = Rake::Application.new
    load File.expand_path("../../build.rake", __dir__)

    _(Rake::Task[:install].prerequisites).must_equal ["build"]
  ensure
    Rake.application = previous
  end
end
