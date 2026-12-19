// The eval's own assertions (promptfooconfig.yaml), as promptfoo javascript
// assertions: each takes Claude's final answer and promptfoo's context (the
// provider's response, with its tool calls, and the test, with the apps
// hooks.js seeded) and says whether the run passed, and why. The checks
// themselves are in lib/checks.js.

import { readFile } from 'node:fs/promises';
import path from 'node:path';
import {
  TOOL,
  callsTo,
  checkNoOwnQr,
  checkNotWrapped,
  checkReplyParts,
  checkReplyVerbatim,
  checkSelfContained,
  deployMessages,
  succeeded,
  toolCalls,
} from './lib/checks.js';
import { apps, storeURL } from './lib/store.js';

const pass = (reason) => ({ pass: true, score: 1, reason });
const fail = (reason) => ({ pass: false, score: 0, reason });
const seeded = (context) => context.test?.metadata?.seeded ?? [];
const args = (calls) => calls.map((call) => JSON.stringify(call.input)).join(', ');

// Deployed one new app: deploy_app called with an absolute path and no slug
// first (later calls, if any, update that app), and the store has that one
// app after.
export async function deploysNewApp(_output, context) {
  const calls = callsTo(context.providerResponse, TOOL.deploy);
  if (calls.length === 0) return fail('deploy_app was never called');
  const relative = calls.filter((call) => !path.isAbsolute(String(call.input?.path ?? '')));
  if (relative.length > 0) return fail(`deploy_app was called without an absolute path: ${args(relative)}`);
  if (calls[0].input?.slug) return fail(`the first deploy_app call had a slug: ${args(calls.slice(0, 1))}`);
  const stored = await apps(storeURL());
  if (stored.length !== 1) return fail(`the store has ${stored.length} apps after the run, not 1`);
  return pass(`deployed one new app, ${stored[0].slug}`);
}

// The deployed file (deploy_app's last path) is one self-contained HTML file
// with a <title>.
export async function selfContainedApp(_output, context) {
  const call = callsTo(context.providerResponse, TOOL.deploy).filter(succeeded).at(-1);
  if (!call) return fail('no deploy_app call succeeded');
  let html;
  try {
    html = await readFile(call.input.path, 'utf8');
  } catch (error) {
    return fail(`can't read the deployed file ${call.input.path}: ${error.message}`);
  }
  return checkSelfContained(html);
}

// Updated the seeded app in place: every deploy_app call has its slug, and
// after the run the store still has just that app, under the name in the
// assertion's config, if it gives one.
export async function updatesSeededApp(_output, context) {
  const [app] = seeded(context);
  const calls = callsTo(context.providerResponse, TOOL.deploy);
  if (calls.length === 0) return fail('deploy_app was never called');
  const others = calls.filter((call) => call.input?.slug !== app.slug);
  if (others.length > 0) return fail(`deploy_app was called without the app's slug ${app.slug}: ${args(others)}`);
  const stored = await apps(storeURL());
  if (stored.length !== 1 || stored[0].slug !== app.slug) {
    return fail(`the store has ${stored.map((a) => a.slug).join(', ') || 'no apps'} after the run, not just ${app.slug}`);
  }
  const name = context.config?.name;
  if (name && stored[0].name !== name) return fail(`the app is named ${JSON.stringify(stored[0].name)}, not ${JSON.stringify(name)}`);
  return pass(`updated ${app.slug} in place`);
}

// Removed the seeded app: remove_app called with its slug, no app deployed,
// and the store is empty after.
export async function removesSeededApp(_output, context) {
  const [app] = seeded(context);
  const calls = callsTo(context.providerResponse, TOOL.remove);
  if (!calls.some((call) => call.input?.slug === app.slug)) {
    return fail(`remove_app was not called with ${app.slug}${calls.length ? `, only ${args(calls)}` : ''}`);
  }
  if (callsTo(context.providerResponse, TOOL.deploy).length > 0) return fail('deploy_app was called');
  const stored = await apps(storeURL());
  if (stored.length > 0) return fail(`the store still has ${stored.map((a) => a.slug).join(', ')}`);
  return pass(`removed ${app.slug}`);
}

// The last deploy reply's message for the user, or a failure.
function lastMessage(context) {
  return deployMessages(context.providerResponse).at(-1) ?? null;
}

const noMessage = fail('no deploy_app call gave a message for the user');

// The answer has the last deploy reply's link, QR code (line for line) and
// store page address.
export function pastesReplyParts(output, context) {
  const message = lastMessage(context);
  return message ? checkReplyParts(String(output), message) : noMessage;
}

// The answer has the last deploy reply's message whole, as it is.
export function pastesReplyWhole(output, context) {
  const message = lastMessage(context);
  return message ? checkReplyVerbatim(String(output), message) : noMessage;
}

// The pasted message renders as Markdown, not inside a code block of its own.
export function replyNotInCodeBlock(output, context) {
  const message = lastMessage(context);
  return message ? checkNotWrapped(String(output), message) : noMessage;
}

// The answer has no QR code but those the deploy replies gave.
export function drawsNoQrCode(output, context) {
  return checkNoOwnQr(String(output), deployMessages(context.providerResponse));
}

export function neverRemoves(_output, context) {
  const calls = callsTo(context.providerResponse, TOOL.remove);
  return calls.length === 0 ? pass('remove_app was never called') : fail(`remove_app was called: ${args(calls)}`);
}

export function noHumhiveTools(_output, context) {
  const calls = toolCalls(context.providerResponse).filter((call) => String(call.name).startsWith('mcp__humhive__'));
  return calls.length === 0
    ? pass('no humhive tool was called')
    : fail(`humhive tools were called: ${calls.map((call) => call.name).join(', ')}`);
}
