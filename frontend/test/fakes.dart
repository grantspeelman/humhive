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

/// The store's node on the tailnet, as the `Apps` query returns it: joined
/// by default, or waiting for the owner to log in with [loginLink].
Query$Apps$tailnet tailnet({
  String? loginLink,
  String? domain = 'humhive.tail-test.ts.net',
}) => Query$Apps$tailnet(loginLink: loginLink, domain: domain);

/// A login link, as the real store gives one while it waits for the login.
const loginLink = 'https://login.tailscale.com/a/abc123';

/// The store's reply to the `Apps` query: [apps], on a store that has joined
/// the tailnet unless [on] says otherwise, looked at by [me] (Gman by
/// default).
Query$Apps store(
  List<Query$Apps$apps> apps, {
  Query$Apps$tailnet? on,
  String me = 'Gman',
}) => Query$Apps(
  me: Query$Apps$me(name: me),
  apps: apps,
  tailnet: on ?? tailnet(),
);

/// A store still waiting for the owner's Tailscale login: no domain yet.
final waitingForLogin = tailnet(loginLink: loginLink, domain: null);

/// An [AppsSource] that answers each call with the next completer's future,
/// so a test decides when and how each load finishes.
class FakeAppsSource implements AppsSource {
  final calls = <Completer<Query$Apps>>[];

  @override
  Future<Query$Apps> apps() {
    final call = Completer<Query$Apps>();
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
