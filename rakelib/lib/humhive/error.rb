# A check that failed. The Rake tasks rescue it and exit 1 with its message
# (abort), so there's no backtrace.

module Humhive
  class Error < StandardError; end
end
