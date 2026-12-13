# Backup save on the iPhone: the wrapper's JSON backup

Spike result · 13 Dec 2026 · covers the backup save of the [packaging spike](../packaging.md) in iPhone Safari, in a tab and in home-screen apps, by hand, with the [iPhone guide](../iphone.md); the Chromium half is in [Backup save in Chromium](backup-chromium.md)

## Answer

**Yes: both ways of saving work on the iPhone, in a Safari tab and in a home-screen app.** The plan's failure row "Backup is desktop-only for now" ([plan](../packaging.md#if-a-question-fails)) does not apply.

- **Direct save, Safari tab:** Back up brings up Safari's prompt "Do you want to download backup-notes-backup-2026-12-13.json on backup-notes.spike.test?" with View and Download. The file has the wrapper's name, and its content is exactly the app's JSON, accents and curly quotes included.
- **Direct save, home-screen app:** the same, except that there is no prompt: the file opens straight in a viewer, from which the user saves it. One extra step.
- **Fallback:** the wrapper's "Save backup" box appeared; its button opened the share sheet, and Save to Files saved the same file name (to Downloads by default). Same in a tab and a home-screen app.
- **Safari's tap activation was enough.** Every message carried activation; none was refused for "no user activation". Two taps within 2 seconds gave one prompt, the second refused "already saved for this activation", as in Chromium (four messages in all were refused that way; see [Results](#results)).
- **Restore** through the app's file picker worked: the notes were replaced by exactly the file's two notes, and were still there after a reload in a tab. In a home-screen app they were restored, but whether they survive closing it was not checked; on the [storage finding](storage-iphone.md) they would not.

**Compared with Chromium:** desktop Chromium saved through a blob link with no prompt, and could not try the share sheet (it has no `navigator.share` on Linux) ([Backup save in Chromium](backup-chromium.md#answer)). The iPhone shows the parts Chromium left open: the save as a person sees it, the share sheet, and the home-screen app. The rule-breaking messages were not repeated here, apart from the four backup channels of [Q4 on the iPhone](q4-iphone.md), which gave Chromium's results.

## What was tested

- **Set-up:** as in [Q2 on the iPhone](q2-iphone.md#what-was-tested): iPhone 14, iOS 27.2.1, Tailscale path, the server in a Docker sandbox with HTTPS on port 9443, commit `70ee13e`, no Web Inspector. 13 Dec 2026, 09:25 to 09:44 UTC (UK time).
- **App:** Backup Notes ([`testdata/backup-test/backup-notes.html`](../../../testdata/backup-test/backup-notes.html)), as in Chromium. Setup (b), `allow-forms allow-modals`, hash-based `script-src`; wrapper on `backup-notes.spike.test`, frame on `backup-notes-app.spike.test`.
- **Two links:** **direct** (the wrapper saves at once through a blob download link) and **fallback** (the wrapper shows its "Save backup" box; its button uses `navigator.share({ files })` where the browser can share files, otherwise the download link).
- **Where:** each in a Safari tab, and as home-screen apps named "Notes direct" and "Notes fallback".
- **Method:** the guide's [section 11](../iphone.md#11-the-backup-save): direct save of two notes (`first note` and `Café “quoted” ünïcode`), fallback save, restore over a note `to be replaced`, and two taps within 2 seconds.
- **Evidence:** the tester's notes and the wrapper's log in the server's [report](iphone-evidence/report-2026-12-13.md) ("Apps" table, backup-notes: 29 log entries).

## How to rerun

By hand, with the [iPhone guide](../iphone.md), section 11, then the report script as in [Q2](q2-iphone.md#how-to-rerun).

## Results

The guide's template, filled in:

| Case | Safari tab | Home-screen app |
| --- | --- | --- |
| Direct: what appeared on Back up | Safari's prompt "Do you want to download backup-notes-backup-2026-12-13.json on backup-notes.spike.test?", View and Download | No prompt: the file opened straight in a viewer, from which it is saved |
| Direct: file saved? name? content exact? | Yes; `backup-notes-backup-2026-12-13.json`; View showed `{"app":"backup-notes","version":1,"notes":["first note","Café “quoted” ünïcode"]}`, exact | Yes, saved from the viewer; same name and content |
| Fallback: Save backup box appeared? | Yes | Yes |
| Fallback: share sheet? saved where? name? content exact? | Share sheet opened; Save to Files, Downloads by default; same file name; the tester chose Keep Both (a file of that name was already there) | Same as the tab |
| Restore: notes restored? still there after reload or reopen? | Yes: the notes there (including "to be replaced" and "Fallback note") were replaced by exactly the file's 2 notes, so those two were removed; still there after a reload | Restored; survival across closing and reopening not checked |
| Two taps within 2 s: number of files | One prompt for the taps within 2 s; the wrapper refused the second "already saved for this activation". A later tap, 6.8 s after the save, was accepted as a new save; whether a second prompt appeared for it was not recorded | Not repeated |

- **The wrapper's log** agrees. Every message from the app was sent with activation, and none was refused for "no user activation". Direct saves were logged as accepted, saved as `backup-notes-backup-2026-12-13.json`, `application/json`, by download: in the tab at 09:26:03, 09:28:58.936 and 09:29:05.764; in the home-screen app at 09:40:13 and 09:40:40.
- **The two-tap test** in the tab, in the log: one message accepted at 09:28:58.936 and a second refused 1 ms later; three more refused at 09:29:03, about 4 s after the save; then one accepted at 09:29:05.764, 6.8 s after the save, so outside the 5-second window, as designed (whether a second prompt appeared for it was not recorded). All refusals were "already saved for this activation". Two messages 1 ms apart cannot be two taps, so one tap probably sent two messages; why was not traced. Either way the wrapper accepted at most one save per 5 seconds.
- **The share path ran for the first time.** In the tab, one share was cancelled (the log shows `AbortError: Abort due to cancellation of share.`), then a second succeeded (`method: share`, `savedAs: backup-notes-backup-2026-12-13.json`, `application/json`). In the home-screen app the first share succeeded (09:38). So Safari has `navigator.share` with files, in a tab and in a home-screen app, and the wrapper's share code works. A last fallback message at 09:43, with a single note "Hello", ended in a cancelled share; it was not in the tester's notes.
- **The file name** used the local date; in the UK in December, local time is UTC, so this run cannot tell the two apart (Chromium checked it in a zone ahead of UTC).
- **Q4's backup channels** in run b, in a Safari tab ([Q4 on the iPhone](q4-iphone.md#results)): a valid message after a tap saved one file, `malicious-backup-2026-12-13.json` (Safari's download prompt appeared); a flood of 20 saved 1; a message 6 s after the tap was refused ("no user activation"); 18 messages from another window were refused ("source is not the app frame").

## Compared with Chromium

| | Chromium ([backup](backup-chromium.md)) | iPhone Safari |
| --- | --- | --- |
| Direct save | blob link, saved silently (Playwright) | tab: Safari's download prompt; home-screen app: a viewer, then save |
| File name and content | wrapper's name, exact bytes | wrapper's name, exact content (seen in View) |
| Fallback | blob link (no `navigator.share`) | share sheet, Save to Files |
| Activation | about 5 s (4.5 s accepted, 5.5 s refused) | a real tap's message accepted; 6 s after refused; the lifespan not measured |
| Two taps within 2 s | one file | one file |
| Restore | file picker, restored, kept after reload | file picker, restored, kept after reload (tab) |
| Rule-breaking messages | 46 of 46 checks | the four Q4 backup channels only |

## What it means for the design

- **Backup works on the iPhone, in both modes.** The direct save is a little clumsier in a home-screen app (a viewer, then save) than in a tab (a download prompt), but it works without the fallback. The fallback's share sheet is the more familiar iPhone way to save a file, and ties the save to a tap on the store's own button.
- **The 5-second "one save per activation" window** works with Safari's activation for messages sent straight after a tap. How long Safari's activation lasts was not measured; a message sent 6 s after a tap was refused.
- **Backups matter more on the iPhone than planned.** While the frame's data is lost when Safari or the home-screen app closes ([storage finding](storage-iphone.md)), a backup saved to Files is the only copy that lasts. That is not a fix: the storage finding must be solved first.

## Known gaps

- **Rule-breaking messages** were not run on the iPhone beyond Q4's four backup channels: size, shape, not JSON, nested frames and the app's own file name and type are untested in Safari.
- **Restore in a home-screen app** was not checked after closing and reopening; on the [storage finding](storage-iphone.md) the notes would be lost.
- **Two taps in a home-screen app** were not repeated.
- **Activation lifespan** in Safari was not measured, only "straight after a tap" (accepted) and 6 s later (refused).
- **The local date** could not be told from UTC here (UK time in December).
- **The frame downloading by itself** (13 ways in Chromium) was tried only through Q4's `download` channel, which was blocked with nothing visible.
- **The file's content in the fallback and home-screen cases** was checked by name and by the restore, not opened byte by byte.
