# The tool versions pinned in a mise.toml, for the smoke test
# (sandbox_smoke_test.rb) to compare the installed tools against.

module Humhive
  module MisePins
    # A tool's line in the [tools] table: its name, then either its version
    # (`go = "1.27.4"`, `"npm:playwright" = "1.63.0"`,
    # `"github:NEXL-LTS/agent-apropos" = "0.5.0"`) or an inline table
    # with a version key (`flutter = { version = "3.50.3", os = [...] }`).
    PIN = /\A\s*"?([\w:.\/-]+)"?\s*=\s*(?:"([^"]*)"|\{[^}]*?\bversion\s*=\s*"([^"]*)")/

    # The versions in the file's [tools] table, by tool name. Other tables
    # and trailing comments are ignored.
    def self.read(path)
      table = nil
      File.foreach(path).each_with_object({}) do |line, pins|
        if (header = line.match(/\A\s*\[([^\]]+)\]/))
          table = header[1].strip
        elsif table == "tools" && (pin = line.match(PIN))
          pins[pin[1]] = pin[2] || pin[3]
        end
      end
    end
  end
end
