require_relative "../test_helper"

class GoVetTest < Minitest::Test
  include TestHelpers

  VETS_CLEAN = "package good\n\nimport \"fmt\"\n\nfunc Good() { fmt.Println(\"ok\") }\n"
  # Printf with %d of a string: go vet's printf check fails it.
  VET_ERROR = "package bad\n\nimport \"fmt\"\n\nfunc Bad() { fmt.Printf(\"%d\\n\", \"s\") }\n"

  def test_clean_packages_pass
    in_tmpdir do |dir|
      go_module(dir)
      write(dir, "good/good.go", VETS_CLEAN)

      _, err = capture_subprocess_io { Humhive::GoVet.new(["good/good.go"], root: dir).run }

      assert_empty err
    end
  end

  def test_only_failing_directories_are_reported_as_given
    in_tmpdir do |dir|
      go_module(dir)
      write(dir, "good/good.go", VETS_CLEAN)
      write(dir, "bad/bad.go", VET_ERROR)
      write(dir, "bad/more.go", "package bad\n")

      error, _, err = raising_error do
        Humhive::GoVet.new(["good/good.go", "bad/bad.go", "bad/more.go"], root: dir).run
      end

      assert_equal "go vet failed in bad", error.message
      assert_match(/wrong type string/, err)
    end
  end

  def test_missing_directories_are_skipped
    in_tmpdir do |dir|
      assert_silent { Humhive::GoVet.new(["gone/file.go"], root: dir).run }
    end
  end

  def test_missing_go
    in_tmpdir do |dir|
      go_module(dir)
      write(dir, "good/good.go", VETS_CLEAN)

      error, = with_path(dir) { raising_error { Humhive::GoVet.new(["good/good.go"], root: dir).run } }

      assert_equal "go not found on PATH", error.message
    end
  end
end
