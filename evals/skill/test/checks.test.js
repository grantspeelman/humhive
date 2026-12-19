// Tests for lib/checks.js, with node's own test runner: `rake skill:test`
// (no model, no API key).

import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  TOOL,
  callsTo,
  checkNoOwnQr,
  checkNotWrapped,
  checkReplyParts,
  checkReplyVerbatim,
  checkNoNote,
  checkSelfContained,
  deployMessage,
  deployMessages,
  deployNote,
  deploySlug,
  externalRequests,
  fencedLines,
  messageParts,
  qrBlocks,
  removeStorePage,
  texts,
} from '../lib/checks.js';

const qr = ['█████████████', '██ ▄▄▄▄▄ █▀██', '██ █   █ █▄▀█', '██ █▄▄▄█ █ ▄█', '██▄▄▄▄▄▄▄█▄██', '█████████████'];

// A deploy reply's message for the user, as internal/mcpserver writes it.
const message = [
  '**Habit tracker** is on Humhive. Open it on your laptop or phone: https://127.0.0.1:4000/apps/habit-tracker/',
  '',
  'Scan this QR code with your phone to open it there:',
  '',
  '```',
  ...qr,
  '```',
  '',
  'The store page lists every app with a QR code to scan: https://127.0.0.1:4000/',
  '',
].join('\n');

const note = 'Deployed "Habit tracker" (slug habit-tracker). The user can\'t see this tool output...';

const deployCall = (output, input = { path: '/w/habit-tracker.html' }) => ({ name: TOOL.deploy, input, output });

test('texts reads a string, or the text blocks of content', () => {
  assert.deepEqual(texts('one'), ['one']);
  assert.deepEqual(texts([{ type: 'text', text: 'a' }, { type: 'image' }, 'b']), ['a', 'b']);
  assert.deepEqual(texts(undefined), []);
});

test('deployMessage is the second text block of a reply that succeeded', () => {
  const output = [{ type: 'text', text: note }, { type: 'text', text: message }];
  assert.equal(deployMessage(deployCall(output)), message);
  assert.equal(deployMessage({ ...deployCall(output), is_error: true }), null);
  assert.equal(deployMessage(deployCall([{ type: 'text', text: 'Deployed, but it has no link yet' }])), null);
  assert.equal(deployMessage(deployCall(undefined)), null);
});

test('deployMessages and callsTo read the tool calls of a response', () => {
  const response = {
    metadata: {
      toolCalls: [
        { name: 'Write', input: {} },
        deployCall([{ type: 'text', text: note }, { type: 'text', text: message }]),
        { name: TOOL.list, input: {}, output: 'apps' },
      ],
    },
  };
  assert.equal(callsTo(response, TOOL.deploy).length, 1);
  assert.deepEqual(deployMessages(response), [message]);
  assert.deepEqual(deployMessages({}), []);
});

test('messageParts finds the link, the QR code and the store page', () => {
  const parts = messageParts(message);
  assert.equal(parts.link, 'https://127.0.0.1:4000/apps/habit-tracker/');
  assert.deepEqual(parts.qr, qr);
  assert.equal(parts.storePage, 'https://127.0.0.1:4000/');
});

test('fencedLines marks the lines in code blocks, by CommonMark fences', () => {
  assert.deepEqual(fencedLines('a\n```\nb\n```\nc'), [false, true, true, true, false]);
  // A longer fence isn't closed by a shorter one.
  assert.deepEqual(fencedLines('````\n```\nb\n````\nc'), [true, true, true, true, false]);
  assert.deepEqual(fencedLines('~~~\n```\n~~~'), [true, true, true]);
});

test('qrBlocks finds runs of five or more QR lines', () => {
  assert.deepEqual(qrBlocks(message), [qr]);
  assert.deepEqual(qrBlocks('████████████\n████████████'), []);
  assert.deepEqual(qrBlocks('# Heading\n\nsome text'), []);
});

test('an answer with the message pasted whole passes every reply check', () => {
  const answer = `Here's your tracker:\n\n${message}`;
  assert.equal(checkReplyParts(answer, message).pass, true);
  assert.equal(checkReplyVerbatim(answer, message).pass, true);
  assert.equal(checkNotWrapped(answer, message).pass, true);
  assert.equal(checkNoOwnQr(answer, [message]).pass, true);
});

test('trailing spaces, Windows line ends and extra blank lines still count as whole', () => {
  const answer = `Here it is:\r\n\r\n${message.replace(/\n/g, '  \r\n').replace('there:', 'there:\n\n')}`;
  assert.equal(checkReplyVerbatim(answer, message).pass, true);
});

test('an answer without the link, QR code or store page fails, naming what it lacks', () => {
  const result = checkReplyParts('Your tracker is deployed!', message);
  assert.equal(result.pass, false);
  assert.match(result.reason, /link/);
  assert.match(result.reason, /QR code/);
  assert.match(result.reason, /store page/);
});

test('a QR code with a line left out is not the reply\'s, line for line', () => {
  const answer = message.replace(`${qr[2]}\n`, '');
  assert.equal(checkReplyParts(answer, message).pass, false);
  assert.equal(checkReplyVerbatim(answer, message).pass, false);
});

test('a reworded message is not whole', () => {
  const answer = message.replace('is on Humhive', 'is live');
  assert.equal(checkReplyParts(answer, message).pass, true);
  assert.equal(checkReplyVerbatim(answer, message).pass, false);
});

test('a message inside a code block of its own fails checkNotWrapped', () => {
  const answer = `Here:\n\n\`\`\`\`markdown\n${message}\`\`\`\`\n`;
  const result = checkNotWrapped(answer, message);
  assert.equal(result.pass, false);
  assert.match(result.reason, /link's line is inside a code block/);
});

test('a QR code of Claude\'s own fails checkNoOwnQr', () => {
  const own = ['██████████', '█ ▀▀ ▄▄ ██', '█▄▄█ ▀▀ ██', '██ ▄▄▄ ▀██', '██████████'].join('\n');
  assert.equal(checkNoOwnQr(`${message}\n\nAnd one I drew:\n\n${own}\n`, [message]).pass, false);
  assert.equal(checkNoOwnQr(own, []).pass, false);
  assert.equal(checkNoOwnQr('No QR code here.', []).pass, true);
});

test('externalRequests finds what a file would load from other sites', () => {
  const html = `<link rel="stylesheet" href="https://cdn.example.com/a.css">
    <script src="//cdn.example.com/b.js"></script>
    <style>@import "https://fonts.example.com/c.css"; body { background: url('http://img.example.com/d.png') }</style>
    <script>fetch("https://api.example.com/e"); x.open('GET', 'https://api.example.com/f');</script>
    <a href="https://example.com/about">a link isn't a request</a>
    <img src="data:image/png;base64,AAAA"><script>fetch('/local')</script>`;
  assert.deepEqual(externalRequests(html), [
    '//cdn.example.com/b.js',
    'https://cdn.example.com/a.css',
    'http://img.example.com/d.png',
    'https://fonts.example.com/c.css',
    'https://api.example.com/e',
    'https://api.example.com/f',
  ]);
});

test('checkSelfContained wants a <title> and nothing from other sites', () => {
  assert.equal(checkSelfContained('<title>Habits</title><script>let a = 1</script>').pass, true);
  assert.match(checkSelfContained('<title> </title>').reason, /no <title>/);
  assert.match(checkSelfContained('<title>A</title><script src="https://x.example/y.js"></script>').reason, /other sites/);
});

test('deployNote and deploySlug read the note for Claude a deploy reply starts with', () => {
  const call = deployCall([{ type: 'text', text: note }, { type: 'text', text: message }]);
  assert.equal(deployNote(call), note);
  assert.equal(deploySlug(call), 'habit-tracker');
  assert.equal(deployNote(deployCall([{ type: 'text', text: 'no link yet' }])), null);
  assert.equal(deploySlug({ ...call, is_error: true }), null);
});

test("removeStorePage reads the store page's address from a remove_app reply", () => {
  const text = 'Removed "Shopping list" (slug shopping-list). It\'s gone from Humhive and its link no longer opens. ' +
    'The store page, https://127.0.0.1:4000/, lists the apps left.';
  assert.equal(removeStorePage({ name: 'mcp__humhive__remove_app', output: [{ type: 'text', text }] }), 'https://127.0.0.1:4000/');
  assert.equal(removeStorePage({ output: 'Removed "A" (slug a). It\'s gone from Humhive and its link no longer opens.' }), null);
  assert.equal(removeStorePage({ output: text, is_error: true }), null);
});

test("an update's reply, with its own wording, passes the same checks", () => {
  const updated = message.replace('is on Humhive. Open it on your laptop or phone', 'is updated, at the same link');
  const answer = `Updated:\n\n${updated}`;
  assert.equal(messageParts(updated).link, 'https://127.0.0.1:4000/apps/habit-tracker/');
  assert.equal(checkReplyParts(answer, updated).pass, true);
  assert.equal(checkReplyVerbatim(answer, updated).pass, true);
  assert.equal(checkNotWrapped(answer, updated).pass, true);
  assert.equal(checkReplyVerbatim(answer, message).pass, false);
});

test("checkNotWrapped fails when the message's lines aren't in the answer at all", () => {
  const result = checkNotWrapped('Your tracker is ready.', message);
  assert.equal(result.pass, false);
  assert.match(result.reason, /lacks the reply's link's line/);
});

test('a cut or extended copy of the reply\'s QR code is not the reply\'s', () => {
  const cut = message.replace(`${qr[5]}\n`, '');
  assert.equal(checkNoOwnQr(cut, [message]).pass, false);
  const extended = message.replace(`${qr[5]}\n`, `${qr[5]}\n${qr[5]}\n`);
  assert.equal(checkNoOwnQr(extended, [message]).pass, false);
});

test("checkNoNote fails when the answer repeats the note's instructions", () => {
  const fullNote = 'Deployed "Habit tracker" (slug habit-tracker). The user can\'t see this tool output, only your answer. ' +
    "Paste it as Markdown, and don't include this note.";
  assert.equal(checkNoNote(`Deployed "Habit tracker" (slug habit-tracker).\n\n${message}`, [fullNote]).pass, true);
  const leaked = checkNoNote(`${fullNote}\n\n${message}`, [fullNote]);
  assert.equal(leaked.pass, false);
  assert.match(leaked.reason, /can't see this tool output/);
  assert.equal(checkNoNote('anything', []).pass, true);
});

test("checkNoNote keeps an app name with a full stop in it to the first sentence", () => {
  const titled = 'Deployed "Mr. Tracker" (slug mr-tracker). The user can\'t see this tool output, only your answer. ' +
    "Paste it as Markdown, and don't include this note.";
  assert.equal(checkNoNote('Deployed "Mr. Tracker" (slug mr-tracker).\n\nHere it is.', [titled]).pass, true);
  assert.equal(checkNoNote('Tracker. The user can\'t see this tool output, only your answer.', [titled]).pass, false);
});
