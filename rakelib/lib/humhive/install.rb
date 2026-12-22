# The work behind `rake install` (rakelib/build.rake): once rake build has
# built bin/humhive, it runs `bin/humhive install`, as you, to install or
# upgrade humhive for you (ADR 0015).
#
# The installer's output goes to the terminal as it arrives, through
# Streaming, which gives it an empty stdin and a pipe for its output: it
# asks nothing and needs no terminal (internal/install), so that's fine.

require "open3"
require_relative "error"
require_relative "release_build"
require_relative "streaming"

module Humhive
  class Install
    # root is the repository. The installer runs through open3 (Open3, or a
    # fake in the specs), in root, with its output going to out.
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      command = [File.join(@root, ReleaseBuild::BINARY), "install"]
      @out.puts "install: #{ReleaseBuild::BINARY} install"
      return if Streaming.run(@open3, @out, *command, chdir: @root)

      raise Error, "FAIL: #{ReleaseBuild::BINARY} install didn't finish; fix what it says above, then run rake install again"
    end
  end
end
