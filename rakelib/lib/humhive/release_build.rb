# The work behind `rake build` (rakelib/build.rake): the humhive binary to
# run or install, bin/humhive, with the store page built in (D27 in
# plans/first-workflow-skeleton.md). The task runs rake page:build first;
# this then builds the binary, which embeds internal/storepage/dist/.
#
# A plain `go build` works too, but without the page built it embeds only
# the placeholder, and the store answers / with a 404. CI's go job builds
# that way, as it has no Flutter.

require "open3"
require_relative "error"

module Humhive
  class ReleaseBuild
    BINARY = "bin/humhive"
    INDEX = "internal/storepage/dist/index.html"

    # root is the repository. go build runs through open3 (Open3, or a fake
    # in the specs).
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      fail! "the store page isn't built (no #{INDEX}); run rake page:build first" unless File.file?(File.join(@root, INDEX))
      command = ["go", "build", "-o", BINARY, "./cmd/humhive"]
      @out.puts "build: #{command.join(' ')}"
      output, ok = capture(*command, chdir: @root)
      fail! "#{command.join(' ')} failed:\n#{output}" unless ok
      @out.puts "build: #{BINARY}, with the store page"
    end

    private

    def capture(*command, chdir:)
      output, status = @open3.capture2e(*command, chdir: chdir)
      [output, status.success?]
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
