# Checks for the Flutter store page in frontend/. The checks are in
# lib/humhive/.

require_relative "lib/humhive/error"
require_relative "lib/humhive/flutter_cover"

namespace :flutter do
  desc "Check the Flutter tests cover 100% of lines (generated code aside)"
  task :cover do
    Humhive::FlutterCover.new(root: File.expand_path("../frontend", __dir__)).run
  rescue Humhive::Error => e
    abort e.message
  end
end
