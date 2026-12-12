require_relative "../spec_helper"

describe Humhive::GoVet do
  let(:vets_clean) { "package good\n\nimport \"fmt\"\n\nfunc Good() { fmt.Println(\"ok\") }\n" }
  # Printf with %d of a string: go vet's printf check fails it.
  let(:vet_error) { "package bad\n\nimport \"fmt\"\n\nfunc Bad() { fmt.Printf(\"%d\\n\", \"s\") }\n" }

  before { go_module }

  it "passes clean packages" do
    write("good/good.go", vets_clean)

    _, err = capture_subprocess_io { Humhive::GoVet.new(["good/good.go"], root: dir).run }

    _(err).must_be_empty
  end

  it "fails naming only the directories that fail, as given" do
    write("good/good.go", vets_clean)
    write("bad/bad.go", vet_error)
    write("bad/more.go", "package bad\n")

    error, _, err = raising_error do
      Humhive::GoVet.new(["good/good.go", "bad/bad.go", "bad/more.go"], root: dir).run
    end

    _(error.message).must_equal "go vet failed in bad"
    _(err).must_match(/wrong type string/)
  end

  it "skips directories that don't exist" do
    _ { Humhive::GoVet.new(["gone/file.go"], root: dir).run }.must_be_silent
  end

  describe "without go" do
    it "says it isn't on PATH" do
      write("good/good.go", vets_clean)

      error, = with_path(dir) { raising_error { Humhive::GoVet.new(["good/good.go"], root: dir).run } }

      _(error.message).must_equal "go not found on PATH"
    end
  end
end
