// Fakes for the store page's port (lib/src/store_page.dart) and for
// url_launcher's platform side, which its links open through.

import 'dart:async';

import 'package:humhive/graphql/apps.graphql.dart';
import 'package:humhive/src/store_page.dart';
import 'package:plugin_platform_interface/plugin_platform_interface.dart';
import 'package:url_launcher_platform_interface/link.dart';
import 'package:url_launcher_platform_interface/url_launcher_platform_interface.dart';

/// An app as the `apps` query returns it.
Query$Apps$apps app(String slug, String name) => Query$Apps$apps(
  slug: slug,
  name: name,
  link: 'https://humhive.tail-test.ts.net/apps/$slug/',
);

/// An [AppsSource] that answers each call with the next completer's future,
/// so a test decides when and how each load finishes.
class FakeAppsSource implements AppsSource {
  final calls = <Completer<List<Query$Apps$apps>>>[];

  @override
  Future<List<Query$Apps$apps>> apps() {
    final call = Completer<List<Query$Apps$apps>>();
    calls.add(call);
    return call.future;
  }
}

/// Stands in for url_launcher's platform side (on the web, url_launcher_web),
/// recording each launch. Its [linkDelegate] is null, as off the web, so a
/// link follows through [launchUrl].
class FakeUrlLauncher extends UrlLauncherPlatform
    with MockPlatformInterfaceMixin {
  final launches = <(String, LaunchOptions)>[];

  @override
  LinkDelegate? get linkDelegate => null;

  @override
  Future<bool> launchUrl(String url, LaunchOptions options) async {
    launches.add((url, options));
    return true;
  }
}
