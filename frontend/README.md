# Humhive store page

The Flutter web page that lists the apps in the store, each with its link and
a QR code of the link. `humhive serve` serves it at `/`, built into the binary
(D27 in `plans/first-workflow-skeleton.md`), and it talks to the store over
GraphQL at `/graphql` on the same origin.

Run these from this directory, with the Flutter that `mise.toml` pins:

| Command | What it does |
|---|---|
| `flutter pub get --enforce-lockfile` | Installs the packages in `pubspec.lock` |
| `flutter test` | Runs the widget and unit tests |
| `rake flutter:cover` | Runs them and checks they cover 100% of the hand-written lines |
| `dart run build_runner build` | Regenerates the GraphQL client (`lib/graphql/*.graphql.dart`, committed) |
| `rake page:build` | Builds the page for the web, with CanvasKit bundled (no CDN), into `internal/storepage/dist/`, where `go build` embeds it |
| `rake build` | Builds the page, then `bin/humhive` with it built in: the way to build a binary to run |
| `rake e2e` | Builds the page and humhive with `-tags e2e`, then runs the Playwright tests in `e2e/` against it, in Chromium and WebKit (`rake "e2e[chromium]"` for Chromium only) |

- `lib/graphql/schema.graphql` is a symlink to the repository's one
  `schema.graphql`; the query the page sends is `lib/graphql/apps.graphql`.
- The page gets the apps through one port, `AppsSource` (the GraphQL client),
  declared in `lib/src/store_page.dart`. Each app's link is url_launcher's
  `Link` with `LinkTarget.blank`, so the app opens in a new tab and the
  store's tab stays put (D34). The widget tests use the fakes in
  `test/fakes.dart`, including one for url_launcher's platform side.
- `web/flutter_bootstrap.js` loads the page without a service worker, tells
  every browser to use the full CanvasKit (the only one the store ships), and
  points Flutter's fallback fonts at the store instead of
  `fonts.gstatic.com` (D28). The store has none, so characters the bundled
  Roboto lacks (emoji, other scripts) show as boxes. The page makes no
  request to another host.
- `main.dart` turns the semantics tree on, so screen readers and Playwright
  find the links by role and label ("Open <name>").
- Without `rake page:build`, `go build` embeds only a placeholder, and the
  store answers `/` with a 404 that says to build with `rake build`.
