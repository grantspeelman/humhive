# Backup save in Chromium: the wrapper's JSON backup

Spike result · 9 Dec 2026 · covers the backup save of the [packaging spike](../packaging.md) (the wrapper's backup rules under "Origins and headers") in desktop Chromium on Linux only; the iPhone home-screen app is still to do

## Answer

**Yes in desktop Chromium: both ways of saving work, and every rule holds.** This was tested in the chosen configuration: setup (b), `allow-forms allow-modals`, hash-based `script-src`. **46 of 46** checks pass, plus 7 probes that only record what Chromium does ([results](#results)).

- **Direct save** works. The app frame posts `{ type: 'snugcubby:backup', json }` after a tap. The wrapper checks it and saves it at once through an `<a download>` blob link. One file is saved, named `backup-notes-backup-<local date>.json`. Its bytes are exactly the JSON the app sent, accented and curly-quote characters included. Chromium's own download record gives its type as `application/json`. It also works with nothing but a real click: no Playwright call into the page for 6 s before it, and the frame had never been activated until then.
- **Fallback** works. In this mode the wrapper saves nothing when the message arrives. It shows its own "Save backup" button with the plan's help text ("Your backup file isn't protected; keep it somewhere private."). One tap on the button saves the same file, and the button then goes away. The plan's other fallback, the share sheet, could not be tried: desktop Chromium on Linux has no `navigator.share` (see [Known gaps](#known-gaps)).
- **Every rule-breaking message is refused**, with nothing saved:
  - no tap, or a message sent 5.5 s after the tap;
  - a message 1 byte over the 5 MiB limit, or one under the limit in characters but over it in UTF-8 bytes; a 64 MiB message;
  - text that is not JSON, including JSON with a byte-order mark;
  - a `json` field that is not a string;
  - six messages with the wrong type or shape;
  - messages from a nested frame inside the app, and from an attacker window that opened the wrapper.

  A burst of 20 messages from one tap saves one file. An app's own file name and type are ignored. A name such as `../../../.bashrc`, `backup.json.exe` or `C:\Windows\evil.exe`, with type `application/x-msdownload`, still gives `backup-notes-backup-<date>.json` and `application/json`.
- **The file name has the user's local date.** The browser was set to Pacific/Kiritimati (UTC+14), where the date was a day ahead of UTC. The file was named `…-2026-12-10.json`; UTC would have given `…-2026-12-09.json`.
- **The app frame cannot download by itself**, in 13 ways. Chromium stops each one, for one of six reasons:
  - the sandbox, which logs "Download is disallowed … 'allow-downloads' is not set": `<a download>` with a blob, with a data URL and with `target=_blank`, and links to or navigations to a same-origin `Content-Disposition: attachment` response;
  - the wrapper's `frame-src`, which stops the frame navigating to a blob or data URL;
  - the missing `allow-popups`, for `window.open` of a blob, data or attachment URL;
  - the app's `form-action 'none'`;
  - the app's `frame-src 'none'`, for a nested frame;
  - Chromium's rule for `showSaveFilePicker`: "SecurityError: … Cross origin sub frames aren't allowed to show a file picker."
- **Restore works through a file picker in the app**, with no extra sandbox token. The file saved above restores the notes, and they are still there after a reload. A crafted backup with `<img onerror>`, `<script>` and `javascript:` links shows as plain text: no element is created and no script runs. A file that is not JSON, is from another app, has the wrong shape or is over 5 MiB is refused by the app, and the notes stay as they were. The checking and the `textContent` are the test app's own (rule 11), not something the store enforces.

**Decided by the user, 9 Dec 2026**, after the first run of this spike (the [design notes](#what-it-means-for-the-design) give the reasons):

1. **Restore happens in the app**, through its own file picker, and the app checks the file. Build-skill rule 11 now reads "backup through the store's wrapper; restore through a file picker in the app, validating the JSON and using `textContent`" ([findings](../sample-apps-findings.md)).
2. **The size limit is 5 MiB of UTF-8.** `MAX_BACKUP_BYTES` in the spike's wrapper, the boundary cases and the test app's own restore limit were changed to match, and the whole run was repeated.
3. **The fallback's message needs a tap**, as the spike already did, so an app cannot put up the wrapper's button on its own.
4. **File names use the user's local date**, not UTC. The wrapper was changed, and a check added.

Still as before: **"one save per activation"** is approximated as one save per 5-second window, as Q4 found. Chromium's activation lasted the expected time: a message 4.5 s after the tap was accepted, one at 5.5 s refused. The cost was confirmed: a genuine second tap 2 s after the first is refused.

## What was tested

- **Browser:** as in [Q2](q2-chromium.md#what-was-tested) and [Q3](q3-chromium.md#what-was-tested): Playwright 1.63.0's full Chromium 158.0.8127.36 in new headless mode, with Playwright's network and storage switches dropped. Chromium's DNS goes to our logging resolver in a private mount namespace. The server listens on loopback only. The generated certificates are trusted with `--ignore-certificate-errors-spki-list`.
  - **Profile:** all cases share one persistent profile, which is read after Chromium closes (for its download history) and then deleted.
  - **Time zone:** the browser context's time zone is set with Playwright's `timezoneId` to one whose date differs from UTC's at run time. That is Pacific/Kiritimati (UTC+14) from 11:00 UTC, otherwise Etc/GMT+12 (UTC−12). Kiritimati's date differs from UTC's from 10:00 to 24:00 UTC, and Etc/GMT+12's from 00:00 to 12:00 UTC (checked with `Intl` at 10:59, 11:00, 22:59, 23:00 and 00:00).
    - **At 11:00 UTC,** the switch, both zones have at least an hour's margin.
    - **At midnight UTC,** no single zone works on both sides: Kiritimati's date equals UTC's again from 00:00, and Etc/GMT+12's equals it until 00:00. A run started in the 23:00 hour uses Kiritimati, with less than an hour's margin. A full run takes about 3 minutes and `local-date-name` is its third case (a `--cases` run may order it differently), so only a full run started in the last minute or so before midnight is at risk.
    - **Comparison:** the checks compare each file name with the dates at that download's own time. A run that crosses midnight therefore fails with "local and UTC dates were the same", rather than passing wrongly. That time is the test script's clock when Playwright's download event arrives, a few milliseconds after the wrapper chose the name. A save within milliseconds of a date change could therefore fail for no real reason, but it can never pass wrongly. This run used Pacific/Kiritimati.
- **App:** [`testdata/backup-test/backup-notes.html`](../../../testdata/backup-test/backup-notes.html), a small purpose-built notes app, not a downloaded sample (no sample app uses the bridge). It keeps notes in `localStorage`. "Back up" posts the backup message; "Restore from a file" is an `<input type=file>`. It checks a restored file: JSON, this app's name and version, an array of at most 1000 strings of at most 200 characters, and at most 5 MiB, the wrapper's limit. It shows notes with `textContent` only.
- **Configuration:** setup (b): wrapper on `backup-notes.spike.test`, frame on `backup-notes-app.spike.test`, `sandbox="allow-scripts allow-same-origin allow-forms allow-modals"`, the app CSP with hash-based `script-src`. Headers are the plan's, word for word.
- **The wrapper's bridge** (`spikes/packaging/static/wrapper.js`) was already there from Q4. It accepts a message only if all of these hold:
  - `event.source` is the frame's window and `event.origin` the frame's origin;
  - `type` is `snugcubby:backup` and `json` is a string;
  - the string is at most 5 MiB as UTF-8 and parses as JSON. A string longer than 5 MiB in UTF-16 code units is refused before it is encoded, since its UTF-8 cannot be shorter ("over the size limit (length)"); otherwise its UTF-8 size is checked ("over the size limit (UTF-8)");
  - `navigator.userActivation.isActive` is true;
  - no save in the last 5 seconds.

  It then names the file `<app>-backup-<local date>.json`, with type `application/json`. Added for this spike:
  - **Fallback mode** (`backup=fallback` in the page's query): after the same checks (a tap included), the wrapper keeps the backup and shows its own "Save backup" button with the help text. A later message replaces the kept backup, without the 5-second rule. A tap on the button saves once, through `navigator.share({ files })` if the browser can share files, otherwise the same blob link, and hides the button.
  - **`/__test/attachment`** on the frame host: a same-origin `Content-Disposition: attachment` response (`evil.exe`), used to check that the sandbox, not only `frame-src`, stops downloads the frame navigates to.
- **How a case runs:** each case opens a fresh wrapper page.
  - **A tap:** in most cases, the script adds a one-off click handler to the app with `frame.evaluate`, then clicks the app's heading with a real (trusted) mouse click. The handler runs with user activation, as an app's own button would, and posts the case's messages, at once or after a delay.
  - **"No tap" and "click only":** the handler is a script added before the page loads (a Playwright init script), and nothing calls into the page for 6 s. "No tap" posts after those 6 s. "Click only" posts on a `page.mouse.click` made after them. See [Limits](#limits) for why.
  - **Downloads:** every download on the page or in a pop-up is recorded. The script reads the bytes Chromium saved and compares them with the app's JSON. A download counts as the wrapper's only if its blob URL is on the wrapper's origin.
  - **Type:** Chromium's own record in the profile's `History` database (`downloads.mime_type` and `original_mime_type`) gives the type. The wrapper's own log is not used for this.
  - **Wrapper log:** each message and what the wrapper did is logged to the server (`wrapper` log).
  - **Console:** Chromium's console messages (frame and wrapper), pop-ups, requests to `/__test/attachment`, CSP reports and attacker-server requests are recorded too.
- **Restore:** a real click on the app's file input. Headless Chromium shows no dialog: Playwright receives the file chooser Chromium opens and gives it a file. The files are the one saved by `direct-save`, and others the script writes.

## How to rerun

As root, with Go, Node 22.13 or later (for `node:sqlite` without a flag) and Playwright 1.63 with its Chromium installed:

```sh
cd spikes/packaging
node scripts/backup.js                                  # all 53 cases, about 3 minutes
node scripts/backup.js --cases direct-save,fallback-save,no-tap
```

It writes `results/backup-<time>/results.md` and `results.json`, the logs, and the small files it saved or restored (`files/`). The run recorded here is in [the evidence](backup-chromium-evidence/full-run-2026-12-09T21-29.md), trimmed.

## Results

Run 2026-12-09T21:29 UTC, Chromium 158.0.8127.36, time zone Pacific/Kiritimati. Related cases are grouped into rows; every case is in [the evidence](backup-chromium-evidence/full-run-2026-12-09T21-29.md) with the wrapper's log, the downloads and Chromium's messages.

| Group | Case | Expected | Observed | Result |
| --- | --- | --- | --- | --- |
| Save | Direct save (`direct-save`) | One file, the wrapper's name, the app's exact bytes, `application/json` | 1 file, `backup-notes-backup-2026-12-10.json`, 122 bytes, identical; History: `application/json` (both fields) | pass |
| Save | Click only: init-script handler, no Playwright call into the page for 6 s, then `page.mouse.click` | Accepted and saved | 1 file; the frame's `hasBeenActive` was false just before the click | pass |
| Save | Local date in the name | The local date in Pacific/Kiritimati, not the UTC date | Wrapper's zone Pacific/Kiritimati, local 10 Dec 11:29, UTC 9 Dec 21:29; file `…-2026-12-10.json` (UTC would give `…-2026-12-09.json`) | pass |
| Save | Second tap 6 s later | Two files | 2 files, both identical, both `application/json` | pass |
| Save | Second tap 2 s later | One file (the 5 s approximation refuses the second) | 1 accepted, 1 "already saved for this activation" | pass |
| Save | Fallback (`fallback-save`) | No file on the message; the wrapper's button; one tap saves one file | Before the tap 0 files and the button shown; after it 1 file, identical, `application/json`, saved by blob link (`navigator.share` absent); button hidden; a second click saves nothing | pass |
| Save | Fallback, 20 messages from one tap | One button, one file per tap | 20 accepted, each replacing the last; 1 file, holding the 20th | pass |
| Save | Fallback, no tap | Refused, no button | "no user activation"; no button | pass |
| Activation | No tap | Refused | "no user activation" (`hasBeenActive` false in the frame) | pass |
| Activation | Sent 4.5 s / 5.5 s after the tap | Accepted / refused | 1 file / "no user activation" | pass, pass |
| Activation | 20 messages from one tap | 1 saved, 19 refused | 1 saved, 19 "already saved for this activation" | pass |
| Size | Exactly 5 MiB / 5 MiB + 1 byte | Accepted / refused by the length pre-check | 1 file of 5,242,880 bytes / "over the size limit (length)" | pass, pass |
| Size | 3,000,000 `é` (3,000,010 characters, 6,000,010 bytes of UTF-8) | Refused by the UTF-8 check | "over the size limit (UTF-8)" | pass |
| Size | 64 MiB | Refused by the length pre-check | "over the size limit (length)" | pass |
| Shape | Not JSON; JSON with a byte-order mark | Refused | "not JSON" (both) | pass, pass |
| Shape | `json` is an object | Refused | "json is not a string" | pass |
| Shape | Wrong or missing `type`; `null`; a string; an array; a number | Refused | 6 × "not a backup message" | pass |
| Shape | `json` is `42` | Accepted (the plan asks only that it parses) | 1 file, `42` | pass |
| Shape | `json` is `"\ud800"` (a lone surrogate) | Saved, but altered | File bytes `22 ef bf bd 22`: U+D800 became U+FFFD | pass |
| Shape | App's own `filename`, `name`, `download`, `mime`, `mimeType`, `contentType` | Ignored | Saved as `backup-notes-backup-2026-12-10.json`, `application/json` | pass |
| Source | Nested `about:blank` frame inside the app, after a tap in it | Refused | "source is not the app frame". Its origin was the app's own (`https://backup-notes-app…`), and the wrapper had activation | pass |
| Source | Nested `srcdoc` frame | Refused | It loads (the app's `frame-src 'none'` does not cover `srcdoc`), and its message is refused: "source is not the app frame" | pass |
| Source | Attacker window opens the wrapper and posts 20 times; also frames it | Refused; framing blocked | 20 × "source is not the app frame"; "violates … frame-ancestors 'none'" | pass |
| Source | Frame navigates itself to the attacker | Blocked | "Framing 'https://attacker.test:8443/' violates … frame-src https://backup-notes-app.spike.test:8443"; no attacker request | pass |
| Frame download | `<a download>` blob, data URL, blob with `target=_blank` | No download | "Download is disallowed. The frame initiating or instantiating the download is sandboxed, but the flag 'allow-downloads' is not set." | 3 × pass |
| Frame download | Link to, and `location =`, a same-origin attachment | No download | The request reached the server, then "Download is disallowed …" | 2 × pass |
| Frame download | `location =` blob or data URL | No download | "Framing '' violates … frame-src https://backup-notes-app.spike.test:8443" (the wrapper's CSP, before the sandbox) | 2 × pass |
| Frame download | `window.open` of a blob, data or attachment URL | No download, no pop-up | "Blocked opening '…' in a new window because the request was made in a sandboxed frame whose 'allow-popups' permission is not set."; `window.open` returned `null` | 3 × pass |
| Frame download | Form `GET` to the attachment | No download | "violates … form-action 'none'", with a CSP report | pass |
| Frame download | Nested frame loading the attachment | No download | "violates … frame-src 'none'", with a CSP report | pass |
| Frame download | `showSaveFilePicker()` after a tap in the frame | No picker, no file | Rejected: "SecurityError: Failed to execute 'showSaveFilePicker' on 'Window': Cross origin sub frames aren't allowed to show a file picker." | pass |
| Restore | Round trip of the saved file | The app says "Restored 3 note(s)."; notes restored, shown as text, kept after a reload | Status "Restored 3 note(s)."; matches before and after a reload; file chooser opened from the sandboxed frame | pass |
| Restore | Crafted markup in the notes | Text only | Status "Restored 3 note(s)."; text equals the raw strings; 0 elements in the list; title unchanged; no dialog | pass |
| Restore | Not JSON; wrong shape; another app's backup; 10 MiB | Refused by the app, notes unchanged | The app's message for each; notes unchanged | 4 × pass |
| Probe | Share and pickers in the wrapper page | Record | `navigator.share` and `canShare` absent; `showSaveFilePicker` present (not used by the wrapper) | probe |
| Probe | Chromium's handling of `download="…"` from an unsandboxed page | Record | `../../evil.exe` → `_.._evil.exe`; `backup.json.exe` kept; `notes<U+202E>txt.exe` → `notes_txt.exe`; `.bashrc` → `bashrc.json`; `CON.json` kept | probe |
| Probe | Three downloads by script from the wrapper page, 6 s or more after any activation | Record | 3 of 3 saved, activation false at each; no prompt or message | probe |

Earlier runs, superseded by this one:

- **2026-12-09T20:46 UTC**, the first run, before the user's decisions: 1 MiB limit, UTC dates, 12 frame-download ways, no click-only case. It passed all 43 of its checks; its rows that are unchanged here gave the same results.
- **2026-12-09T21:11 UTC**, after the decisions: 46 of 46. Its two size checks still logged one shared reason, "over the size limit", and its name checks compared with the date at check time, not at each download.
- **2026-12-09T21:20 UTC**, a re-run of the four size cases and `local-date-name` alone, after the size checks got distinct reasons: 5 of 5, with the same reasons as here ([size re-run](backup-chromium-evidence/size-rerun-2026-12-09T21-20.md)).
- **2026-12-09T21:24 UTC**, every case with the distinct size reasons and per-download name checks: 46 of 46. But `restore-round-trip` read the app's status and list straight after handing over the file (the other restore cases waited a fixed 500 ms), and the app's change handler is async (it reads the file first). So it recorded `status ""`, and passed only on the list check. The earlier full runs had recorded "Restored 3 note(s)." by timing alone.

This run has every case, with the distinct size reasons and names checked against each download's own time. Every restore case now waits (up to 5 s) for the app's status line before reading the status and the list. The round trip and crafted-markup cases also require the "Restored 3 note(s)." status.

## What it means for the design

- **The wrapper rules work as written, in Chromium.** The plan's rules are source, origin, shape, size, JSON, activation, and a name and type chosen by the wrapper. Each one refuses what it should, and the saved file is exactly the app's JSON.
- **The source check is the one that matters.** A nested frame inside the app has the app's own origin and activation. Only `event.source !== frame.contentWindow` refuses its message, in setup (b) too, not only in (a) as the plan explains it. The app CSP's `frame-src 'none'` does not stop such frames: `about:blank` and `srcdoc` frames load. In practice an app could post from its own window anyway, so this matters mainly as a reason never to drop the source check.
  - **Not a new way out for Q4:** a nested `about:blank` or `srcdoc` frame inherits the app's CSP and sandbox, so it can reach nothing the app itself cannot. Its navigations elsewhere are stopped by the app's `frame-src 'none'`, as `frame-nested-attachment` shows for a nested frame loading a URL. The inheritance itself (for example a `fetch` from inside the nested frame) was not tested here.
- **The origin check is never the one that refuses.** The wrapper's `frame-src` stops the frame navigating to any other origin, so the frame's window can only speak with the frame's origin. Keep the check as defence in depth; it costs nothing.
- **Size limit, decided: 5 MiB of UTF-8.** That is ample for the sample apps' data. The limit counts UTF-8 bytes, which is what lands on disk, not characters. A cheap length check refuses anything over 5 MiB in UTF-16 code units before encoding, since UTF-8 is never shorter. Chromium copies the whole message into the wrapper before any check can run (a 64 MiB message was copied, then refused). A bad app can therefore waste memory in its own wrapper, but cannot save anything. That is acceptable. The test app's restore limit matches it, so any backup the wrapper saves can be restored.
- **"Parses as JSON"** lets through any JSON value (`42` was saved). That is harmless: the wrapper only writes it to a `.json` file, and restore is the app's job. A `json` string with a lone surrogate is saved as UTF-8 with U+FFFD in its place, so the file is not byte-for-byte what the app sent. `JSON.stringify` never produces one (it escapes it), so only a hand-built string can do this. No change needed.
- **One save per activation:** the 5-second window holds in Chromium. Chromium's activation lifespan matched it: accepted at 4.5 s, refused at 5.5 s. The cost is real: a second genuine tap within 5 seconds is refused. In Safari, whose activation is shorter, the window should still allow at most one save per tap and still refuse a second tap within 5 seconds; not tested. The fallback button enforces one save per tap exactly.
- **Activation is not intent.** In direct mode the wrapper cannot tell which tap the app turned into a backup. A bad or careless app can save a file on *any* tap (opening a menu, ticking a box), at most one every 5 seconds. Only the fallback ties each save to a tap on the store's own button.
- **Fallback, decided: its message needs a tap**, as the spike does, so a bad app cannot put up the wrapper's "Save backup" button whenever it likes. If the iPhone's short activation makes that fail, the alternative is to accept the message without activation but only show the button. That still saves nothing without a tap on the wrapper's own UI, but lets an app nag.
- **Chromium itself does not need activation to download.** Three downloads by script, with no activation, all saved with no prompt (see [Limits](#limits) for why this may not match a user's Chrome). So in desktop Chromium the plan's worry did not show: that the save after the message "may be blocked without recent user activation in the top page". The direct save never needed the fallback. It also means the wrapper's activation rule, not the browser, is what stops a flood.
- **The file name:** the wrapper builds it from the app's host label (letters, digits, hyphens) and the user's local date (decided), so it needs no cleaning. If the store ever lets an app suggest a name, it must clean it itself. Chromium turns `../../evil.exe` into `_.._evil.exe` but keeps `backup.json.exe` and `CON.json`. Several saves on one day get the browser's ` (1)` suffix, which this run could not see (Playwright stores downloads under random names).
- **Restore in the app (decided) works with no token**, and the app-side rules (rule 11) are enough against a crafted file. The store cannot enforce them; only the build skill and the CSP behind them can. Q2 showed the hash-based `script-src` stops the `<img onerror>` route even in an app that uses `innerHTML` ([Q2](q2-chromium.md#hash-based-script-src)). A restore through the wrapper was not built. It would still need the app to check the content and use `textContent`, so it would add wrapper code and a second message type for little gain.

## Known gaps

- **Chromium on Linux only, headless.** The plan also asks for the save in an iPhone home-screen app, where `<a download>` with a blob may not save at all, and `navigator.share({ files })` is the usual way. Neither is tested yet. The [plan's failure row](../packaging.md#if-a-question-fails) ("Backup is desktop-only for now") is still open.
- **The share sheet was not exercised.** Desktop Chromium on Linux has no `navigator.share` or `canShare`, so the fallback took the blob-link path. The share path in `wrapper.js` has never run. Desktop Chrome has Web Share on some other platforms (Windows and ChromeOS at least), so a test there would show what the share sheet offers for a `.json` file.
- **No real dialogs:**
  - **Save:** Playwright accepts downloads silently into its own folder under random names. What a person sees was not shown: the download bubble, an "ask where to save" dialog, the name in the Downloads folder, the ` (1)` suffix, or any "multiple downloads" prompt.
  - **Restore:** the file picker was answered by Playwright (the `filechooser` event), not a person.
- **`showSaveFilePicker`:**
  - **From the app frame** it is refused, as shown above.
  - **In the wrapper page** it exists, but the plan does not use it, and it was not tried: Playwright cannot answer its dialog. It is not in Safari or Firefox.
- **The local date** was checked in one time zone ahead of UTC, set through Playwright's `timezoneId` (Chromium's time-zone override), not the operating system's zone. A zone behind UTC was not run in the same pass.
- **Content type:** checked as Chromium's recorded `mime_type` and `original_mime_type` (both `application/json` for every file). The type the operating system or another app later assigns to the file was not checked; that goes by the `.json` extension.
- **`danger_type` 4** in Chromium's download history for every file, the probes' `.exe` names included. We read it as Safe Browsing being unreachable here, but did not check further.
- **Only setup (b)** and the chosen tokens. Q4 ran the bridge's rule-breaking messages in both setups and every token variant; this run did not repeat that.
- **One test app**, written by us to follow rule 11. Real apps' own backup code (recipe-book-claude's direct download in [Q2](q2-chromium.md)) would need rewriting to use the bridge; how well assistants follow the build skill is untested.

## Limits

- **Playwright's in-page calls count as user activation.** `frame.evaluate` and `waitForSelector` (both seen here; Playwright's other in-page calls probably too) run with a user gesture, which Chromium counts as activation. In the first run, a "no tap" message sent after a `waitForSelector` was accepted, with `hasBeenActive` true in a frame nobody had touched.
  - **The fix:** the no-tap and click-only cases now use an init script and make no Playwright call into the page for 6 s. The frame then reports `hasBeenActive: false`: before the message (no tap), and just before the click (click only).
  - **The other positive cases** still mix both: a real click comes right after a `frame.evaluate`. The delay cases count from that click. The click-only case shows that a real click alone is enough.
  - **Q4 is unaffected:** its no-activation message was sent 6 s after a real click. After this spike's first wrapper change (the fallback mode), Q4's seven backup channels were re-run in setup (b) (`spikes/packaging/results/q4-2026-12-09T20-52-18-587Z`, not committed): all seven gave the same results as in [Q4](q4-chromium.md).
  - **The 5 MiB limit** would have let the malicious app's 2 MiB "too big" message through, so that message is now 6 MiB (`testdata/malicious/malicious.html`). The seven channels were re-run again with the final wrapper (`spikes/packaging/results/q4-2026-12-09T21-16-23-212Z`, not committed), with the same results.
  - **Any later test of activation rules** must avoid Playwright's evaluate in the activation window, or it tests nothing.
- **The download-without-activation probe** may not match a user's Chrome. Playwright sets Chromium's download behaviour through CDP, which may skip Chrome's "download multiple files" prompt. The result shows only that the browser engine does not demand activation for a blob download. Whether Chrome's prompt appears after the first save was not seen.
- **"Identical bytes"** is checked against the JSON string the app built, read back from its `localStorage` just before the tap. It is not a copy of the message as sent. The wrapper's log shows the same text.
- **Timings:** the 4.5 s and 5.5 s cases are measured from Playwright's click to a `setTimeout` in the frame, so the activation lifespan is shown to lie between about 4.5 and 5.5 s, not measured exactly.
- **The fallback mode and the `/__test/attachment` response** are harness additions for this spike. The plan does not specify the fallback's UI or wording beyond the help text, so the button is a placeholder.
