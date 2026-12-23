# The work behind `rake quality` (rakelib/quality.rake): the quality suite
# in quality/ (ADR 0030), godog scenarios run under `go test`. The scenarios
# build humhive themselves (the release build and the end-to-end test
# build, -tags e2e) and drive it end to end, so this only runs them, with
# -count=1: their results depend on the binaries and the system, which go
# test's cache doesn't see. Their output goes to out as it arrives.
#
# The suite isn't part of `rake go:cover` (requirements, not coverage), so
# this is where it runs, in CI too (.github/workflows/quality.yml).

require "open3"
require_relative "error"
require_relative "streaming"

module Humhive
  class Quality
    COMMAND = %w[go test -count=1 ./quality/].freeze

    # root is the repository. go test runs through open3 (Open3, or a fake
    # in the specs).
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      @out.puts "quality: #{COMMAND.join(' ')}"
      raise Error, "FAIL: #{COMMAND.join(' ')}" unless Streaming.run(@open3, @out, *COMMAND, chdir: @root)

      @out.puts "quality: passed"
    end
  end
end
