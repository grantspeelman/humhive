require_relative "../spec_helper"
require "json"
require "open3"
require "shellwords"
require "fileutils"

# Checks for the Grok Build cloud scripts. Runtime examples use a temporary
# tree and stub install scripts; they do not run the cloud install.
describe "Grok Build environment" do
  GROK_REPO = File.expand_path("../../..", __dir__)

  def read(rel) = File.read(File.join(GROK_REPO, rel), encoding: Encoding::UTF_8)

  def env_json = JSON.parse(read(".cursor/environment.json"))

  def playwright_arch
    case `uname -m`.strip
    when "x86_64" then "amd64"
    when "aarch64", "arm64" then "arm64"
    else
      raise "unsupported architecture for Playwright hash files"
    end
  end

  # Hide /workspace and /agent/repos so a non-checkout cannot pick up this
  # VM's cloud fallbacks and start a real install.
  def run_bash(command, chdir:)
    hide = File.join(dir, "hide-cloud-fallbacks")
    FileUtils.mkdir_p(hide)
    inner = <<~SH
      set -euo pipefail
      hide=$1
      work=$2
      cmd=$3
      if [ -d /workspace ]; then mount --bind "$hide" /workspace; fi
      if [ -d /agent/repos ]; then mount --bind "$hide" /agent/repos; fi
      cd "$work"
      exec bash -c "$cmd"
    SH
    out, status = Open3.capture2e(
      "unshare", "--user", "--map-root-user", "--mount",
      "bash", "-c", inner, "humhive-spec", hide, chdir, command
    )
    return [out, status] if status.success? || !unshare_failed?(out)

    workspace_checkout = File.file?("/workspace/mise.toml") && File.file?("/workspace/AGENTS.md")
    raise "cannot hide cloud fallbacks: #{out}" if workspace_checkout

    Open3.capture2e("bash", "-c", command, chdir: chdir)
  end

  def unshare_failed?(out)
    out.include?("unshare:") || out.include?("Operation not permitted")
  end

  def humhive_tree
    tree = File.join(dir, "checkout")
    FileUtils.mkdir_p(File.join(tree, ".cursor"))
    File.write(File.join(tree, "mise.toml"), "[tools]\n")
    File.write(File.join(tree, "AGENTS.md"), "agents\n")
    tree
  end

  it "runs the environment.json install commands against stub scripts" do
    tree = humhive_tree
    File.write(File.join(tree, ".cursor/install-mise.sh"), <<~SH)
      #!/bin/bash
      echo mise-stub > "#{tree}/mise-stub-ran"
    SH
    File.write(File.join(tree, ".cursor/install.sh"), <<~SH)
      #!/bin/bash
      echo install-stub > "#{tree}/install-stub-ran"
    SH

    out, status = run_bash(env_json["baseInstall"], chdir: tree)
    _(status.success?).must_equal true, out
    _(File.read(File.join(tree, "mise-stub-ran"))).must_equal "mise-stub\n"

    out, status = run_bash(env_json["install"], chdir: tree)
    _(status.success?).must_equal true, out
    _(File.read(File.join(tree, "install-stub-ran"))).must_equal "install-stub\n"
  end

  it "fails environment.json install commands outside a Humhive checkout" do
    empty = File.join(dir, "not-a-checkout")
    FileUtils.mkdir_p(empty)

    out, status = run_bash(env_json["baseInstall"], chdir: empty)
    _(status.success?).must_equal false, out
    _(out).must_include "cannot find the Humhive checkout"

    out, status = run_bash(env_json["install"], chdir: empty)
    _(status.success?).must_equal false, out
    _(out).must_include "cannot find the Humhive checkout"
  end

  it "fails .cursor/install.sh outside a Humhive checkout" do
    empty = File.join(dir, "not-a-checkout")
    FileUtils.mkdir_p(empty)
    script = File.join(GROK_REPO, ".cursor/install.sh")

    out, status = run_bash("bash #{Shellwords.escape(script)}", chdir: empty)
    _(status.success?).must_equal false, out
    _(out).must_include "cannot find the Humhive checkout"
  end

  it "fails .cursor/install.sh when a Playwright hash file is missing" do
    tree = humhive_tree
    FileUtils.mkdir_p(File.join(tree, ".sandbox/humhive/playwright"))
    FileUtils.cp(File.join(GROK_REPO, ".cursor/install.sh"), File.join(tree, ".cursor/install.sh"))
    FileUtils.cp(
      File.join(GROK_REPO, ".sandbox/humhive/playwright/install-browsers.sh"),
      File.join(tree, ".sandbox/humhive/playwright/install-browsers.sh")
    )
    arch = playwright_arch
    File.write(File.join(tree, ".sandbox/humhive/playwright/browsers-#{arch}.sha256"), "unused\n")

    out, status = run_bash("bash #{Shellwords.escape(File.join(tree, ".cursor/install.sh"))}", chdir: tree)
    _(status.success?).must_equal false, out
    _(out).must_include "missing"
    _(out).must_include "webkit-#{arch}.sha256"
  end

  it "keeps the required install steps in .cursor/install.sh" do
    install = read(".cursor/install.sh")
    _(install).must_include "mise install --locked"
    _(install).must_include "lefthook"
    _(install).must_include "install-browsers.sh"
    _(install).must_include "hash-checked"
    _(install).must_include "bash .cursor/install-mise.sh"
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
    _(mise).must_include "/usr/local/bin/mise --version"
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
      _(File.file?(File.join(GROK_REPO, rel))).must_equal true, rel
    end

    _(read(".cursor/playwright/webkit-amd64.sha256"))
      .must_include "webkit-ubuntu-24.04.zip"
    _(read(".cursor/playwright/webkit-arm64.sha256"))
      .must_include "webkit-ubuntu-24.04-arm64.zip"
  end
end
