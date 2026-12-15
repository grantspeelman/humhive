import 'package:flutter/semantics.dart';
import 'package:material_ui/material_ui.dart';

import 'src/app.dart';
import 'src/graphql_apps_source.dart';
import 'src/url_launcher_link_opener.dart';

/// Keeps the page's semantics tree on, from [main] for as long as the page
/// is open. On the web, Flutter builds the tree (the accessible elements a
/// screen reader, or Playwright, finds by role and label) only once
/// something asks for it; the page asks from the start, so every visitor
/// gets it. Tests dispose of it.
late final SemanticsHandle semantics;

/// Starts the store page with its real adapters.
void main() {
  WidgetsFlutterBinding.ensureInitialized();
  semantics = SemanticsBinding.instance.ensureSemantics();
  runApp(
    StoreApp(
      apps: GraphqlAppsSource(storeClient()),
      links: const UrlLauncherLinkOpener(),
    ),
  );
}
