require_relative "../spec_helper"
require "json"

# Structural checks for the Grok Build cloud scripts. These read the pins
# and wiring; they do not run the cloud install.
describe "Grok Build environment" do
  REPO = File.expand_path("../../..", __dir__)

  def read(rel) = File.read(File.join(REPO, rel), encoding: Encoding::UTF_8)

  def env_json = JSON.parse(read(".cursor/environment.json"))

  it "has environment.json invoke the mise and toolchain install scripts" do
    _(env_json["baseInstall"]).must_include ".cursor/install-mise.sh"
    _(env_json["install"]).must_include ".cursor/install.sh"
    _(env_json["baseInstall"]).must_include "mise.toml"
    _(env_json["baseInstall"]).must_include "AGENTS.md"
    _(env_json["install"]).must_include "mise.toml"
    _(env_json["install"]).must_include "AGENTS.md"
  end

  it "keeps MISE_VERSION and the tarball SHA-256 pins in step with the sandbox image and Claude hook" do
    mise = read(".cursor/install-mise.sh")
    docker = read(".sandbox/humhive/humhive.dockerfile")
    session = read(".claude/hooks/session-start.sh")

    version = mise[/^MISE_VERSION=(\S+)/, 1]
    _(version).wont_be_nil
    _(docker).must_include "ARG MISE_VERSION=#{version}"
    _(session).must_include "mise_version=#{version}"

    x64 = mise[/^MISE_SHA256_X64=(\h{64})/, 1]
    arm64 = mise[/^MISE_SHA256_ARM64=(\h{64})/, 1]
    _(x64).wont_be_nil
    _(arm64).wont_be_nil
    _(docker).must_include "ARG MISE_SHA256_AMD64=#{x64}"
    _(docker).must_include "ARG MISE_SHA256_ARM64=#{arm64}"
  end

  it "keeps the Playwright hash files the Grok install uses" do
    install = read(".cursor/install.sh")
    _(install).must_include ".sandbox/humhive/playwright/install-browsers.sh"
    _(install).must_include ".sandbox/humhive/playwright/browsers-"
    _(install).must_include ".cursor/playwright/webkit-"

    %w[
      .sandbox/humhive/playwright/browsers-amd64.sha256
      .sandbox/humhive/playwright/browsers-arm64.sha256
      .cursor/playwright/webkit-amd64.sha256
      .cursor/playwright/webkit-arm64.sha256
    ].each do |rel|
      _(File.file?(File.join(REPO, rel))).must_equal true, rel
    end

    _(read(".cursor/playwright/webkit-amd64.sha256"))
      .must_include "webkit-ubuntu-24.04.zip"
    _(read(".cursor/playwright/webkit-arm64.sha256"))
      .must_include "webkit-ubuntu-24.04-arm64.zip"
  end
end
