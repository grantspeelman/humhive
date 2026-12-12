# The tool versions pinned in a mise.toml, for the smoke test
# (sandbox_smoke_test.rb) to compare the installed tools against.

module Humhive
  module MisePins
    # The versions in the file's [tools] table, by tool name: lines like
    # `go = "1.27.4"` or `"npm:playwright" = "1.63.0"`. Other tables and
    # trailing comments are ignored.
    def self.read(path)
      table = nil
      File.foreach(path).each_with_object({}) do |line, pins|
        if (header = line.match(/\A\s*\[([^\]]+)\]/))
          table = header[1].strip
        elsif table == "tools" && (pin = line.match(/\A\s*"?([\w:.-]+)"?\s*=\s*"([^"]*)"/))
          pins[pin[1]] = pin[2]
        end
      end
    end
  end
end
