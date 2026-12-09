# Sample apps: static findings

Spike finding (static part) · 5 Dec 2026 · covers question 1 of the [packaging spike](packaging.md) as far as reading the files allows, and what it predicts for questions 2–4 and the build skill

## Sample

15 files in `testdata/sample-apps/`: the five [sample prompts](prompts/README.md) run once each on Claude, ChatGPT and Grok. The files were read as text only (grep and reading); none was opened or run.

- Per-run details (model, date, follow-up needed, how each file was obtained) were not recorded. The files were committed on 4–5 Dec 2026, probably through GitHub's web editor (all 15 have CRLF line endings, which pasting on Windows could also explain), so that is the latest possible run date.
- 15 apps is below the plan's 20–30, and all come from our prompts, which ask for "a single HTML file" and to keep it small. That biases against libraries; apps from friends and family may load more.

## Per app

Storage "if blocked" is what the code does when `localStorage` throws, as expected in setup (a): **silent** (keeps working, nothing saved), **warns** (keeps working and tells the user), **breaks** (an unwrapped `setItem` throws before the screen updates, so adding does nothing visible).

| App | `<title>` | Outside URLs | Storage (if blocked) | Modals | Form (submit) | Other |
| --- | --- | --- | --- | --- | --- | --- |
| todo-list-claude | To-do | none | localStorage (silent) | none | yes, preventDefault | dark mode |
| todo-list-chatgpt | My to-do list | none | localStorage (warns) | none | yes, preventDefault | dark mode |
| todo-list-grok | Todo | none | localStorage (breaks) | none | yes, preventDefault | |
| budget-tracker-claude | My Monthly Budget | none | localStorage (silent) | none | yes, preventDefault | CSS conic-gradient pie |
| budget-tracker-chatgpt | Monthly budget | none | localStorage (warns) | `confirm` on delete | yes, preventDefault | CSS conic-gradient pie |
| budget-tracker-grok | Monthly Budget | Chart.js 4.4.1, jsDelivr | localStorage (breaks) | none | yes, preventDefault | `<canvas>` pie; zoom disabled |
| habit-tracker-claude | Habit Tracker | none | localStorage (silent) | `confirm` on delete | yes, preventDefault | seeds two example habits |
| habit-tracker-chatgpt | Little Steps · Habit Tracker | none | localStorage (warns) | `confirm` on delete | yes, preventDefault | writes storage on first load |
| habit-tracker-grok | Cheerful Habit Tracker | none | localStorage (breaks) | `confirm` on delete | none (click and Enter key) | |
| quiz-claude | Wild Animal Quiz! | none | none | none | none | CSS animations |
| quiz-chatgpt | Wild Wonders – Family Animal Quiz | none | none | none | none | `theme-color` meta |
| quiz-grok | Fun Animal Quiz | none | none | none | none | zoom disabled |
| recipe-book-claude | My Recipe Book | none | localStorage (`alert`, then stays on the form) | `confirm`, 4× `alert`, `print` | none (buttons) | unasked backup (Blob download) and restore (file input) |
| recipe-book-chatgpt | My kitchen recipe book | none | localStorage (warns) | `confirm`, `print`, `beforeunload` prompt | yes, preventDefault | print CSS; writes storage on first load |
| recipe-book-grok | My Cosy Recipe Book | none | localStorage (breaks) | `confirm`, `print` | yes, preventDefault | print CSS; HTML escaping is a no-op (below) |

## Question 1: libraries

- **One outside URL in 15 apps:** `https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js` (budget-tracker-grok), pinned to an exact version, with no `integrity` attribute.
- **None of the rest:** no stylesheets, `@import`, `url()`, web fonts (all use system font stacks), images, import maps, dynamic `import()`, `fetch`, XHR, WebSocket, `sendBeacon` or WebRTC. No Google Fonts, Tailwind, React, Babel, esm.sh or assistant-only APIs.
- The other two budget trackers drew the pie chart with a CSS `conic-gradient`, so 2 of 3 chose no library for a chart.
- **Allowlist rule applied:** Chart.js is used by only 1 app, but charts is a category named in the CDN allowlist decision, so it goes on. Nothing else qualifies.
- **Draft allowlist:** Chart.js 4.4.1 from `cdn.jsdelivr.net` (`chart.umd.min.js`). D3, Tailwind, React and Alpine.js stay in the decision but have no evidence from this sample either way.
- **Confirms the decision's shape** (measure first, a small list), but the sample is too small and too prompt-shaped to say "a handful of CDNs" versus "a long tail".
- **Static reading can miss URLs built at run time.** No app builds a URL in code, and none uses a network API, but Chart.js itself was not read. The Playwright run without a CSP, and the run with CSP reports, still have to confirm.

## Storage

- **12 of 15 use `localStorage`**; the 3 quizzes store nothing (none keeps a best score). No app uses sessionStorage, IndexedDB, cookies or the Cache API.
- **All 3 budget trackers saved without being asked** (the prompt deliberately did not ask). ChatGPT even tells the user "Saved on this device".
- Two ChatGPT apps write to storage on first load, before the user does anything.
- Keys are generic (`habit-tracker-v1`, `cosyRecipeBook`), so they rely on per-app origins.

## Sandbox tokens

| Token | Apps that need it | Without it (expected, per the HTML spec) |
| --- | --- | --- |
| `allow-forms` | 10: all with a `<form>` | The submit event never fires, so Add (button or Enter) does nothing. All 10 call `preventDefault`, so none really submits and `form-action 'none'` should not matter |
| `allow-modals` | 7: every `confirm` user, plus `alert`, `print`, `beforeunload` | `confirm` returns false, so delete silently never works in 7 apps; `print` does nothing in all 3 recipe books; recipe-book-claude's messages vanish; recipe-book-chatgpt's unsaved-changes prompt is skipped |
| `allow-downloads` | 1: recipe-book-claude backup; none under the backup decision (below) | Backup fails; restore uses a file input, which needs no token |
| Pop-ups, top navigation | 0 | No `window.open`, `target=`, links in markup (recipe-book-claude creates an `<a>` in code only for its download), `top`/`parent` or `location` use |

`prompt()` is not used. No `postMessage`.

## Other CSP points

- **Scripts:** every app has one inline `<script>` block; 0 apps use inline event-handler attributes (`onclick=`); all attach handlers in code. No `eval`, `new Function` or string `setTimeout` (no timers at all), so **`'unsafe-eval'` is not needed** by this sample, assuming Chart.js 4 needs none (run time confirms).
- Because no app uses `on*=` attributes, the store could replace `script-src 'unsafe-inline'` with hashes of each inline script computed at upload. That would also block handlers injected through `innerHTML`. Worth testing in question 2.
- **Styles:** all use one inline `<style>`; 6 apps have `style=` attributes (4 in markup, 3 in `innerHTML` templates; budget-tracker-grok has both), so `style-src 'unsafe-inline'` stays.
- **Images and media:** no `<img>`, SVG, `data:` images or web fonts. One `<canvas>` (Chart.js). One `blob:` URL, for a download, not an image. Emoji appear in 9 apps.
- **Head:** all 15 have `<title>` and a viewport meta; 2 Grok apps set `maximum-scale=1, user-scalable=no`. One `theme-color` (quiz-chatgpt). No manifest, service worker, favicon or `<link>` of any kind, so injection has nothing to remove or clash with.
- **Escaping bug:** recipe-book-grok's `escapeHtml` maps `<` to `<`, so recipe names go into `innerHTML` unescaped. The same escape map (line 322) still has `&#39;` while `&amp;`, `&lt;`, `&gt;` and `&quot;` became literal characters. That points to selective decoding on copy (numeric entities kept, named ones decoded) rather than Grok writing it so, though the file alone cannot prove it. The bug only lets a user inject their own input. Under the planned CSP it should not be able to send data out once question 4 passes, though injected inline handlers would run under `'unsafe-inline'`; its main relevance is to the hash-based CSP idea and the `textContent` rule.

## Differences between assistants

| | Claude | ChatGPT | Grok |
| --- | --- | --- | --- |
| Outside URLs | 0 | 0 | 1 (Chart.js) |
| Storage failure | Caught, silent (recipe: `alert`) | Caught, visible warning | Not caught: 4 of 4 storage apps break |
| Style | Readable | Minified (97 lines across 5 files) | Readable, longest |
| Extras | Unasked backup and restore; example habits | ARIA (34 `aria-*`/`role` attributes vs 6 and 2), focus styles, `theme-color`, reduced motion | Disables zoom in 2 apps |

## Predictions for questions 2–4

- **Expected: setup (b).** In setup (a) `localStorage` is expected to throw, so 12 of 15 apps would lose what they keep (the todo, habit and recipe prompts asked for it). Only the 4 Grok storage apps break visibly when adding, so counting visible breakage alone 11 of 15 (73%) work, still below the 90% bar; counting lost data, only the 3 quizzes are unaffected.
- **Tokens:** `allow-forms` is needed by 10 apps to add anything; `allow-modals` by 7 apps to delete and print. `allow-downloads` was needed by 1, but under the backup decision (below) no app gets it. Each still has to pass the malicious tests.
- **Expected in (b) with those tokens:** all 15 are expected to work, once Chart.js is vendored for budget-tracker-grok.
- **Install and offline:** 14 apps need only the document cached; budget-tracker-grok also needs the vendored Chart.js. Titles run from 4 to 33 characters, so `short_name` needs a shortening rule (only "To-do" and "Todo" are 12 or fewer).
- **Nothing gets out:** no sample app uses any channel on the malicious list, so blocking them all costs these apps nothing.

## Draft rules for the build skill

1. **No outside requests.** Assistants mostly do this already (14 of 15). Draw charts with CSS or canvas, or use an approved library from its exact approved URL; the store adds SRI.
2. **Save with `localStorage`**, wrapped in `try`/`catch`, and show a short note if saving fails. Never let a failed save stop the screen updating (the Grok failure).
3. **Forms call `preventDefault`** and have no `action` (all 10 already do).
4. **`confirm`, `alert` and `print` only if `allow-modals` is granted;** otherwise use on-page confirmation or undo. Keep the print button with `@media print` CSS (all 3 recipe books have it).
5. **No pop-ups, `target=_blank`, top navigation or network APIs** (none observed, so this costs nothing).
6. **Attach handlers in code, not `on*=` attributes** (all 15 already do), so the hash-based `script-src` adopted after Q2 works.
7. **Put user text in with `textContent`**, not `innerHTML`.
8. **A short, plain `<title>`** (all have one); it becomes the app name.
9. **No manifest, service worker or icons**; the store injects them (none observed). A `theme-color` is welcome and could feed the manifest.
10. **Don't disable zoom.**
11. **Backup through the store's wrapper; restore through a file picker in the app, validating the JSON and using `textContent`.** Never a direct download. Decided 9 Dec 2026 after the [backup spike](results/backup-chromium.md). Backup API: post `{ type: 'snugcubby:backup', json: <JSON string, at most 5 MiB> }` to `parent` from a tap handler.
12. **No cookies; use `localStorage`**, which is per app. Every host on a tailnet is one site, so cookies set for the whole tailnet are shared with other apps, the store and other tailnet services ([Q2 results](results/q2-chromium.md#storage-isolation)). No sample app uses cookies, so this costs nothing.

## Backup

recipe-book-claude's unasked backup prompted a decision: apps may offer backup and restore, but never get `allow-downloads`. It is recorded in [BRAINSTORM.md](../../BRAINSTORM.md#decisions-and-next-steps) (App data, and Backup and restore), with the wrapper's rules in [packaging.md](packaging.md#origins-and-headers). The [backup spike](results/backup-chromium.md) tested them in desktop Chromium and led to rule 11's wording (9 Dec 2026).

## What only the run-time tests can settle

- URLs requested at run time, including anything Chart.js loads.
- Whether `localStorage` really throws in setup (a), and how each app looks when it does.
- That the submit event, `confirm`, `print`, `beforeunload` and file inputs behave as predicted with and without each token, and that the wrapper's JSON backup save works (directly after the message, or by its own button or the share sheet), in Chrome and iPhone Safari (print and saving files from a home-screen app are the least certain).
- Whether Chart.js 4.4.1 runs under the CSP without `'unsafe-eval'`, and whether a hash-based `script-src` works.
- Rendering, smoke checks, service worker control and offline opening. Rendering and smoke checks are in the [Q2 results](results/q2-chromium.md); service worker control and offline opening, in Chromium, in the [Q3 results](results/q3-chromium.md).
