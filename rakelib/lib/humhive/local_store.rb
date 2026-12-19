# A throwaway Humhive store for tools that need a real one (SkillEval): the
# e2e build (bin/humhive-e2e) running `serve --listen 127.0.0.1:0` with a
# fresh home directory for its data, as e2e/playwright.config.ts starts it.
# start waits until it has joined its local fake tailnet, so its apps have
# links, and reads its two addresses from what it prints on stderr: the
# local one (`humhive mcp --store` and the GraphQL API) and the store page's
# on the fake tailnet (where the apps' links lead). stop ends it.

require "fileutils"
require_relative "error"

module Humhive
  class LocalStore
    # The lines `humhive serve` prints as it starts (internal/cli/cli.go)
    # and once the e2e build has joined its local tailnet
    # (internal/fake/localtailnet.go).
    LOCAL = %r{serving on (http://localhost:\d+)}
    JOINED = %r{the store page is at (https://127\.0\.0\.1:\d+/)}

    # How long a stopped store gets to end before it's killed.
    GRACE = 5

    # url is the store's local address, page its store page's on the
    # tailnet; both nil until start.
    attr_reader :url, :page

    # binary is the e2e build; home a new directory for its data. start
    # waits up to timeout seconds for the store to join its tailnet, and
    # stop gives it grace seconds to end.
    def initialize(binary:, home:, timeout: 30, grace: GRACE)
      @binary = binary
      @home = home
      @timeout = timeout
      @grace = grace
      @log = +""
      @lock = Mutex.new
    end

    def start
      FileUtils.mkdir_p(@home)
      env = { "HOME" => @home, "XDG_DATA_HOME" => File.join(@home, "data"),
              "XDG_STATE_HOME" => File.join(@home, "state") }
      reader, writer = IO.pipe
      @pid = Process.spawn(env, @binary, "serve", "--listen", "127.0.0.1:0",
                           in: File::NULL, out: File::NULL, err: writer)
      writer.close
      begin
        wait_until_joined(reader)
      rescue Error
        reader.close
        raise
      end
      # Keep reading what it prints, so it never blocks on a full pipe.
      @drain = Thread.new { copy(reader) }
      self
    rescue SystemCallError => e
      raise Error, "FAIL: can't start the store (#{@binary}): #{e.message}"
    end

    # Ends the store, if it's running: SIGTERM, then SIGKILL after the
    # grace seconds.
    def stop
      return unless @pid

      signal("TERM")
      unless reaped?(@grace)
        signal("KILL")
        reaped?(@grace)
      end
      @drain&.join(1)
      @pid = nil
    end

    # What the store printed on stderr so far.
    def log = @lock.synchronize { @log.dup }

    private

    def wait_until_joined(reader)
      deadline = now + @timeout
      until @page
        left = deadline - now
        fail!("didn't join its local tailnet within #{@timeout}s") if left <= 0
        next unless reader.wait_readable(left)
        fail!("stopped before it joined its local tailnet") unless read_some(reader)

        @url ||= log[LOCAL, 1]
        @page = log[JOINED, 1]
      end
      fail!("didn't say its local address") unless @url
    end

    # Appends what's ready on reader to the log; false at its end.
    def read_some(reader)
      text = reader.read_nonblock(4096, exception: false)
      return false if text.nil?

      @lock.synchronize { @log << text } if text.is_a?(String)
      true
    end

    def copy(reader)
      loop { reader.wait_readable && read_some(reader) or break }
    ensure
      reader.close
    end

    def fail!(why)
      stop
      raise Error, "FAIL: the store (#{@binary} serve) #{why}:\n#{log}"
    end

    def signal(name)
      Process.kill(name, @pid)
    rescue Errno::ESRCH
      nil
    end

    # Whether the store has ended within seconds, collecting its status.
    def reaped?(seconds)
      deadline = now + seconds
      loop do
        return true if Process.wait(@pid, Process::WNOHANG)
        return false if now > deadline

        sleep 0.05
      end
    rescue Errno::ECHILD
      true
    end

    def now = Process.clock_gettime(Process::CLOCK_MONOTONIC)
  end
end
