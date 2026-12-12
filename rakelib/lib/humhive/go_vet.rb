# `rake go:vet` (rakelib/go.rake): runs go vet on each package holding one of
# the given Go files.

require_relative "error"

module Humhive
  class GoVet
    # files are relative to root, the repository root.
    def initialize(files, root:)
      @files = files
      @root = root
    end

    def run
      # go vet runs inside each package's directory, so it finds the right
      # module wherever it lives (for example backend/ with its own go.mod).
      dirs = @files.map { |file| File.dirname(file) }.uniq
      failed = dirs.select { |dir| Dir.exist?(File.join(@root, dir)) }.reject { |dir| vet(dir) }

      raise Error, "go vet failed in #{failed.join(', ')}" unless failed.empty?
    end

    private

    def vet(dir)
      vetted = system("go", "vet", ".", chdir: File.join(@root, dir))
      # system returns nil when the command can't be run at all.
      raise Error, "go not found on PATH" if vetted.nil?

      vetted
    end
  end
end
