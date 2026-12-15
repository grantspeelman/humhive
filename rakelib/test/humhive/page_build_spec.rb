require_relative "../spec_helper"
require_relative "../../lib/humhive/page_build"
require "stringio"

describe Humhive::PageBuild do
  # A fake `flutter build web`: writes the files into frontend/build/web, or
  # fails. Records every command and where it ran.
  class FakePageFlutter
    # What Flutter makes of frontend/web/flutter_bootstrap.js.
    BOOTSTRAP = <<~JS
      (function(){async load({serviceWorkerSettings:e,config:t}={}){}})();
      _flutter.buildConfig = {"engineRevision":"x","builds":[{"compileTarget":"dart2js","renderer":"canvaskit","mainJsPath":"main.dart.js"}],"useLocalCanvasKit":true};

      _flutter.loader.load({
        config: {
          canvasKitVariant: "full",
          fontFallbackBaseUrl: "fonts-fallback/",
        },
      });
    JS

    attr_reader :commands
    attr_accessor :files, :fail

    def initialize(root)
      @root = root
      @commands = []
      @files = {
        "index.html" => "<html>",
        "flutter_bootstrap.js" => BOOTSTRAP,
        "main.dart.js" => "main",
        "canvaskit/canvaskit.js" => "js",
        "canvaskit/canvaskit.wasm" => "wasm",
        "canvaskit/canvaskit.js.symbols" => "symbols",
        "canvaskit/chromium/canvaskit.wasm" => "chromium",
        "canvaskit/webparagraph/canvaskit.wasm" => "webparagraph",
        "canvaskit/skwasm.wasm" => "skwasm",
        "canvaskit/skwasm_heavy.js" => "skwasm",
        "canvaskit/wimp.wasm" => "wimp",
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
    _(dist_files).must_equal %w[canvaskit/canvaskit.js canvaskit/canvaskit.wasm flutter_bootstrap.js index.html
                                main.dart.js placeholder.txt]
    _(File.read(File.join(dist, "placeholder.txt"))).must_equal "placeholder"
    _(File.read(File.join(dist, "canvaskit/canvaskit.wasm"))).must_equal "wasm"
    _(out.string).must_include "built 5 files into internal/storepage/dist"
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

  # The bootstrap with one change.
  def bootstrap(from, to)
    flutter.files["flutter_bootstrap.js"] = FakePageFlutter::BOOTSTRAP.sub(from, to)
  end

  def fails_with(message)
    error = _ { build.run }.must_raise Humhive::Error
    _(error.message).must_include message
  end

  it "fails for a build that loads CanvasKit from the CDN" do
    bootstrap('"useLocalCanvasKit":true', '"useLocalCanvasKit":false')
    fails_with "Google's CDN"
  end

  it "fails for a build without the full CanvasKit" do
    flutter.files.delete("canvaskit/canvaskit.wasm")
    fails_with "no canvaskit/canvaskit.wasm"
  end

  it "fails for a build with anything but dart2js on CanvasKit" do
    bootstrap('"mainJsPath":"main.dart.js"}]', '"mainJsPath":"main.dart.js"},{"compileTarget":"dart2wasm","renderer":"skwasm"}]')
    fails_with "want only dart2js on CanvasKit"
    bootstrap('"mainJsPath":"main.dart.js"}]', '"mainJsPath":"main.dart.js"},{}]')
    fails_with "want only dart2js on CanvasKit"
    bootstrap(/"builds":\[.*?\]/, '"builds":[]')
    fails_with "want only dart2js on CanvasKit"
    bootstrap(/"builds":\[.*?\],/, "")
    fails_with "want only dart2js on CanvasKit"
  end

  it "fails for a build without a readable build config" do
    bootstrap(/^_flutter\.buildConfig.*$/, "")
    fails_with "no build config"
    bootstrap(/^_flutter\.buildConfig = .*;$/, "_flutter.buildConfig = {nope};")
    fails_with "isn't JSON"
    bootstrap(/^_flutter\.buildConfig = .*;$/, "_flutter.buildConfig = {}[0];")
    fails_with "no build config"
  end

  it "fails for a build that registers a service worker" do
    bootstrap("config: {", 'serviceWorkerSettings: {serviceWorkerVersion: "1"}, config: {')
    fails_with "service worker"
    # Even where a string with // in it comes first on the line.
    bootstrap("_flutter.loader.load({", 'var u = "https://x"; _flutter.loader.load({serviceWorkerSettings: {},')
    fails_with "service worker"
    bootstrap("config: {", "// serviceWorkerSettings: {}\n  config: {")
    fails_with "service worker"
  end

  it "fails for a build that doesn't choose the full CanvasKit" do
    bootstrap('canvasKitVariant: "full"', 'canvasKitVariant: "auto"')
    fails_with "full CanvasKit"
  end

  it "doesn't count settings named only in comments" do
    bootstrap('canvasKitVariant: "full",', '// canvasKitVariant: "full",')
    fails_with "full CanvasKit"
    bootstrap('fontFallbackBaseUrl: "fonts-fallback/",', '/* fontFallbackBaseUrl: "fonts-fallback/", */')
    fails_with "fontFallbackBaseUrl"
  end

  it "fails for a build that leaves fallback fonts on Google's servers" do
    bootstrap('fontFallbackBaseUrl: "fonts-fallback/",', "")
    fails_with "fontFallbackBaseUrl"
  end

  it "fails for a build without flutter_bootstrap.js" do
    flutter.files.delete("flutter_bootstrap.js")
    fails_with "no flutter_bootstrap.js"
  end

  it "runs real commands in the given directory" do
    output, ok = Humhive::PageBuild.new(root: dir).send(:capture, "pwd", chdir: dir)

    _(ok).must_equal true
    _(File.realpath(output.chomp)).must_equal File.realpath(dir)
  end
end
