# Humhive store page

The Flutter web page that lists the apps in the store, each with its link and
a QR code of the link. It talks to the store over GraphQL at `/graphql` on the
origin it is served from (S6b serves it; see `plans/first-workflow-skeleton.md`).

Run these from this directory, with the Flutter that `mise.toml` pins:

| Command | What it does |
|---|---|
| `flutter pub get --enforce-lockfile` | Installs the packages in `pubspec.lock` |
| `flutter test` | Runs the widget and unit tests |
| `rake flutter:cover` | Runs them and checks they cover 100% of the hand-written lines |
| `dart run build_runner build` | Regenerates the GraphQL client (`lib/graphql/*.graphql.dart`, committed) |
| `flutter build web` | Builds the page into `build/web/` |

- `lib/graphql/schema.graphql` is a symlink to the repository's one
  `schema.graphql`; the query the page sends is `lib/graphql/apps.graphql`.
- The page reaches the outside world through two ports, declared in
  `lib/src/store_page.dart`: `AppsSource` (the GraphQL client) and
  `LinkOpener` (url_launcher, opening a new tab). The widget tests use the
  fakes in `test/fakes.dart`.
