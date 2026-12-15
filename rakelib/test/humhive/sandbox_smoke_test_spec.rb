require_relative "../spec_helper"
require_relative "../../lib/humhive/sandbox_smoke_test"

describe Humhive::SandboxSmokeTest do
  describe ".go_mod_tools" do
    it "reads a tool block and single tool lines" do
      path = write("go.mod", <<~GOMOD)
        module example.com/m

        go 1.27

        tool (
        \tgithub.com/99designs/gqlgen // codegen
        \tgithub.com/rillig/gobco
        )

        tool golang.org/x/tools/cmd/stringer

        require example.com/tool v1.0.0
      GOMOD

      _(Humhive::SandboxSmokeTest.go_mod_tools(path)).must_equal %w[gqlgen gobco stringer]
    end

    it "names a tool with a major-version suffix after the element before it" do
      path = write("go.mod", "module m\n\ntool (\n\texample.com/thing/v2\n\texample.com/v3/cmd/other\n)\n\ntool example.com/single/v10\n")

      _(Humhive::SandboxSmokeTest.go_mod_tools(path)).must_equal %w[thing other single]
    end
  end

  it "runs every tool in the root go.mod offline, gqlgen and gobco included" do
    tools = Humhive::SandboxSmokeTest.go_mod_tools(File.expand_path("../../../go.mod", __dir__))
    checked = Humhive::SandboxSmokeTest::GO_TOOLS.map(&:first)

    _(checked).must_include "gqlgen"
    _(checked).must_include "gobco"
    _(checked.sort).must_equal tools.sort
  end

  describe ".flutter_machine?" do
    it "is true on x86_64 only, as mise.toml's os option for flutter says" do
      _(Humhive::SandboxSmokeTest.flutter_machine?("x86_64")).must_equal true
      _(Humhive::SandboxSmokeTest.flutter_machine?("aarch64")).must_equal false
    end

    it "matches the os option in mise.toml" do
      line = File.foreach(File.expand_path("../../../mise.toml", __dir__)).find { |l| l.start_with?("flutter =") }

      _(line).must_include 'os = ["linux/x64", "macos", "windows"]'
    end
  end

  describe ".e2e_suite?" do
    it "is true only for a checkout with e2e/package-lock.json, as setup.sh's has_e2e" do
      _(Humhive::SandboxSmokeTest.e2e_suite?(dir)).must_equal false
      write("e2e/package-lock.json", "{}")
      _(Humhive::SandboxSmokeTest.e2e_suite?(dir)).must_equal true
      _(File.read(File.expand_path("../../../.sandbox/humhive/files/setup.sh", __dir__)))
        .must_include "has_e2e() { [ -f e2e/package-lock.json ]; }"
    end
  end
end
