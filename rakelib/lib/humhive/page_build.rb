# The work behind `rake page:build` (rakelib/page.rake): builds the Flutter
# store page (frontend/) for the web and puts the build where `go build`
# embeds it, internal/storepage/dist/ (D27 in
# plans/first-workflow-skeleton.md).
#
# The build is JavaScript (dart2js) on CanvasKit only, and ships one
# CanvasKit, the full one (canvaskit/canvaskit.{js,wasm}), which
# frontend/web/flutter_bootstrap.js tells every browser to use. The other
# variants Flutter writes (chromium/, webparagraph/, skwasm*, wimp*) are left
# out, as are debugging files the page never loads (*.symbols, *.map) and
# Flutter's stub flutter_service_worker.js: the page adds about 11 MB to
# the binary, not 33.
#
# It bundles its web resources with --no-web-resources-cdn, so the page
# never loads anything from Google's CDN (D28). The checks below fail a build
# that would: one whose flutter_bootstrap.js doesn't load CanvasKit locally,
# builds anything but dart2js on CanvasKit, registers a service worker,
# doesn't choose the full CanvasKit, or leaves fallback fonts on
# fonts.gstatic.com.
#
# dist/ is replaced each time, except dist/placeholder.txt, the one file git
# tracks there (.gitignore ignores the rest), so building leaves git status
# clean.

require "fileutils"
require "json"
require "open3"
require_relative "error"

module Humhive
  class PageBuild
    FLUTTER = %w[flutter build web --release --no-web-resources-cdn --no-wasm-dry-run --suppress-analytics].freeze
    # The build's output, relative to the Flutter project.
    OUTPUT = "build/web"
    # Where go:embed reads the build, relative to the repository.
    DIST = "internal/storepage/dist"
    PLACEHOLDER = "placeholder.txt"
    # What the page doesn't need: the CanvasKit variants other than the full
    # one, debug symbols, source maps and the service worker stub.
    LEAVE_OUT = [
      %r{\Acanvaskit/(chromium|webparagraph)/}, %r{\Acanvaskit/(skwasm|wimp)[^/]*\z},
      /\.symbols\z/, /\.map\z/, %r{\Aflutter_service_worker\.js\z}
    ].freeze
    # The one CanvasKit the page loads.
    CANVASKIT = %w[canvaskit/canvaskit.js canvaskit/canvaskit.wasm].freeze
    # Flutter's build config, in flutter_bootstrap.js.
    BUILD_CONFIG = /^_flutter\.buildConfig = (\{.*\});$/
    # The only build the page has.
    BUILD = { "compileTarget" => "dart2js", "renderer" => "canvaskit" }.freeze
    # What frontend/web/flutter_bootstrap.js must set.
    FULL_VARIANT = /canvasKitVariant:\s*["']full["']/
    FONT_FALLBACK = /fontFallbackBaseUrl:\s*["']/

    # root is the repository. run(*command, chdir:) returns the command's
    # combined output and whether it succeeded; specs pass a fake.
    def initialize(root:, out: $stdout, run: method(:capture))
      @root = root
      @out = out
      @run = run
    end

    def run
      frontend = File.join(@root, "frontend")
      @out.puts "page: #{FLUTTER.join(' ')} (in frontend/)"
      output, ok = @run.call(*FLUTTER, chdir: frontend)
      fail! "flutter build web failed:\n#{output}" unless ok

      build = File.join(frontend, OUTPUT)
      files = Dir.glob("**/*", base: build).select { |path| File.file?(File.join(build, path)) }
      check(build, files)
      kept = files.reject { |path| LEAVE_OUT.any? { |pattern| pattern.match?(path) } }
      copy(build, kept)
      @out.puts "page: built #{kept.size} files into #{DIST}"
    end

    private

    def check(build, files)
      fail! "the build in #{build} has no index.html" unless files.include?("index.html")
      fail! "the build has its own #{PLACEHOLDER}, which would replace the tracked placeholder" if files.include?(PLACEHOLDER)
      missing = CANVASKIT - files
      fail! "the build has no #{missing.join(' or ')}" unless missing.empty?
      bootstrap = File.join(build, "flutter_bootstrap.js")
      fail! "the build has no flutter_bootstrap.js" unless File.file?(bootstrap)
      check_bootstrap(File.read(bootstrap))
    end

    # The loader frontend/web/flutter_bootstrap.js became, with Flutter's
    # build config in it.
    def check_bootstrap(js)
      match = js.match(BUILD_CONFIG)
      fail! "flutter_bootstrap.js has no build config (_flutter.buildConfig)" unless match
      config = JSON.parse(match[1])
      # The page's own call to the loader, after the build config: Flutter's
      # loader code before it names serviceWorkerSettings itself.
      loader = match.post_match
      # For the settings it must have, comments are dropped, so naming one in
      # a comment doesn't count. The stripping doesn't know about strings
      # (a "https://" would cut the rest of its line), so the service worker
      # check reads the whole text: naming it anywhere fails.
      code = loader.gsub(%r{/\*.*?\*/}m, "").gsub(%r{//[^\n]*}, "")
      unless config["useLocalCanvasKit"] == true
        fail! "the build loads CanvasKit from Google's CDN (useLocalCanvasKit isn't true); " \
              "it must bundle it (--no-web-resources-cdn)"
      end
      builds = config["builds"]
      unless builds.is_a?(Array) && !builds.empty? && builds.all? { |b| b.is_a?(Hash) && b.slice(*BUILD.keys) == BUILD }
        fail! "the build has #{builds.inspect}, want only dart2js on CanvasKit (no --wasm)"
      end
      fail! "flutter_bootstrap.js registers a service worker (serviceWorkerSettings)" if loader.include?("serviceWorkerSettings")
      fail! "flutter_bootstrap.js doesn't choose the full CanvasKit (canvasKitVariant: \"full\")" unless code.match?(FULL_VARIANT)
      fail! "flutter_bootstrap.js leaves fallback fonts on fonts.gstatic.com (no fontFallbackBaseUrl)" unless code.match?(FONT_FALLBACK)
    rescue JSON::ParserError => e
      fail! "flutter_bootstrap.js's build config isn't JSON: #{e.message}"
    end

    # Empties dist (but for the placeholder) and copies files from build.
    def copy(build, files)
      dist = File.join(@root, DIST)
      FileUtils.mkdir_p(dist)
      Dir.children(dist).each do |name|
        FileUtils.rm_rf(File.join(dist, name)) unless name == PLACEHOLDER
      end
      files.each do |path|
        target = File.join(dist, path)
        FileUtils.mkdir_p(File.dirname(target))
        FileUtils.cp(File.join(build, path), target)
      end
    end

    def capture(*command, chdir:)
      output, status = Open3.capture2e(*command, chdir: chdir)
      [output, status.success?]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
