require_relative "../spec_helper"
require_relative "../../lib/humhive/local_store"

describe Humhive::LocalStore do
  # A fake humhive-e2e: a shell script that runs body, after writing its
  # arguments and environment where the spec can read them.
  def binary(body)
    path = write("humhive-e2e", <<~SH)
      #!/bin/sh
      echo "$@" > "#{dir}/args"
      echo "$HOME $XDG_DATA_HOME $XDG_STATE_HOME" > "#{dir}/env"
      #{body}
    SH
    File.chmod(0o755, path)
    path
  end

  # What `humhive serve` of the e2e build prints until it has joined.
  STARTED = <<~SH.freeze
    echo "humhive: serving on http://localhost:4747 (apps stored in somewhere)" >&2
    echo "humhive: joining a local test tailnet on 127.0.0.1 (the e2e build), not Tailscale" >&2
    sleep 0.2
    echo "humhive: on the local test tailnet; the store page is at https://127.0.0.1:4848/" >&2
  SH

  let(:home) { File.join(dir, "home") }

  def running?(pid)
    Process.kill(0, pid)
    true
  rescue Errno::ESRCH
    false
  end

  def pid_of(store) = store.instance_variable_get(:@pid)

  it "starts the store in a fresh home, waits for it to join, reads its addresses and stops it" do
    store = Humhive::LocalStore.new(binary: binary("#{STARTED}\nexec sleep 30"), home: home)

    _(store.start).must_be_same_as store
    pid = pid_of(store)
    _(store.url).must_equal "http://localhost:4747"
    _(store.page).must_equal "https://127.0.0.1:4848/"
    _(File.read(File.join(dir, "args"))).must_equal "serve --listen 127.0.0.1:0\n"
    _(File.read(File.join(dir, "env"))).must_equal "#{home} #{home}/data #{home}/state\n"
    _(running?(pid)).must_equal true

    store.stop

    _(running?(pid)).must_equal false
    _(store.log).must_include "the store page is at"
    store.stop # again, as an ensure might
  end

  it "keeps reading what the store prints after it has joined" do
    store = Humhive::LocalStore.new(binary: binary("#{STARTED}\nprintf 'more\\n' >&2\nexec sleep 30"), home: home)
    store.start
    deadline = Process.clock_gettime(Process::CLOCK_MONOTONIC) + 10
    sleep 0.05 until store.log.include?("more") || Process.clock_gettime(Process::CLOCK_MONOTONIC) > deadline
    _(store.log).must_include "more"

    store.stop
  end

  it "fails with what the store printed when it stops before joining" do
    store = Humhive::LocalStore.new(binary: binary("echo 'humhive serve: address in use' >&2\nexit 1"), home: home)

    error = _ { store.start }.must_raise Humhive::Error
    _(error.message).must_match(/\AFAIL: the store \(.*humhive-e2e serve\) stopped before it joined its local tailnet:\n/)
    _(error.message).must_include "humhive serve: address in use"
  end

  it "fails and ends the store when it doesn't join in time" do
    store = Humhive::LocalStore.new(binary: binary("echo starting >&2\nexec sleep 30"), home: home, timeout: 0.3)

    error = _ { store.start }.must_raise Humhive::Error
    _(error.message).must_include "didn't join its local tailnet within 0.3s:\nstarting"
    _(pid_of(store)).must_be_nil
  end

  it "kills a store that doesn't end when asked" do
    store = Humhive::LocalStore.new(binary: binary("trap '' TERM\n#{STARTED}\nwhile :; do sleep 0.1; done"),
                                    home: home, grace: 0.3)
    store.start
    pid = pid_of(store)

    store.stop

    _(running?(pid)).must_equal false
  end

  it "stops a store that has already ended and been reaped" do
    store = Humhive::LocalStore.new(binary: binary("#{STARTED}\nexec sleep 30"), home: home)
    store.start
    pid = pid_of(store)
    Process.kill("KILL", pid)
    Process.wait(pid)

    store.stop # signals a process that's gone, and finds no child to reap

    _(pid_of(store)).must_be_nil
  end

  it "fails when the store joins without saying its local address" do
    joined = 'echo "humhive: on the local test tailnet; the store page is at https://127.0.0.1:4848/" >&2'
    store = Humhive::LocalStore.new(binary: binary("#{joined}\nexec sleep 30"), home: home)

    error = _ { store.start }.must_raise Humhive::Error
    _(error.message).must_include "didn't say its local address"
    _(pid_of(store)).must_be_nil
  end

  it "fails clearly when the binary can't be started" do
    store = Humhive::LocalStore.new(binary: File.join(dir, "missing"), home: home)

    error = _ { store.start }.must_raise Humhive::Error
    _(error.message).must_match(/\AFAIL: can't start the store \(.*missing\): No such file/)
  end
end
