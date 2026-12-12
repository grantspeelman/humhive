require_relative "../test_helper"

class GoVetTest < Minitest::Test
  include TestHelpers

  VETS_CLEAN = "package good\n\nimport \"fmt\"\n\nfunc Good() { fmt.Println(\"ok\") }\n".freeze
  # Printf with %d of a string: go vet's printf check fails it.
  VET_ERROR = "package bad\n\nimport \"fmt\"\n\nfunc Bad() { fmt.Printf(\"%d\\n\", \"s\") }\n".freeze

  def test_clean_packages_pass
    in_tmpdir do |dir|
      go_module(dir)
      file = write(dir, "good/good.go", VETS_CLEAN)

      capture_subprocess_io { Humhive::GoVet.new([file]).run }
    end
  end

  def test_only_failing_directories_are_reported
    in_tmpdir do |dir|
      go_module(dir)
      good = write(dir, "good/good.go", VETS_CLEAN)
      bad = write(dir, "bad/bad.go", VET_ERROR)
      also_bad = write(dir, "bad/more.go", "package bad\n")

      error = nil
      _, err = capture_subprocess_io do
        error = assert_raises(Humhive::Error) { Humhive::GoVet.new([good, bad, also_bad]).run }
      end

      assert_equal "go vet failed in #{File.join(dir, 'bad')}", error.message
      assert_match(/wrong type string/, err)
    end
  end

  def test_missing_directories_are_skipped
    Humhive::GoVet.new(["/no/such/dir/file.go"]).run
  end

  def test_missing_go
    in_tmpdir do |dir|
      go_module(dir)
      file = write(dir, "good/good.go", VETS_CLEAN)

      error = with_path(dir) do
        assert_raises(Humhive::Error) { Humhive::GoVet.new([file]).run }
      end

      assert_equal "go not found on PATH", error.message
    end
  end
end
