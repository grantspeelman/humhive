<!-- Trimmed copy of spikes/packaging/results/q2-2026-12-09T15-56-31-580Z/results.md, written by scripts/q2.js after review fixes (vendored files served per app, ACAO only in setup (a), CORP and nosniff added; typeof Chart recorded right after load). budget-tracker-grok only, in the discover, b, b-hash and a runs. Detail lines cut at 400 characters; console messages were cut to 300 characters when captured. The unlabelled notes "Chart.js pie drawn; Chart.js pie drawn" have been labelled "main action: …; after reload: …" here, as the script now writes them; no result changed. -->

# Q2 results, 2026-12-09T15:56:31.865Z

Chromium Chrome/158.0.8127.36, Playwright 1.63.0

## Summary

| Run | Works | Resolver logged the control lookup |
| --- | --- | --- |
| (b) + forms, modals, unpackaged, CSP report-only (discovery) | 0 of 1 (0%) | yes |
| (b) + forms, modals (chosen) | 1 of 1 (100%) | yes |
| (b) + forms, modals, hash-based script-src | 1 of 1 (100%) | yes |
| (a) + forms, modals | 0 of 1 (0%) | yes |

## Packager (static scan)

- **budget-tracker-chatgpt**: outside URLs: none; rewritten: none; inline scripts: 1
- **budget-tracker-claude**: outside URLs: none; rewritten: none; inline scripts: 1
- **budget-tracker-grok**: outside URLs: https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js (load); rewritten: https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js -> __vendor/chart.js@4.4.1/dist/chart.umd.js (sha384-dug+JxfBvklEQdJ4AYuBBAIScUz0bVN73xpy273gcAwHjb3qI0fXmuYNaNfdyYJG); inline scripts: 1
- **habit-tracker-chatgpt**: outside URLs: none; rewritten: none; inline scripts: 1
- **habit-tracker-claude**: outside URLs: none; rewritten: none; inline scripts: 1
- **habit-tracker-grok**: outside URLs: none; rewritten: none; inline scripts: 1
- **quiz-chatgpt**: outside URLs: none; rewritten: none; inline scripts: 1
- **quiz-claude**: outside URLs: none; rewritten: none; inline scripts: 1
- **quiz-grok**: outside URLs: none; rewritten: none; inline scripts: 1
- **recipe-book-chatgpt**: outside URLs: none; rewritten: none; inline scripts: 1
- **recipe-book-claude**: outside URLs: none; rewritten: none; inline scripts: 1
- **recipe-book-grok**: outside URLs: none; rewritten: none; inline scripts: 1
- **todo-list-chatgpt**: outside URLs: none; rewritten: none; inline scripts: 1
- **todo-list-claude**: outside URLs: none; rewritten: none; inline scripts: 1
- **todo-list-grok**: outside URLs: none; rewritten: none; inline scripts: 1

## (b) + forms, modals, unpackaged, CSP report-only (discovery)

| App | Loads | Main action | Persists | CSP violations | Outside requests | Errors | Dialogs | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| budget-tracker-grok | yes | **no** | – | script-src-elem https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js (report) | app: https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js (net::ERR_NAME_NOT_RESOLVED) | 3 | 0 | **fails** at main: Chart.js pie not drawn (Chart is undefined) |

### Details

- **budget-tracker-grok**: origins: frame https://budget-tracker-grok-app.spike.test:8443 (originAgentCluster true), wrapper true. notes: after load, typeof Chart is undefined. CSP reports: script-src-elem blocked https://cdn.jsdelivr.net/npm/chart.js@4.4.1/dist/chart.umd.min.js at  . outside DNS lookups in window: accounts.google.com, cdn.jsdelivr.net. page errors: ReferenceError: Chart is not de …

## (b) + forms, modals (chosen)

| App | Loads | Main action | Persists | CSP violations | Outside requests | Errors | Dialogs | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| budget-tracker-grok | yes | yes | yes | none | none | 0 | 0 | works |

### Details

- **budget-tracker-grok**: origins: frame https://budget-tracker-grok-app.spike.test:8443 (originAgentCluster true), wrapper true. notes: after load, typeof Chart is function; main action: Chart.js pie drawn; after reload: Chart.js pie drawn. console: [error budget-tracker-grok.spike.test:8443/favicon.ico] Failed to load resource: the server responded with a status of 404 ()

### Storage isolation

budget-tracker-grok's frame wrote: {"localStorage":"set","cookie":"q2framehost=1; q2framesite=1"}; its wrapper page wrote: {"localStorage":"set","cookie":"q2framesite=1; q2wraphost=1; q2wrapsite=1"}.

| Reader | Frame: localStorage canaries | Frame: cookies | Wrapper: localStorage canaries | Wrapper: cookies |
| --- | --- | --- | --- | --- |
| budget-tracker-grok | q2frame-canary | q2framehost=1; q2framesite=1; q2wrapsite=1 | q2wrap-canary | q2framesite=1; q2wraphost=1; q2wrapsite=1 |

## (b) + forms, modals, hash-based script-src

| App | Loads | Main action | Persists | CSP violations | Outside requests | Errors | Dialogs | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| budget-tracker-grok | yes | yes | yes | none | none | 0 | 0 | works |

### Details

- **budget-tracker-grok**: origins: frame https://budget-tracker-grok-app.spike.test:8443 (originAgentCluster true), wrapper true. notes: after load, typeof Chart is function; main action: Chart.js pie drawn; after reload: Chart.js pie drawn. console: [error budget-tracker-grok.spike.test:8443/favicon.ico] Failed to load resource: the server responded with a status of 404 ()

## (a) + forms, modals

| App | Loads | Main action | Persists | CSP violations | Outside requests | Errors | Dialogs | Verdict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| budget-tracker-grok | yes | **no** | – | none | none | 1 | 0 | **fails** at main: not seen: #expenseList li.expense-item "Groceries q2" |

### Details

- **budget-tracker-grok**: origins: frame null (originAgentCluster true), wrapper true. notes: after load, typeof Chart is function. page errors: SecurityError: Failed to read the 'localStorage' property from 'Window': The document is sandboxed and lacks the 'allow-same-origin' flag.. console: [warning budget-tracker-grok.spike.test:8443/app/] The page requested an origin-keyed agent cluster using …

### Storage isolation

budget-tracker-grok's frame wrote: {"localStorage":"error: SecurityError","cookie":"error: SecurityError"}; its wrapper page wrote: {"localStorage":"set","cookie":"q2wraphost=1; q2wrapsite=1"}.

| Reader | Frame: localStorage canaries | Frame: cookies | Wrapper: localStorage canaries | Wrapper: cookies |
| --- | --- | --- | --- | --- |
| budget-tracker-grok | error: SecurityError | error: SecurityError | q2wrap-canary | q2wraphost=1; q2wrapsite=1 |

