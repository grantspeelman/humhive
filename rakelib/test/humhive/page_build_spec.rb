require_relative "../spec_helper"
require_relative "../../lib/humhive/page_build"
require "stringio"

describe Humhive::PageBuild do
  # A fake `flutter build web`: writes the files into frontend/build/web, or
  # fails. Records every command and where it ran.
  class FakePageFlutter
    attr_reader :commands
    attr_accessor :files, :fail

    def initialize(root)
      @root = root
      @commands = []
      @files = {
        "index.html" => "<html>",
        "flutter_bootstrap.js" => '_flutter.buildConfig = {"useLocalCanvasKit":true};',
        "main.dart.js" => "main",
        "canvaskit/canvaskit.wasm" => "wasm",
        "canvaskit/canvaskit.js.symbols" => "symbols",
        "flutter.js.map" => "map",
        "flutter_service_worker.js" => "sw",
        ".last_build_id" => "id"
      }
    end

    def call(*command, chdir:)
      @commands << [command, chdir]
      return ["compile error", false] if fail

      build = File.join(@root, "frontend", "build", "web")
      FileUtils.rm_rf(build)
      files.each do |path, content|
        FileUtils.mkdir_p(File.dirname(File.join(build, path)))
        File.write(File.join(build, path), content)
      end
      ["built", true]
    end
  end

  let(:flutter) { FakePageFlutter.new(dir) }
  let(:out) { StringIO.new }
  let(:build) { Humhive::PageBuild.new(root: dir, out: out, run: flutter) }
  let(:dist) { File.join(dir, "internal/storepage/dist") }

  def dist_files = Dir.glob("**/*", File::FNM_DOTMATCH, base: dist).select { |p| File.file?(File.join(dist, p)) }.sort

  before do
    write("internal/storepage/dist/placeholder.txt", "placeholder")
  end

  it "builds with the CDN off in frontend/ and copies what the page loads, keeping the placeholder" do
    write("internal/storepage/dist/old.js", "stale")
    write("internal/storepage/dist/old/dir.js", "stale")

    build.run

    _(flutter.commands).must_equal [[%w[flutter build web --release --no-web-resources-cdn --no-wasm-dry-run
                                        --suppress-analytics], File.join(dir, "frontend")]]
    _(dist_files).must_equal %w[canvaskit/canvaskit.wasm flutter_bootstrap.js index.html main.dart.js placeholder.txt]
    _(File.read(File.join(dist, "placeholder.txt"))).must_equal "placeholder"
    _(File.read(File.join(dist, "canvaskit/canvaskit.wasm"))).must_equal "wasm"
    _(out.string).must_include "built 4 files into internal/storepage/dist"
  end

  it "makes dist when it's missing" do
    FileUtils.rm_rf(dist)

    build.run

    _(dist_files).must_include "index.html"
  end

  it "fails when flutter fails, with its output, and leaves dist alone" do
    flutter.fail = true
    write("internal/storepage/dist/main.dart.js", "previous")

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "compile error"
    _(File.read(File.join(dist, "main.dart.js"))).must_equal "previous"
  end

  it "fails for a build without index.html" do
    flutter.files.delete("index.html")

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "no index.html"
  end

  it "fails for a build with its own placeholder.txt" do
    flutter.files["placeholder.txt"] = "mine"

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "replace the tracked placeholder"
    _(File.read(File.join(dist, "placeholder.txt"))).must_equal "placeholder"
  end

  it "fails for a build that loads CanvasKit from the CDN" do
    flutter.files["flutter_bootstrap.js"] = '_flutter.buildConfig = {"builds":[]};'

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "Google's CDN"
  end

  it "fails for a build without flutter_bootstrap.js" do
    flutter.files.delete("flutter_bootstrap.js")

    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include "Google's CDN"
  end

  it "runs real commands in the given directory" do
    output, ok = Humhive::PageBuild.new(root: dir).send(:capture, "pwd", chdir: dir)

    _(ok).must_equal true
    _(File.realpath(output.chomp)).must_equal File.realpath(dir)
  end
end
