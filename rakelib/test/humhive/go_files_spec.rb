require_relative "../spec_helper"

describe Humhive::GoFiles do
  describe "with explicit files" do
    describe "in a repository" do
      it "returns them relative to the repository root" do
        git_repo
        FileUtils.mkdir_p(File.join(dir, "sub"))

        root, files = Humhive::GoFiles.find(["main.go", "../top.go", File.join(dir, "pkg/a.go")],
                                            base: File.join(dir, "sub"))

        _(root).must_equal dir
        _(files).must_equal ["sub/main.go", "top.go", "pkg/a.go"]
      end
    end

    describe "outside a repository" do
      it "returns them relative to the directory rake started in" do
        root, files = Humhive::GoFiles.find(["a.go", "pkg/b.go"], base: dir)

        _(root).must_equal dir
        _(files).must_equal ["a.go", "pkg/b.go"]
      end
    end

    it "rejects names that aren't valid UTF-8" do
      error = _ { Humhive::GoFiles.find(["bad\xFF.go"], base: Dir.pwd) }.must_raise Humhive::Error

      _(error.message).must_equal "\"bad\\xFF.go\" isn't valid UTF-8"
    end
  end

  describe "with staged files" do
    describe "outside a repository" do
      it "fails" do
        error = _ { Humhive::GoFiles.find([], base: dir) }.must_raise Humhive::Error

        _(error.message).must_equal "#{dir} isn't in a git repository, so there are no staged files"
      end
    end

    it "returns only the added, modified and renamed Go files" do
      git_repo
      # Different contents, so git's rename detection pairs only the rename.
      write("kept.go", go_source("kept"))
      write("deleted.go", go_source("deleted"))
      write("old_name.go", go_source("renamed"))
      git("add", ".")
      git("commit", "-q", "-m", "start")

      write("kept.go", go_source("kept, changed"))  # modified
      write("pkg/added.go", go_source("added"))     # added
      write("notes.txt", "not Go")                  # not Go
      git("rm", "-q", "deleted.go")                 # deleted
      git("mv", "old_name.go", "new_name.go")       # renamed
      git("add", "kept.go", "pkg/added.go", "notes.txt")
      write("untracked.go", go_source("untracked")) # not staged

      _, files = Humhive::GoFiles.find([], base: dir)

      _(files.sort).must_equal %w[kept.go new_name.go pkg/added.go]
    end

    it "returns them relative to the repository root from a subdirectory" do
      git_repo
      write("top.go", formatted)
      write("sub/inner.go", formatted)
      git("add", ".")

      root, files = Humhive::GoFiles.find([], base: File.join(dir, "sub"))

      _(root).must_equal dir
      _(files.sort).must_equal ["sub/inner.go", "top.go"]
    end

    it "returns nothing when nothing is staged" do
      git_repo

      _, files = Humhive::GoFiles.find([], base: dir)

      _(files).must_be_empty
    end

    # git -z output is never quoted, so a space or a non-ASCII name comes
    # back as it is, whichever way core.quotePath is set.
    describe "with unusual names" do
      def stage_unusual_names(quote_path:)
        git_repo
        git("config", "core.quotePath", quote_path)
        write("with space.go", formatted)
        write("héllo.go", formatted)
        git("add", ".")
        Humhive::GoFiles.find([], base: dir)
      end

      def must_be_the_unusual_names(root, files)
        _(files.sort).must_equal ["héllo.go", "with space.go"]
        _(files.map(&:encoding).uniq).must_equal [Encoding::UTF_8]
        # Any name that isn't valid in its encoding, listed if this fails.
        _(files.reject(&:valid_encoding?)).must_be_empty
        files.each { |file| _(File.join(root, file)).path_must_exist }
      end

      %w[true false].each do |quote_path|
        describe "with core.quotePath=#{quote_path}" do
          it "returns them unquoted" do
            must_be_the_unusual_names(*stage_unusual_names(quote_path:))
          end
        end
      end

      # With no locale (LANG and LC_ALL unset, as in CI's container) Ruby
      # reads subprocess output as US-ASCII, where a non-ASCII name is invalid.
      describe "without a UTF-8 locale" do
        it "returns them as UTF-8" do
          with_default_external(Encoding::US_ASCII) do
            must_be_the_unusual_names(*stage_unusual_names(quote_path: "true"))
          end
        end
      end
    end
  end

  describe "when git fails" do
    # A repository git refuses to use is an error with git's reason, not "no
    # repository", for explicit files as well as staged ones.
    it "reports a repository someone else owns" do
      git_repo

      with_env("GIT_TEST_ASSUME_DIFFERENT_OWNER" => "1") do
        [["a.go"], []].each do |file_args|
          error = _ { Humhive::GoFiles.find(file_args, base: dir) }.must_raise Humhive::Error

          _(error.message).must_match(/\Agit rev-parse failed in #{Regexp.escape(dir)}: fatal: detected dubious ownership/)
        end
      end
    end

    # Only git's own message decides "no repository", not a path that
    # happens to contain the same words.
    it "isn't fooled by a directory named like git's message" do
      repo = git_repo(File.join(dir, "not a git repository"))

      with_env("GIT_TEST_ASSUME_DIFFERENT_OWNER" => "1") do
        error = _ { Humhive::GoFiles.find(["a.go"], base: repo) }.must_raise Humhive::Error

        _(error.message).must_match(/dubious ownership/)
      end
    end

    it "reports an unreadable index" do
      git_repo
      write(".git/index", "not an index")

      error = _ { Humhive::GoFiles.find([], base: dir) }.must_raise Humhive::Error

      _(error.message).must_match(/\Agit diff failed in #{Regexp.escape(dir)}: fatal: .*index/)
    end
  end
end
