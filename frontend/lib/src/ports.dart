// The store page's ports: what it needs from the outside world. Each has a
// real adapter (graphql_apps_source.dart, url_launcher_link_opener.dart) and
// a fake for the widget tests (test/fakes.dart).

import '../graphql/apps.graphql.dart';

/// Where the store page gets the apps from.
abstract interface class AppsSource {
  /// Every app in the store, oldest first, as the `apps` query returns them.
  Future<List<Query$Apps$apps>> apps();
}

/// Opens an app's link for the person looking at the page.
abstract interface class LinkOpener {
  /// Opens [link] in a new browser tab. Returns false if it couldn't.
  Future<bool> open(Uri link);
}
