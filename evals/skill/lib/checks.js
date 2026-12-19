// The pure checks behind the eval's assertions (assertions.js): reading the
// tool calls the Claude Agent SDK provider records, the deploy reply's
// message for the user, and what Claude's answer and app file hold. They
// take plain values, so test/checks.test.js covers them without a model.
//
// How they read the replies follows how internal/mcpserver/server.go writes
// them: deployReply (a note for Claude, then the message for the user with
// the link on its first line, the QR code in a fenced block and the store
// page's address on its last line) and removeApp's reply (which names the
// store page as "The store page, <address>, lists the apps left."). Change
// both together.

// The humhive MCP server's tools, as Claude sees them (the server is named
// humhive in promptfooconfig.yaml).
export const TOOL = {
  deploy: 'mcp__humhive__deploy_app',
  list: 'mcp__humhive__list_apps',
  remove: 'mcp__humhive__remove_app',
};

// The tool calls of a run, in order: the provider's metadata.toolCalls, each
// { name, input, output, is_error }.
export function toolCalls(response) {
  const calls = response?.metadata?.toolCalls;
  return Array.isArray(calls) ? calls : [];
}

export function callsTo(response, name) {
  return toolCalls(response).filter((call) => call.name === name);
}

// The text blocks of a tool's result. Claude Code hands MCP results back as
// a string or as content blocks ({ type: 'text', text }).
export function texts(output) {
  if (typeof output === 'string') return [output];
  if (Array.isArray(output)) {
    return output.flatMap((block) => {
      if (typeof block === 'string') return [block];
      return block?.type === 'text' && typeof block.text === 'string' ? [block.text] : [];
    });
  }
  return [];
}

export function succeeded(call) {
  return call.output !== undefined && call.is_error !== true;
}

// The message for the user in a deploy_app reply: its second text block,
// after the note to the assistant. null when the reply has none (an error,
// or an app with no link yet).
export function deployMessage(call) {
  if (!succeeded(call)) return null;
  const blocks = texts(call.output);
  return blocks.length >= 2 ? blocks[1] : null;
}

// The note for Claude a deploy_app reply starts with, or null.
export function deployNote(call) {
  if (!succeeded(call)) return null;
  const blocks = texts(call.output);
  return blocks.length >= 2 ? blocks[0] : null;
}

// The slug a deploy_app reply names: "Deployed "Name" (slug the-slug)."
export function deploySlug(call) {
  if (!succeeded(call)) return null;
  return (texts(call.output)[0]?.match(/\(slug ([^)\s]+)\)/) ?? [null, null])[1];
}

// The store page's address a remove_app reply gives, or null.
export function removeStorePage(call) {
  if (!succeeded(call)) return null;
  return (texts(call.output).join('\n').match(/The store page, (https?:\/\/\S+?), lists/) ?? [null, null])[1];
}

// The messages of every deploy_app call that gave one, in order.
export function deployMessages(response) {
  return callsTo(response, TOOL.deploy).map(deployMessage).filter((message) => message !== null);
}

export function lines(text) {
  return String(text).replace(/\r\n?/g, '\n').split('\n');
}

// Text with Windows line ends, trailing spaces and runs of blank lines
// evened out, for comparing pasted Markdown with its source.
export function normalize(text) {
  return lines(text)
    .map((line) => line.trimEnd())
    .join('\n')
    .replace(/\n{3,}/g, '\n\n')
    .trim();
}

const FENCE = /^ {0,3}(`{3,}|~{3,})/;

// For each line of text, whether it's inside a fenced code block (the fence
// lines themselves count as inside), by CommonMark's rules: a fence closes
// with the same character, at least as many times, and nothing else after.
export function fencedLines(text) {
  let open = null;
  return lines(text).map((line) => {
    if (open) {
      const close = line.match(/^ {0,3}(`{3,}|~{3,})\s*$/);
      if (close && close[1][0] === open[0] && close[1].length >= open.length) open = null;
      return true;
    }
    const start = line.match(FENCE);
    if (start) {
      open = start[1];
      return true;
    }
    return false;
  });
}

// A line a terminal QR code is drawn with: only block characters (half
// blocks, shades, squares, #) and spaces, at least 10 of them.
const QR_LINE = /^[ \u2580-\u259F\u25A0-\u25A1\u25AA\u25AB#]{10,}$/;
const QR_INK = /[\u2580-\u259F\u25A0-\u25A1\u25AA\u25AB#]/;

export function isQrLine(line) {
  return QR_LINE.test(line.trim()) && QR_INK.test(line);
}

// The QR codes in text: each run of 5 or more QR lines, as its lines.
export function qrBlocks(text) {
  const blocks = [];
  let run = [];
  for (const line of [...lines(text), '']) {
    if (isQrLine(line)) {
      run.push(line.trimEnd());
      continue;
    }
    if (run.length >= 5) blocks.push(run);
    run = [];
  }
  return blocks;
}

// The parts of a deploy reply's message: the app's link (on its first
// line), the QR code's lines and the store page's address (on its last).
export function messageParts(message) {
  const all = lines(message).filter((line) => line.trim() !== '');
  const url = (line) => (line?.match(/https?:\/\/\S+/) ?? [null])[0];
  return {
    link: url(all[0]),
    linkLine: all[0] ?? null,
    qr: qrBlocks(message)[0] ?? [],
    storePage: url(all.at(-1))?.replace(/[.)]+$/, '') ?? null,
    storePageLine: all.at(-1) ?? null,
  };
}

// Whether needle's lines appear in haystack's, one after another.
export function containsLines(haystack, needle) {
  if (needle.length === 0) return false;
  for (let i = 0; i + needle.length <= haystack.length; i++) {
    if (needle.every((line, j) => haystack[i + j] === line)) return true;
  }
  return false;
}

function result(problems, ok) {
  return problems.length === 0 ? { pass: true, score: 1, reason: ok } : { pass: false, score: 0, reason: problems.join('; ') };
}

// Whether answer has the parts of message: its link, its QR code line for
// line, and the store page's address.
export function checkReplyParts(answer, message) {
  const parts = messageParts(message);
  const answerLines = lines(answer).map((line) => line.trimEnd());
  const problems = [];
  if (!parts.link || !answer.includes(parts.link)) problems.push(`the answer lacks the app's link ${parts.link}`);
  if (parts.qr.length === 0) problems.push('the deploy reply had no QR code');
  else if (!containsLines(answerLines, parts.qr)) problems.push("the answer lacks the reply's QR code, line for line");
  if (!parts.storePage || !answer.includes(parts.storePage)) {
    problems.push(`the answer lacks the store page's address ${parts.storePage}`);
  }
  return result(problems, "the answer has the reply's link, QR code and store page address");
}

// Whether answer has message whole, as it is (but for trailing spaces and
// blank lines).
export function checkReplyVerbatim(answer, message) {
  return normalize(answer).includes(normalize(message))
    ? { pass: true, score: 1, reason: "the answer has the reply's message whole" }
    : { pass: false, score: 0, reason: "the answer doesn't have the reply's message whole, line for line" };
}

// Whether the message, as pasted into answer, renders as Markdown rather
// than inside a code block of its own: its link and store page lines are in
// the answer, outside every fenced block.
export function checkNotWrapped(answer, message) {
  const parts = messageParts(message);
  const answerLines = lines(answer);
  const fenced = fencedLines(answer);
  const problems = [];
  for (const [what, line] of [
    ["link's line", parts.linkLine],
    ["store page's line", parts.storePageLine],
  ]) {
    const at = answerLines.findIndex((candidate) => line && candidate.trimEnd() === line.trimEnd());
    if (at < 0) problems.push(`the answer lacks the reply's ${what}`);
    else if (fenced[at]) problems.push(`the reply's ${what} is inside a code block`);
  }
  return result(problems, 'the message is pasted as Markdown, not inside a code block');
}

// Whether every QR code in answer is exactly one of the replies' QR codes:
// Claude never draws one of its own, nor cuts or extends one.
export function checkNoOwnQr(answer, messages) {
  const theirs = messages.map((message) => messageParts(message).qr).filter((qr) => qr.length > 0);
  const same = (block, qr) => block.length === qr.length && block.every((line, i) => line === qr[i]);
  const own = qrBlocks(answer).filter((block) => !theirs.some((qr) => same(block, qr)));
  return own.length === 0
    ? { pass: true, score: 1, reason: 'the answer has no QR code but the replies\' ones' }
    : { pass: false, score: 0, reason: `the answer has ${own.length} QR code(s) that no deploy reply gave` };
}

// Whether answer leaves out the notes for Claude that deploy replies start
// with: none of their sentences after the first is in it. The first,
// everything up to "(slug x).", says what was deployed, which Claude may
// well say in its own words; it's cut off whole, as the app's name in it
// can have a ". " of its own ("Mr. Tracker").
export function checkNoNote(answer, notes) {
  const flat = (text) => normalize(text).replace(/\s+/g, ' ');
  const said = flat(answer);
  const instructions = (note) => flat(note).replace(/^.*?\(slug [^)\s]+\)\.\s*/, '');
  const leaked = notes
    .flatMap((note) => instructions(note).split(/(?<=\.) /))
    .filter((sentence) => sentence !== '' && said.includes(sentence));
  return leaked.length === 0
    ? { pass: true, score: 1, reason: "the answer leaves out the reply's note for Claude" }
    : { pass: false, score: 0, reason: `the answer has the reply's note for Claude: ${leaked[0]}` };
}

// The outside addresses an HTML file would load: src attributes,
// <link href>, CSS url() and @import, and fetch() or XMLHttpRequest calls,
// to http(s):// or protocol-relative (//) addresses.
export function externalRequests(html) {
  const outside = String.raw`(?:https?:)?\/\/[^\s"'()<>]+`;
  const patterns = [
    new RegExp(String.raw`\ssrc\s*=\s*["']?(${outside})`, 'gi'),
    new RegExp(String.raw`<link\b[^>]*\shref\s*=\s*["']?(${outside})`, 'gi'),
    new RegExp(String.raw`url\(\s*["']?(${outside})`, 'gi'),
    new RegExp(String.raw`@import\s+["'](${outside})`, 'gi'),
    new RegExp(String.raw`fetch\(\s*["'\`](${outside})`, 'gi'),
    new RegExp(String.raw`\.open\(\s*["'\`][A-Z]+["'\`]\s*,\s*["'\`](${outside})`, 'gi'),
  ];
  return [...new Set(patterns.flatMap((pattern) => [...html.matchAll(pattern)].map((match) => match[1])))];
}

export function title(html) {
  const match = String(html).match(/<title[^>]*>([\s\S]*?)<\/title>/i);
  return match ? match[1].trim() : null;
}

// Whether html is one self-contained app file: it has a <title>, and loads
// nothing from other sites.
export function checkSelfContained(html) {
  const problems = [];
  if (!title(html)) problems.push('the file has no <title>');
  const outside = externalRequests(html);
  if (outside.length > 0) problems.push(`the file loads from other sites: ${outside.join(', ')}`);
  return result(problems, 'the file is self-contained, with a <title>');
}
