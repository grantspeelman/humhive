# A fake Open3 for the specs, passed to the classes in lib/humhive/ as their
# open3:. It records each call (the Open3 method, the environment hash if
# one was given, the command and its options such as chdir:) and answers
# from the scripts set up with on: by default with no output and success.
# capture3 answers with the output as stdout and a script's stderr, if any.

require "stringio"

class FakeOpen3
  Call = Struct.new(:method, :env, :command, :options)

  # What a Process::Status answers that the classes ask.
  Status = Struct.new(:exitstatus) do
    def success? = exitstatus.zero?
  end

  # What popen2e yields as its wait thread.
  Waiter = Struct.new(:value)

  attr_reader :calls

  def initialize
    @calls = []
    @scripts = []
  end

  # Answers the commands that start with prefix (the latest matching script
  # wins) with output and exit status, or with what the block returns given
  # the call: the output, [output, status] or [output, status, stderr],
  # where status is an exit status or a real Process::Status, and stderr is
  # what capture3 returns as stderr (the other methods drop it). The block
  # may raise, as Open3 does for a command it can't start.
  def on(*prefix, output: "", status: 0, &block)
    @scripts.unshift([prefix, block || ->(_call) { [output, status] }])
    self
  end

  # The commands run, without environments or options.
  def commands = calls.map(&:command)

  def capture2e(*args, **options) = respond(:capture2e, args, options).first(2)

  # Returns [stdout, stderr, status], as Open3's does.
  def capture3(*args, **options)
    output, status, stderr = respond(:capture3, args, options)
    [output, stderr, status]
  end

  # Yields an empty stdin, the scripted output to read and a waiter whose
  # value is the status, and returns what the block returns, as Open3's
  # block form does.
  def popen2e(*args, **options)
    output, status = respond(:popen2e, args, options)
    yield StringIO.new, StringIO.new(output), Waiter.new(status)
  end

  private

  def respond(method, args, options)
    env = args.first.is_a?(Hash) ? args.shift : nil
    call = Call.new(method, env, args, options)
    @calls << call
    _prefix, script = @scripts.find { |prefix, _| args.first(prefix.size) == prefix }
    output, status, stderr = script ? script.call(call) : ""
    status ||= 0
    [output, status.is_a?(Integer) ? Status.new(status) : status, stderr.to_s]
  end
end
