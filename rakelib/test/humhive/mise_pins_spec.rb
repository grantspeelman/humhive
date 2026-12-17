require_relative "../spec_helper"
require_relative "../../lib/humhive/mise_pins"

describe Humhive::MisePins do
  it "reads the versions in the [tools] table" do
    path = write("mise.toml", <<~TOML)
      # Toolchain.
      [tools]
      go = "1.27.4"
      "npm:playwright" = "1.63.0"
        ruby="4.0.10"
    TOML

    _(Humhive::MisePins.read(path)).must_equal(
      "go" => "1.27.4", "npm:playwright" => "1.63.0", "ruby" => "4.0.10"
    )
  end

  it "reads a backend tool whose name has a slash" do
    path = write("mise.toml", %([tools]\n"github:NEXL-LTS/agent-apropos" = "0.5.0"\n))

    _(Humhive::MisePins.read(path)).must_equal("github:NEXL-LTS/agent-apropos" => "0.5.0")
  end

  it "ignores other tables" do
    path = write("mise.toml", <<~TOML)
      [settings]
      go = "not a pin"
      [tools]
      node = "26.13.1"
      [env]
      ruby = "not a pin either"
    TOML

    _(Humhive::MisePins.read(path)).must_equal("node" => "26.13.1")
  end

  it "reads the version from an inline table" do
    path = write("mise.toml", <<~TOML)
      [tools]
      flutter = { version = "3.50.3", os = ["linux/x64", "macos", "windows"] }
      "npm:x" = {os = ["macos"], version="1.2.3"}
      other = { os = ["macos"] } # version = "not this"
    TOML

    _(Humhive::MisePins.read(path)).must_equal("flutter" => "3.50.3", "npm:x" => "1.2.3")
  end

  it "ignores a trailing comment, even one with quotes in it" do
    path = write("mise.toml", %([tools]\ngo = "1.27.4" # not "1.28"\n))

    _(Humhive::MisePins.read(path)).must_equal("go" => "1.27.4")
  end

  it "reads the repository's own mise.toml" do
    pins = Humhive::MisePins.read(File.expand_path("../../../mise.toml", __dir__))

    _(pins.keys).must_include "ruby"
    _(pins["ruby"]).must_match(/\A\d+\.\d+\.\d+\z/)
    _(pins["flutter"]).must_match(/\A\d+\.\d+\.\d+\z/)
  end
end
