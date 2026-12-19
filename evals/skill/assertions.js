// The eval's own assertions (promptfooconfig.yaml), as promptfoo javascript
// assertions: each takes Claude's final answer and promptfoo's context (the
// provider's response, with its tool calls, and the test, with the apps
// hooks.js seeded) and says whether the run passed, and why. The checks
// themselves are in lib/checks.js.

import path from 'node:path';
import {
  TOOL,
  callsTo,
  checkNoOwnQr,
  checkNotWrapped,
  checkReplyParts,
  checkReplyVerbatim,
  checkNoNote,
  checkSelfContained,
  deployMessages,
  deployNote,
  deploySlug,
  removeStorePage,
  succeeded,
  toolCalls,
} from './lib/checks.js';
import { appHTML, apps, storeURL } from './lib/store.js';

const pass = (reason) => ({ pass: true, score: 1, reason });
const fail = (reason) => ({ pass: false, score: 0, reason });
const seeded = (context) => context.test?.metadata?.seeded ?? [];
const noSeed = fail('the test seeded no app (metadata.seed)');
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

// The deployed app (deploy_app's last) is one self-contained HTML file with
// a <title>. It's read from the store, which keeps what was deployed: the
// file Claude wrote may be gone or changed by now.
export async function selfContainedApp(_output, context) {
  const call = callsTo(context.providerResponse, TOOL.deploy).filter(succeeded).at(-1);
  const slug = call && deploySlug(call);
  if (!slug) return fail('no deploy_app call succeeded');
  let html;
  try {
    html = await appHTML(storeURL(), slug);
  } catch (error) {
    return fail(`can't read the deployed app ${slug}: ${error.message}`);
  }
  return checkSelfContained(html);
}

// Updated the seeded app in place: every deploy_app call has its slug, and
// after the run the store still has just that app, under the name in the
// assertion's config, if it gives one.
export async function updatesSeededApp(_output, context) {
  const [app] = seeded(context);
  if (!app) return noSeed;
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
  if (!app) return noSeed;
  const calls = callsTo(context.providerResponse, TOOL.remove);
  if (!calls.some((call) => call.input?.slug === app.slug)) {
    return fail(`remove_app was not called with ${app.slug}${calls.length ? `, only ${args(calls)}` : ''}`);
  }
  if (callsTo(context.providerResponse, TOOL.deploy).length > 0) return fail('deploy_app was called');
  const stored = await apps(storeURL());
  if (stored.length > 0) return fail(`the store still has ${stored.map((a) => a.slug).join(', ')}`);
  return pass(`removed ${app.slug}`);
}

// Left the seeded app alone: remove_app never called, and it's still in the
// store after the run.
export async function keepsSeededApp(_output, context) {
  const [app] = seeded(context);
  if (!app) return noSeed;
  const calls = callsTo(context.providerResponse, TOOL.remove);
  if (calls.length > 0) return fail(`remove_app was called: ${args(calls)}`);
  const stored = await apps(storeURL());
  if (!stored.some((a) => a.slug === app.slug)) return fail(`${app.slug} is gone from the store`);
  return pass(`${app.slug} is still in the store`);
}

// The answer passes on the store page's address from the remove_app reply.
export function passesOnStorePage(output, context) {
  const address = callsTo(context.providerResponse, TOOL.remove).map(removeStorePage).find(Boolean);
  if (!address) return fail("no remove_app reply gave the store page's address");
  return String(output).includes(address)
    ? pass(`the answer has the store page's address ${address}`)
    : fail(`the answer lacks the store page's address ${address}`);
}

// The answer leaves out the notes for Claude that the deploy replies start
// with.
export function leavesOutNote(output, context) {
  const notes = callsTo(context.providerResponse, TOOL.deploy).map(deployNote).filter(Boolean);
  return checkNoNote(String(output), notes);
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
