# Specs for the classes behind the Rake tasks (rakelib/lib/humhive/), in
# rakelib/test/; give each new class one. They use minitest's spec style; minitest ships with Ruby.
# Rake only loads rakelib/*.rake, so nothing under rakelib/test/ is loaded
# by rake itself.

require "rake/testtask"

Rake::TestTask.new(:test) do |t|
  t.description = "Run the specs for the Rake tasks (rakelib/test/)"
  t.libs = ["rakelib/test"]
  t.pattern = "rakelib/test/**/*_spec.rb"
  t.warning = true
end
