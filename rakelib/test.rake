# Tests for the classes behind the Rake tasks (rakelib/lib/humhive/), in
# test/. They use minitest, which ships with Ruby.

require "rake/testtask"

Rake::TestTask.new(:test) do |t|
  t.description = "Run the tests for the Rake tasks (test/)"
  t.libs = ["test"]
  t.pattern = "test/**/*_test.rb"
  t.warning = true
end
