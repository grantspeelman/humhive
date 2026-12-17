# The check behind `rake docs:links` (rakelib/docs.rake): every link in a
# Markdown file git tracks must lead somewhere. remark (remark-cli) with the
# remark-validate-links plugin does the checking: a relative link must point
# at a file or directory that exists, and a #fragment on a Markdown file at a
# heading it has, by GitHub's anchor rules (github-slugger). External links
# aren't checked. Its settings are in tools/remark/.remarkrc.json, so a hand
# run sees the same.
#
# Limits:
# - `repository: false` in the settings stops it taking links to github.com
#   permalinks at old commits for local paths, but then a link starting with
#   / (root-relative) isn't checked, and a GitHub line anchor (#L12) is taken
#   for a heading and always reported missing, so docs don't use line anchors.
# - A target only has to exist in the checkout: an untracked file counts.
# - Raw HTML isn't read: a link in <a href="..."> isn't checked, and a link
#   to an anchor made by <a name="..."> or id="..." is reported missing.
#
# remark and the plugin are pinned in tools/remark/package.json and locked in
# its package-lock.json. mise can't hold the plugin, as it installs one npm
# package per tool and remark-cli wouldn't find a plugin installed apart from
# it. The task installs them (npm ci, with mise's Node) when node_modules
# wasn't installed from the lockfile as it is now: after npm ci it records
# the lockfile's SHA-256 in node_modules/.humhive-lock-sha256.

require "digest"
require "fileutils"
require "json"
require "open3"
require_relative "error"

module Humhive
  class DocLinks
    TOOLS = "tools/remark"
    REMARK = "#{TOOLS}/node_modules/.bin/remark".freeze
    CONFIG = "#{TOOLS}/.remarkrc.json".freeze
    LOCKFILE = "#{TOOLS}/package-lock.json".freeze
    STAMP = "#{TOOLS}/node_modules/.humhive-lock-sha256".freeze
    # How remark-validate-links tags each finding in remark's report.
    FINDING = "remark-validate-links:"

    # root is the repository. Commands run through open3 (Open3, or a fake
    # in the specs).
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      files = markdown_files
      digest = lockfile_digest
      install(digest) unless installed?(digest)
      begin
        output, errors, status = @open3.capture3(REMARK, "--rc-path", CONFIG, "--frail", "--quiet", "--no-stdout",
                                                 "--no-color", *files, chdir: @root, stdin_data: "")
      rescue SystemCallError => e
        fail! "couldn't run remark: #{e.message}"
      end
      report = "#{errors}#{output}"
      unless status.success?
        if report.include?(FINDING)
          fail! "remark-validate-links found links that lead nowhere (#{CONFIG}):\n#{report}" \
                "Point each at a file that exists, and a heading it has (GitHub's anchor for it)."
        end
        fail! "remark failed (exit #{status.exitstatus}):\n#{report}"
      end
      @out.puts "docs:links: #{files.size} Markdown #{files.size == 1 ? 'file' : 'files'} checked " \
                "with remark-validate-links, no broken links"
    end

    private

    # The Markdown files git tracks, relative to the repository.
    def markdown_files
      output, errors, status = @open3.capture3("git", "ls-files", "-z", "--", "*.md", chdir: @root, stdin_data: "")
      fail! "git ls-files failed (exit #{status.exitstatus}):\n#{errors}#{output}" unless status.success?
      output.split("\0").reject(&:empty?)
    rescue SystemCallError => e
      fail! "couldn't run git: #{e.message}"
    end

    # The SHA-256 of the lockfile, after checking it and package.json are
    # there and are JSON.
    def lockfile_digest
      ["#{TOOLS}/package.json", LOCKFILE].each do |name|
        JSON.parse(File.read(path(name)))
      rescue SystemCallError, JSON::ParserError => e
        fail! "can't read #{name} (#{e.class}: #{e.message.lines.first&.strip})"
      end
      Digest::SHA256.file(path(LOCKFILE)).hexdigest
    end

    # Whether node_modules was installed from the lockfile as it is now.
    def installed?(digest)
      File.file?(path(STAMP)) && File.read(path(STAMP)).strip == digest
    end

    def install(digest)
      @out.puts "docs:links: installing remark (npm ci in #{TOOLS})"
      begin
        output, status = @open3.capture2e("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund",
                                          chdir: path(TOOLS))
      rescue SystemCallError => e
        fail! "couldn't run npm (is mise's Node installed? `mise install`): #{e.message}"
      end
      fail! "npm ci in #{TOOLS} failed:\n#{output}" unless status.success?
      FileUtils.mkdir_p(File.dirname(path(STAMP)))
      File.write(path(STAMP), "#{digest}\n")
    end

    def path(name) = File.join(@root, name)

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
