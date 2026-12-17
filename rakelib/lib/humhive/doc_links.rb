# The check behind `rake docs:links` (rakelib/docs.rake): every link in a
# Markdown file git tracks must lead somewhere. It reads inline links and
# images (`[text](target)`, `![alt](target)`), reference definitions
# (`[label]: target`) and the href and src attributes of raw HTML, leaving out
# fenced code blocks, inline code spans (across lines too), HTML comments and
# YAML front matter. Block quotes are read as if their > markers weren't there.
#
# External targets (any scheme, such as https: or mailto:, and
# protocol-relative //host) aren't checked. The rest are resolved as GitHub
# does: relative to the linking file's directory, or to the repository root
# with a leading /, after percent-decoding. A target must be a tracked file, or
# a directory holding one; untracked files don't count, so a link to one fails
# on a fresh clone too, and a path that climbs out of the repository fails.
#
# A fragment (#anchor) alone stands for the linking file. On a Markdown file
# it must be a heading's anchor (by GitHub's slug rules, see .slug) or the
# name or id of an HTML element in it. On any other file, or a Markdown file
# linked with ?plain=1, a line anchor (#L12, #L12-L20, either case) must be
# within the file; other fragments there aren't checked.
# Fragments are compared exactly, case included: GitHub's anchors are always
# lower case, and while a browser may still land on #Mixed-Case, nothing
# promises it will, so the check asks for the anchor as GitHub writes it.
#
# Known limits, as this is a line-based reader and not a full CommonMark
# parser:
# - Indented code blocks (4 spaces) aren't recognised, as they'd be confused
#   with list contents; put example links in a fence or in backticks. A fence
#   may be indented any amount inside a list item.
# - Link text may hold one level of nested brackets, and a target two levels
#   of nested parentheses.
# - Only common named HTML entities are decoded (see ENTITIES), besides
#   numeric ones.
# - Which characters are letters (\p{L}) is Ruby's Unicode version, which can
#   differ from GitHub's for recently added ones (for example Arabic
#   U+0870-U+08CF), so a heading using them may get a different anchor.

require "cgi/escape"
require "open3"
require "set"
require_relative "error"

module Humhive
  class DocLinks
    MARKDOWN = /\.(?:md|markdown)\z/i
    # A target with a scheme (https:, mailto:, ...) or protocol-relative.
    EXTERNAL = %r{\A(?:[a-z][a-z0-9+.-]*:|//)}i
    # Block quote markers at the start of a line.
    QUOTE = /\A(?: {0,3}> ?)+/
    # An opening code fence (three or more backticks or tildes), and one
    # inside a list item, which can be indented further.
    FENCE = /\A {0,3}(`{3,}|~{3,})/
    LIST_FENCE = /\A[ \t]*(`{3,}|~{3,})/
    LIST_ITEM = /\A[ \t]*(?:[-*+]|\d+[.)])[ \t]/
    # An inline code span: a run of backticks, its text (which may run onto
    # the next line), and a run of the same length.
    CODE_SPAN = /(?<!`)(`+)(?!`)(.*?)(?<!`)\1(?!`)/m
    # A link destination without angle brackets: no spaces, and up to two
    # levels of balanced parentheses.
    DESTINATION = /(?:[^\s()\\]|\\.|\((?:[^\s()\\]|\\.|\((?:[^\s()\\]|\\.)*\))*\))*/
    TITLE = /(?:\s+(?:"[^"]*"|'[^']*'|\([^)]*\)))?/
    # The destination after `](`, in angle brackets or not, then an optional
    # title.
    INLINE = /\]\(\s*(?:<([^>\n]*)>|(#{DESTINATION}))#{TITLE}\s*\)/
    # A link or image in a heading, whose text is kept (an image has none).
    HEADING_LINK = /(!?)\[([^\]]*)\](?:\(\s*(?:<[^>\n]*>|#{DESTINATION})#{TITLE}\s*\)|\[[^\]]*\])/
    # A reference definition; [^1]: is a footnote, not a link.
    REFERENCE = /\A {0,3}\[(?!\^)[^\]]+\]:\s*(?:<([^>\n]*)>|(\S+))/
    HTML_LINK = /\b(?:href|src)\s*=\s*(?:"([^"]*)"|'([^']*)')/i
    HTML_ANCHOR = /<[a-z][^>]*?\b(?:name|id)\s*=\s*(?:"([^"]*)"|'([^']*)')/i
    ATX = /\A {0,3}(\#{1,6})(?:[ \t]+(.*?))?[ \t]*\z/
    SETEXT = /\A {0,3}(?:=+|-+)[ \t]*\z/
    # Lines that can't be the text of a Setext heading: list items, table
    # rows, HTML and the like.
    NOT_PARAGRAPH = /\A\s*(?:[-*+][ \t]|\d+[.)][ \t]|\||<)/
    LINE_ANCHOR = /\AL(\d+)(?:C\d+)?(?:-L(\d+)(?:C\d+)?)?\z/i
    # Named HTML entities decoded besides those CGI knows (amp, lt, gt, quot,
    # apos) and numeric ones.
    ENTITIES = {
      "nbsp" => "\u00A0", "mdash" => "\u2014", "ndash" => "\u2013", "hellip" => "\u2026", "copy" => "\u00A9",
      "reg" => "\u00AE", "trade" => "\u2122", "laquo" => "\u00AB", "raquo" => "\u00BB", "lsquo" => "\u2018",
      "rsquo" => "\u2019", "ldquo" => "\u201C", "rdquo" => "\u201D", "middot" => "\u00B7", "times" => "\u00D7",
      "deg" => "\u00B0", "rarr" => "\u2192", "larr" => "\u2190", "sect" => "\u00A7", "para" => "\u00B6"
    }.freeze

    # A link found: the file it's in (relative to the repository), the line
    # and the target as written.
    Link = Data.define(:path, :line, :target)
    # A link that leads nowhere, and why.
    Broken = Data.define(:link, :reason)
    # A line as the checks read it: its number; text, the line without block
    # quote markers and with HTML comments blanked out; prose, text with code
    # spans blanked out too; code, true in a fence or front matter (and for
    # its fence lines); quote, its block quote depth; and after_paragraph,
    # true when the line before, in the same quote, was paragraph text.
    Line = Data.define(:number, :text, :prose, :code, :quote, :after_paragraph)

    # root is the repository. git runs through open3 (Open3, or a fake in
    # the specs).
    def initialize(root:, out: $stdout, open3: Open3)
      @root = root
      @out = out
      @open3 = open3
      @anchors = {}
    end

    def run
      load_tracked
      sources = @files.select { |path| path.match?(MARKDOWN) }
      links = sources.flat_map { |path| self.class.links(read(path), path) }
      broken = links.filter_map { |link| (reason = problem(link)) && Broken.new(link, reason) }
      unless broken.empty?
        listing = broken.map { |b| "  #{b.link.path}:#{b.link.line}: #{b.link.target} (#{b.reason})" }
        fail! "#{broken.size} broken #{broken.size == 1 ? 'link' : 'links'} in Markdown files:\n" \
              "#{listing.join("\n")}\nPoint each at a tracked file, and an anchor that file has."
      end
      external = links.count { |link| link.target.strip.match?(EXTERNAL) }
      checked = links.size - external
      @out.puts "docs:links: #{checked} #{checked == 1 ? 'link' : 'links'} checked in #{sources.size} Markdown " \
                "#{sources.size == 1 ? 'file' : 'files'} (#{external} external, not checked), none broken"
    end

    # Why link leads nowhere, or nil if it's fine (or external).
    def problem(link)
      target = link.target.strip
      return if target.empty? || target.match?(EXTERNAL)

      raw_path, _, fragment = target.partition("#")
      raw_path, _, query = raw_path.partition("?")
      path = raw_path.empty? ? link.path : self.class.resolve(link.path, self.class.decode(raw_path))
      return "outside the repository" unless path

      if path == link.path || @files.include?(path)
        return "#{path} is a file, not a directory" if raw_path.end_with?("/") && !@dirs.include?(path)

        plain = query.split("&").include?("plain=1")
        return fragment_problem(path, self.class.decode(fragment), plain:) unless fragment.empty?
      elsif !@dirs.include?(path)
        full = File.join(@root, path)
        return "no tracked file in #{path}/" if File.directory?(full)

        return File.exist?(full) ? "#{path} isn't tracked by git" : "no such file: #{path}"
      end
      nil
    end

    # The links in a Markdown file's text, outside code and comments.
    def self.links(text, path)
      found = []
      paragraph = +""
      lines(text).each do |line|
        next paragraph = +"" if line.code

        paragraph = +"" unless line.after_paragraph
        # Escaped punctuation blanked, so \[ and \] aren't brackets.
        brackets = line.prose.gsub(/\\[[:punct:]]/, "  ")
        line.prose.scan(INLINE) do
          match = Regexp.last_match
          next unless opened?(paragraph + brackets[0, match.begin(0)])

          found << Link.new(path, line.number, unescape(match[1] || match[2]))
        end
        if !line.after_paragraph && brackets.match?(/\A {0,3}\[/) && (ref = line.prose.match(REFERENCE))
          found << Link.new(path, line.number, unescape(ref[1] || ref[2]))
        end
        line.prose.scan(HTML_LINK) { found << Link.new(path, line.number, entities(Regexp.last_match(1) || Regexp.last_match(2))) }
        paragraph << brackets << "\n"
      end
      found
    end

    # Whether the text before a `]` has an unclosed `[` for it.
    def self.opened?(before)
      depth = 0
      before.reverse.each_char do |char|
        if char == "]"
          depth += 1
        elsif char == "["
          return true if depth.zero?

          depth -= 1
        end
      end
      false
    end

    # The anchors a Markdown file's text has: its headings' slugs, in order,
    # with GitHub's -1, -2 for repeats, and the names and ids of HTML elements.
    def self.anchors(text)
      seen = {}
      found = Set.new
      paragraph = []
      lines(text).each do |line|
        next paragraph = [] if line.code

        paragraph = [] unless line.after_paragraph
        heading = nil
        if (atx = line.text.match(ATX))
          heading = atx[2].to_s.sub(/(?:\A|[ \t]+)#+\z/, "")
          paragraph = []
        elsif line.text.match?(SETEXT) && !paragraph.empty?
          heading = paragraph.join(" ")
          paragraph = []
        elsif line.prose.strip.empty? || line.text.match?(NOT_PARAGRAPH) || line.text.match?(SETEXT)
          paragraph = []
        else
          paragraph << line.text.strip
        end
        if heading
          # As github-slugger: a repeat, even of an empty slug, gets the
          # first free -1, -2, ...
          slug = slug(heading)
          unique = slug
          unique = "#{slug}-#{seen[slug] += 1}" while seen.key?(unique)
          seen[unique] = 0
          found << unique unless unique.empty?
        end
        line.prose.scan(HTML_ANCHOR) { found << entities(Regexp.last_match(1) || Regexp.last_match(2)) }
      end
      found
    end

    # A heading's anchor as GitHub makes it: its rendered text (code kept,
    # markup and HTML tags dropped), in lower case, with everything but
    # letters, marks, decimal and letter numbers, connector punctuation (_),
    # spaces and hyphens removed, and each space then a hyphen. Runs of spaces
    # aren't collapsed, so "A & B" is a--b.
    def self.slug(heading)
      rendered(heading).strip.downcase.gsub(/[^\p{L}\p{M}\p{Nd}\p{Nl}\p{Pc} -]/, "").tr(" ", "-")
    end

    # The text a heading's Markdown renders to, roughly: code spans keep
    # their text, links and images keep their text (images have none),
    # emphasis markers, HTML tags and backslashes before punctuation go, and
    # HTML entities are decoded.
    def self.rendered(heading)
      text = +""
      rest = 0
      heading.scan(CODE_SPAN) do
        match = Regexp.last_match
        code = match[2]
        text << plain(heading[rest...match.begin(0)]) << (code.match?(/\A .* \z/) ? code[1..-2] : code)
        rest = match.end(0)
      end
      text << plain(heading[rest..])
    end

    # Heading text outside code spans, without its markup.
    def self.plain(text)
      text = text.gsub(HEADING_LINK) { Regexp.last_match(1).empty? ? Regexp.last_match(2) : "" }
      # HTML tags, stripped until none is left, so <scr<b>ipt> can't leave
      # a tag behind.
      loop do
        stripped = text.gsub(/<[^>]*>/, "")
        break if stripped == text

        text = stripped
      end
      # Emphasis: a run of _ or * opening before a non-space and closing
      # after one with the same run; _ only outside words, so a_b_ stays.
      loop do
        stripped = text.gsub(/(?<![\p{L}\p{N}_])(_+)(?=\S)(.+?)(?<=\S)\1(?![\p{L}\p{N}_])/, '\2')
                       .gsub(/(\*+)(?=\S)(.+?)(?<=\S)\1/, '\2')
        break if stripped == text

        text = stripped
      end
      entities(text.gsub(/\\([[:punct:]])/, '\1'))
    end

    # Decodes HTML entities: CGI's and those in ENTITIES.
    def self.entities(text)
      CGI.unescapeHTML(text.gsub(/&([a-z]+);/i) { ENTITIES.fetch(Regexp.last_match(1), Regexp.last_match(0)) })
    end

    # The repository path a target path leads to from the file at from, nil
    # if it climbs out. A trailing slash is dropped; "" is the root.
    def self.resolve(from, target)
      base = target.start_with?("/") ? [] : File.dirname(from).split("/").reject { |s| s == "." }
      target.split("/").each do |segment|
        case segment
        when "", "." then next
        when ".." then return nil if base.pop.nil?
        else base << segment
        end
      end
      base.join("/")
    end

    # Percent-decodes a path or fragment as UTF-8 (a + stays a +).
    def self.decode(text)
      return text unless text&.include?("%")

      text.b.gsub(/%(\h\h)/) { Regexp.last_match(1).hex.chr }.force_encoding(Encoding::UTF_8)
    end

    # A Markdown text's lines as Line records. Lines of a paragraph are read
    # together, so a code span can run from one line onto the next; HTML
    # comments are found with code spans blanked, so `<!--` in code doesn't
    # open one.
    def self.lines(text)
      out = []
      group = []
      state = { comment: false }
      fence = nil
      in_list = false
      front_matter = text.start_with?("---\n", "---\r\n")
      code = ->(number, body, depth) { out << Line.new(number, body, body, true, depth, false) }
      text.each_line(chomp: true).with_index(1) do |raw, number|
        if front_matter
          front_matter = false if number > 1 && raw.match?(/\A(?:---|\.\.\.)\s*\z/)
          code.call(number, raw, 0)
          next
        end
        markers = raw[QUOTE].to_s
        depth = markers.count(">")
        body = raw[markers.size..]
        # A fence ends at its closing line, or where its block quote does.
        fence = nil if fence && depth < fence[:depth]
        if fence
          fence = nil if body.match?(/\A[ \t]*#{Regexp.escape(fence[:marker][0])}{#{fence[:marker].size},}\s*\z/)
          code.call(number, body, depth)
          next
        end
        blank = body.strip.empty?
        opener = (in_list ? LIST_FENCE : FENCE).match(body)
        # A backtick fence's info string can't hold a backtick.
        opener = nil if opener && opener[1].start_with?("`") && opener.post_match.include?("`")
        heading = body.match?(ATX)
        # A code span can't run from one list item or table row into the next.
        item = body.match?(LIST_ITEM) || body.lstrip.start_with?("|")
        flush(group, state, out) if blank || opener || heading || item || (group.any? && group.last[2] != depth)
        if opener && !state[:comment]
          fence = { marker: opener[1], depth: depth }
          code.call(number, body, depth)
          next
        end
        if body.match?(LIST_ITEM)
          in_list = true
        elsif !blank && !body.match?(/\A[ \t]/)
          in_list = false
        end
        group << [number, body, depth]
        flush(group, state, out) if blank || heading
      end
      flush(group, state, out)
      mark_paragraphs(out)
    end

    # Turns the buffered lines into Line records: code spans blanked across
    # the group, then comments blanked line by line, carrying an open comment
    # on in state.
    def self.flush(group, state, out)
      return if group.empty?

      joined = group.map { |(_, body, _)| body }.join("\n")
      blanked = joined.gsub(CODE_SPAN) { |span| span.gsub(/[^\n]/, " ") }.split("\n", -1)
      blanked = [""] if blanked.empty?
      group.each_with_index do |(number, body, depth), i|
        spans, state[:comment] = comments(blanked[i], state[:comment])
        text = body.dup
        prose = blanked[i].dup
        spans.each do |range|
          text[range] = " " * range.size
          prose[range] = " " * range.size
        end
        out << Line.new(number, text, prose, false, depth, false)
      end
      group.clear
    end

    # Sets after_paragraph on each line.
    def self.mark_paragraphs(lines)
      previous = nil
      lines.map do |line|
        after = previous && !previous.code && previous.quote == line.quote && paragraph?(previous)
        line = line.with(after_paragraph: after ? true : false)
        previous = line
        line
      end
    end

    # Whether a line is paragraph text, which a following line continues.
    def self.paragraph?(line)
      return false if line.prose.strip.empty? || line.text.match?(ATX) || line.text.match?(SETEXT)

      !(line.prose.match?(REFERENCE) && !line.after_paragraph)
    end

    # The character ranges of HTML comments in a line, and whether a comment
    # is still open at its end.
    def self.comments(line, open)
      spans = []
      position = 0
      start = 0
      loop do
        if open
          close = line.index("-->", position)
          unless close
            spans << (start...line.size) if start < line.size
            return [spans, true]
          end
          spans << (start...(close + 3))
          position = close + 3
          open = false
        else
          start = line.index("<!--", position)
          return [spans, false] unless start

          position = start + 4
          open = true
        end
      end
    end

    # Drops the backslash from escaped punctuation in a link destination,
    # and decodes HTML entities.
    def self.unescape(target) = entities(target.gsub(/\\([[:punct:]])/, '\1'))

    # The number of lines in a file's text.
    def self.line_count(text) = text.count("\n") + (text.empty? || text.end_with?("\n") ? 0 : 1)

    private

    # Why fragment isn't in the tracked file at path, or nil. plain is true
    # for a Markdown file shown as source (?plain=1), where line anchors work.
    def fragment_problem(path, fragment, plain: false)
      if path.match?(MARKDOWN) && !plain
        @anchors[path] ||= self.class.anchors(read(path))
        return if @anchors[path].include?(fragment)

        return "no heading or anchor ##{fragment} in #{path}"
      end
      lines = fragment.match(LINE_ANCHOR)
      return unless lines

      numbers = [lines[1], lines[2]].compact.map(&:to_i)
      count = self.class.line_count(read(path))
      return "#{path} has no line 0" if numbers.min.zero?
      return "#{path} has #{count} #{count == 1 ? 'line' : 'lines'}, not #{numbers.max}" if numbers.max > count

      nil
    end

    # The tracked files that exist in the working tree, and every directory
    # holding one ("" for the root).
    def load_tracked
      begin
        output, errors, status = @open3.capture3("git", "ls-files", "-z", chdir: @root, stdin_data: "")
      rescue SystemCallError => e
        fail! "couldn't run git ls-files -z: #{e.message}"
      end
      fail! "git ls-files -z failed (exit #{status.exitstatus}):\n#{errors}#{output}" unless status.success?
      @files = output.dup.force_encoding(Encoding::UTF_8).split("\0").reject(&:empty?)
                     .select { |path| File.exist?(File.join(@root, path)) }.to_set
      @dirs = Set[""]
      @files.each do |path|
        parts = path.split("/")[0..-2]
        parts.each_index { |i| @dirs << parts[0..i].join("/") }
      end
    end

    def read(path)
      File.read(File.join(@root, path), encoding: Encoding::UTF_8).scrub
    rescue SystemCallError
      ""
    end

    def fail!(message) = raise(Error, "FAIL: #{message}")
  end
end
