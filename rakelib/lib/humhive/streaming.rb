# Runs a command with its output going to the terminal as it arrives, for
# the classes in lib/humhive/ whose commands take long enough that you want
# to watch them (go test, Playwright).

module Humhive
  module Streaming
    CHUNK = 16 * 1024

    # Runs command (with an optional environment hash first, and Open3's
    # options) through open3.popen2e, copying its combined stdout and stderr
    # to out as it arrives, and returns whether it succeeded. The command
    # gets an empty stdin, and its output a pipe rather than the terminal.
    # A command that can't be started (not found, say) counts as failed, as
    # Kernel#system has it.
    def self.run(open3, out, *command, **options)
      open3.popen2e(*command, **options) do |stdin, output, wait|
        stdin.close
        copy(output, out)
        wait.value.success?
      end
    rescue SystemCallError
      false
    end

    def self.copy(from, to)
      loop do
        to.write(from.readpartial(CHUNK))
        to.flush
      end
    rescue EOFError
      nil
    end
    private_class_method :copy
  end
end
