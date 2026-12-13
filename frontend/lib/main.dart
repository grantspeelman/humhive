import 'package:material_ui/material_ui.dart';

import 'src/app.dart';
import 'src/graphql_apps_source.dart';
import 'src/url_launcher_link_opener.dart';

/// Starts the store page with its real adapters.
void main() {
  runApp(
    StoreApp(
      apps: GraphqlAppsSource(storeClient()),
      links: const UrlLauncherLinkOpener(),
    ),
  );
}
