# Loaded by every spec: minitest's spec DSL, and a temporary directory for
# specs that need files. Each spec loads the classes it covers itself.

require "minitest/autorun"
require "minitest/spec"
require "fileutils"
require "tmpdir"

module SpecHelpers
  # A new empty directory for this spec, removed after it.
  def dir
    @dir ||= Dir.mktmpdir("humhive-spec")
  end

  def teardown
    FileUtils.remove_entry(@dir) if @dir
    super
  end

  # Writes content to dir/path, creating directories, and returns the path.
  def write(path, content)
    full = File.join(dir, path)
    FileUtils.mkdir_p(File.dirname(full))
    File.write(full, content)
    full
  end
end

Minitest::Spec.include SpecHelpers
