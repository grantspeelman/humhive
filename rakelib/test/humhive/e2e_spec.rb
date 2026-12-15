require_relative "../spec_helper"
require_relative "../../lib/humhive/e2e"
require "json"
require "stringio"

describe Humhive::E2e do
  # A fake for the commands: records each with its environment and
  # directory, fails the ones named in fail, and for npm ci installs the
  # package at installs.
  class FakeE2eCommands
    attr_reader :commands
    attr_accessor :fail, :installs

    def initialize(root)
      @root = root
      @commands = []
      @fail = []
      @installs = "1.63.0"
    end

    def call(env, *command, chdir:, capture:)
      @commands << { env: env, command: command, chdir: chdir, capture: capture,
                     home_existed: env["HUMHIVE_E2E_HOME"] && File.directory?(env["HUMHIVE_E2E_HOME"]) }
      return ["#{command.first} broke", false] if fail.include?(command.first)

      if command.first(2) == %w[npm ci]
        package = File.join(@root, "e2e/node_modules/@playwright/test/package.json")
        FileUtils.mkdir_p(File.dirname(package))
        File.write(package, JSON.generate("version" => installs))
      end
      ["", true]
    end
  end

  let(:commands) { FakeE2eCommands.new(dir) }
  let(:out) { StringIO.new }
  let(:e2e) { Humhive::E2e.new(root: dir, out: out, run: commands) }

  def pin(mise: "1.63.0", package: "1.63.0")
    write("mise.toml", %([tools]\ngo = "1.27.4"\n"npm:playwright" = "#{mise}"\n))
    write("e2e/package.json", JSON.generate("devDependencies" => { "@playwright/test" => package }))
  end

  def installed(version)
    write("e2e/node_modules/@playwright/test/package.json", JSON.generate("version" => version))
  end

  before do
    pin
    write("internal/storepage/dist/index.html", "<html>")
  end

  it "installs the packages, builds the e2e binary and runs Playwright with it and a fresh home" do
    e2e.run

    _(commands.commands.map { |c| [c[:command], c[:chdir]] }).must_equal [
      [%w[npm ci --ignore-scripts --no-audit --no-fund], File.join(dir, "e2e")],
      [%w[go build -tags e2e -o bin/humhive-e2e ./cmd/humhive], dir],
      [%w[npx playwright test --trace off], File.join(dir, "e2e")]
    ]
    playwright = commands.commands.last
    _(playwright[:env]["HUMHIVE_E2E_BIN"]).must_equal File.join(dir, "bin/humhive-e2e")
    _(playwright[:home_existed]).must_equal true
    _(File.exist?(playwright[:env]["HUMHIVE_E2E_HOME"])).must_equal false
    _(playwright[:capture]).must_equal false
    _(out.string).must_include "e2e: passed"
  end

  it "runs only the projects it's given" do
    installed("1.63.0")

    Humhive::E2e.new(root: dir, projects: %w[chromium webkit], out: out, run: commands).run

    _(commands.commands.last[:command]).must_equal %w[npx playwright test --trace off --project chromium --project webkit]
  end

  it "doesn't reinstall the pinned version" do
    installed("1.63.0")

    e2e.run

    _(commands.commands.map { |c| c[:command].first }).must_equal %w[go npx]
  end

  it "reinstalls another version" do
    installed("1.62.0")

    e2e.run

    _(commands.commands.first[:command].first(2)).must_equal %w[npm ci]
  end

  it "fails when the pins differ, before running anything" do
    pin(package: "^1.63.0")

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_include 'pins @playwright/test at "^1.63.0"'
    _(error.message).must_include '"1.63.0"'
    _(commands.commands).must_be_empty
  end

  it "fails when the page isn't built" do
    FileUtils.rm(File.join(dir, "internal/storepage/dist/index.html"))

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_include "rake page:build"
    _(commands.commands).must_be_empty
  end

  it "fails when a command fails, with its output" do
    commands.fail << "go"

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_include "go build -tags e2e -o bin/humhive-e2e ./cmd/humhive failed:\ngo broke"
  end

  it "fails when Playwright fails" do
    installed("1.63.0")
    commands.fail << "npx"

    error = _ { e2e.run }.must_raise Humhive::Error
    _(error.message).must_include "npx playwright test --trace off failed"
  end

  it "runs real commands in the given directory, capturing or not" do
    real = Humhive::E2e.new(root: dir)

    output, ok = real.send(:execute, { "X" => "1" }, "sh", "-c", 'echo "$X"; pwd', chdir: dir, capture: true)
    _(ok).must_equal true
    _(output.lines(chomp: true).map { |l| l.start_with?("/") ? File.realpath(l) : l }).must_equal ["1", File.realpath(dir)]

    _(real.send(:execute, {}, "true", chdir: dir, capture: false)).must_equal ["", true]
    _(real.send(:execute, {}, "false", chdir: dir, capture: false)).must_equal ["", false]
  end
end
