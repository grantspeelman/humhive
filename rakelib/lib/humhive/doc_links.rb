# The check behind `rake docs:links` (rakelib/docs.rake): every link in a
# Markdown file git tracks must lead somewhere. remark (remark-cli) with the
# remark-validate-links plugin does the checking: a relative link must point
# at a file or directory that exists, and a #fragment on a Markdown file at a
# heading it has, by GitHub's anchor rules (github-slugger). External links
# aren't checked. Its settings are in tools/remark/.remarkrc.json, so a hand
# run sees the same. `repository: false` there stops it taking links to
# github.com permalinks at old commits for local paths, but then a link
# starting with / isn't checked, and a GitHub line anchor (#L12) is taken for
# a heading and always reported missing, so docs don't use line anchors. A
# target only has to exist in the checkout: an untracked file counts.
#
# remark and the plugin are pinned in tools/remark/package.json and locked in
# its package-lock.json. mise can't hold the plugin, as it installs one npm
# package per tool and remark-cli wouldn't find a plugin installed apart from
# it. The task installs them (npm ci, with mise's Node) when the pinned
# versions aren't in tools/remark/node_modules.

require "json"
require "open3"
require_relative "error"

module Humhive
  class DocLinks
    TOOLS = "tools/remark"
    REMARK = "#{TOOLS}/node_modules/.bin/remark".freeze
    CONFIG = "#{TOOLS}/.remarkrc.json".freeze

    # root is the repository. Commands run through open3 (Open3, or a fake
    # in the specs).
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
    end

    def run
      files = markdown_files
      install unless installed?
      begin
        output, errors, status = @open3.capture3(REMARK, "--rc-path", CONFIG, "--frail", "--quiet", "--no-stdout",
                                                 "--no-color", *files, chdir: @root, stdin_data: "")
      rescue SystemCallError => e
        fail! "couldn't run remark: #{e.message}"
      end
      unless status.success?
        fail! "remark-validate-links found links that lead nowhere (#{CONFIG}):\n#{errors}#{output}" \
              "Point each at a file that exists, and a heading it has (GitHub's anchor for it)."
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

    # Whether node_modules has every package at the version package.json pins.
    def installed?
      pins = JSON.parse(File.read(File.join(@root, TOOLS, "package.json"))).fetch("devDependencies")
      pins.all? do |name, version|
        manifest = File.join(@root, TOOLS, "node_modules", name, "package.json")
        File.file?(manifest) && JSON.parse(File.read(manifest))["version"] == version
      end
    end

    def install
      @out.puts "docs:links: installing remark (npm ci in #{TOOLS})"
      output, status = @open3.capture2e("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund",
                                        chdir: File.join(@root, TOOLS))
      fail! "npm ci in #{TOOLS} failed:\n#{output}" unless status.success?
    rescue SystemCallError => e
      fail! "couldn't run npm (is mise's Node installed? `mise install`): #{e.message}"
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
