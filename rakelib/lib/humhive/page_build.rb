# The work behind `rake page:build` (rakelib/page.rake): builds the Flutter
# store page (frontend/) for the web and puts the build where `go build`
# embeds it, internal/storepage/dist/ (D27 in
# plans/first-workflow-skeleton.md).
#
# The build bundles its web resources (CanvasKit and the rest) with
# --no-web-resources-cdn, so the page never loads anything from Google's CDN
# (D28); the check below fails if the build would. It has no service worker:
# frontend/web/flutter_bootstrap.js loads the page without one, and Flutter's
# stub flutter_service_worker.js is left out.
#
# dist/ is replaced each time, except dist/placeholder.txt, the one file git
# tracks there (.gitignore ignores the rest), so building leaves git status
# clean. Debugging files the page never loads (*.symbols, *.map) are left
# out too, to keep the binary smaller.

require "fileutils"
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
    # What the page doesn't need: debug symbols, source maps and the service
    # worker stub.
    LEAVE_OUT = [/\.symbols\z/, /\.map\z/, %r{\Aflutter_service_worker\.js\z}].freeze
    # Flutter's build config, in flutter_bootstrap.js, for a build that loads
    # CanvasKit from the store rather than the CDN.
    LOCAL_CANVASKIT = '"useLocalCanvasKit":true'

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
      bootstrap = File.join(build, "flutter_bootstrap.js")
      unless File.file?(bootstrap) && File.read(bootstrap).include?(LOCAL_CANVASKIT)
        fail! "the build loads CanvasKit from Google's CDN (no #{LOCAL_CANVASKIT} in flutter_bootstrap.js); " \
              "it must bundle it (--no-web-resources-cdn)"
      end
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
