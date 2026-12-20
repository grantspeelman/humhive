require_relative "../spec_helper"
require "digest"
require "fileutils"
require "open3"

# Argument and hash-file checks for the shared Playwright installer. These
# never download browsers: fetch stops on usage or a missing extra hash file,
# and install talks to a stub playwright.
describe "Playwright install-browsers.sh" do
  BROWSERS_REPO = File.expand_path("../../..", __dir__)
  SCRIPT = File.join(BROWSERS_REPO, ".sandbox/humhive/playwright/install-browsers.sh")

  def arch
    case `uname -m`.strip
    when "x86_64" then "amd64"
    when "aarch64", "arm64" then "arm64"
    else
      raise "unsupported architecture for Playwright hash files"
    end
  end

  def installer_dir
    dest = File.join(dir, "playwright")
    FileUtils.mkdir_p(dest)
    FileUtils.cp(SCRIPT, File.join(dest, "install-browsers.sh"))
    dest
  end

  def write_hash(path, zip_name, contents)
    FileUtils.mkdir_p(File.dirname(path))
    sum = Digest::SHA256.hexdigest(contents)
    File.write(path, "#{sum}  #{zip_name}\n")
    sum
  end

  def plant_zip(cache, zip_name, contents)
    local = zip_name.sub(%r{\A.*?builds/}, "builds/")
    full = File.join(cache, local)
    FileUtils.mkdir_p(File.dirname(full))
    File.write(full, contents)
  end

  def stub_playwright
    bin = File.join(dir, "bin")
    FileUtils.mkdir_p(bin)
    log = File.join(dir, "playwright-args")
    path = File.join(bin, "playwright")
    File.write(path, <<~SH)
      #!/bin/bash
      printf '%s\\n' "$@" > #{log.inspect}
    SH
    File.chmod(0o755, path)
    [bin, log]
  end

  def run_installer(*args, path_prefix: nil)
    env = {}
    env["PATH"] = "#{path_prefix}:#{ENV.fetch('PATH')}" if path_prefix
    Open3.capture2e(env, "bash", File.join(installer_dir, "install-browsers.sh"), *args)
  end

  it "reads an extra .sha256 file" do
    cache = File.join(dir, "cache")
    FileUtils.mkdir_p(cache)
    write_hash(File.join(installer_dir, "browsers-#{arch}.sha256"), "builds/chromium.zip", "chromium")
    extra = File.join(dir, "extra-webkit.sha256")

    out, status = run_installer("fetch", arch, cache, extra)
    _(status.success?).must_equal false, out
    _(out).must_include "cannot read #{extra}"
  end

  it "rejects a browser name on fetch" do
    cache = File.join(dir, "cache")
    FileUtils.mkdir_p(cache)

    out, status = run_installer("fetch", arch, cache, "chromium")
    _(status.exitstatus).must_equal 2, out
    _(out).must_include "usage:"
  end

  it "installs the named browsers from extra hash files" do
    cache = File.join(dir, "cache")
    browsers = File.join(dir, "browsers")
    FileUtils.mkdir_p(cache)
    write_hash(File.join(installer_dir, "browsers-#{arch}.sha256"), "builds/chromium.zip", "chromium")
    extra = File.join(dir, "extra-webkit.sha256")
    write_hash(extra, "builds/webkit.zip", "webkit")
    plant_zip(cache, "builds/chromium.zip", "chromium")
    plant_zip(cache, "builds/webkit.zip", "webkit")
    bin, log = stub_playwright

    out, status = run_installer("install", arch, cache, browsers, extra, "chromium", "webkit",
                                path_prefix: bin)
    _(status.success?).must_equal true, out
    _(File.read(log).split).must_equal %w[install chromium webkit]
  end

  it "defaults a three-argument install to Chromium" do
    cache = File.join(dir, "cache")
    browsers = File.join(dir, "browsers")
    FileUtils.mkdir_p(cache)
    write_hash(File.join(installer_dir, "browsers-#{arch}.sha256"), "builds/chromium.zip", "chromium")
    plant_zip(cache, "builds/chromium.zip", "chromium")
    bin, log = stub_playwright

    out, status = run_installer("install", arch, cache, browsers, path_prefix: bin)
    _(status.success?).must_equal true, out
    _(File.read(log).split).must_equal %w[install chromium]
  end
end
