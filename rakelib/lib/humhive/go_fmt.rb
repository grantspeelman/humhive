# `rake go:fmt` (rakelib/go.rake): fails on Go files gofmt would change or
# can't parse.

require "open3"

module Humhive
  class GoFmt
    def initialize(files)
      @files = files
    end

    def run
      return if @files.empty?

      # gofmt -l prints the files it would change; a file it can't parse is
      # reported on stderr and makes it exit non-zero.
      begin
        unformatted, errors, status = Open3.capture3("gofmt", "-l", *@files)
      rescue Errno::ENOENT
        abort "gofmt not found on PATH"
      end
      return if status.success? && unformatted.empty?

      abort(errors.empty? ? "gofmt failed" : errors.chomp) if unformatted.empty?

      $stderr.print errors
      print unformatted
      abort "Run gofmt -w on the files above"
    end
  end
end
