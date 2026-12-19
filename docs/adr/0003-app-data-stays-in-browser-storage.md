# 3. App data stays in browser storage

Date: 3 Dec 2026

## Status

Accepted

## Context

Static apps save their data in the browser. Many users will run the store on a laptop that sleeps, and an app installed on a phone should keep working while it does. Apps never get `allow-downloads`, which would let a bad app drop any file on the device ([backup save](../spike-findings.md#backup-save)), so a backup needs another way out.

## Decision

Browser storage only in v1: each device keeps its own copy, no sync. Backups are a JSON export saved through the store's wrapper, restored from a file.

Decided 9 Dec 2026 after the [backup spike](../spike-findings.md#backup-save): the app hands a JSON string to the wrapper after a tap, and the wrapper names the file and saves it. The fallback (the wrapper's own "Save backup" button) also needs the tap. Restore is in the app, through its own file picker; the app validates the JSON and uses `textContent` ([build-skill rule 11](../spike-findings.md#build-skill-rules)). The wrapper's rules are in the [spike findings](../spike-findings.md#backup-bridge); the limits are in the architecture doc's [Backup and restore](../architecture.md#backup-and-restore).

**Chosen over:** syncing data between devices (deferred until a sync design exists); `allow-downloads` on the app frame.

## Consequences

A budget on the phone and on the laptop are separate copies until a sync design exists.

In desktop Chromium the wrapper's direct save and its fallback button both work, every rule held and restore from a file picker in the app worked (9 Dec 2026, [backup results](../spike-findings.md#backup-save)). On the iPhone both saves and restore work, in a tab and a home-screen app, and the fallback uses the share sheet.

"One save per tap" is only approximated, by a window while the tap's activation lasts, so an app can turn any tap into a saved file. Only the fallback ties a save to the store's own button. Showing a restored backup safely is the app's job; the store can't enforce it.

On iPhone, data saved in the app frame is lost when Safari or the home-screen app closes ([storage finding](../spike-findings.md#storage-on-iphone)), which must be solved before the frame returns.

## Source

BRAINSTORM.md, decisions table, rows "App data" and "Backup and restore" (its architectural point; its limits and file naming go to the [architecture doc](../architecture.md#backup-and-restore)).
