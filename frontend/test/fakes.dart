// Fakes for the store page's port (lib/src/store_page.dart) and for
// url_launcher's platform side, which its links open through.

import 'dart:async';

import 'package:humhive/graphql/apps.graphql.dart';
import 'package:humhive/graphql/let_someone_in.graphql.dart';
import 'package:humhive/graphql/schema.graphql.dart';
import 'package:humhive/src/store_page.dart';
import 'package:plugin_platform_interface/plugin_platform_interface.dart';
import 'package:url_launcher_platform_interface/link.dart';
import 'package:url_launcher_platform_interface/url_launcher_platform_interface.dart';

/// The port each test app's link has: every app is at the root of a port
/// of its own on the store's name.
const _ports = {'todo': 8400, 'budget': 8401, 'chores': 8402, 'bad': 8403};

/// An app as the `apps` query returns it: Gman's by default, and Just me
/// unless [sharing] says otherwise, at the root of its own port, like
/// https://humhive.tail-test.ts.net:8400/. `copyWith(link: ...)` gives it
/// another link, or none.
Query$Apps$apps app(
  String slug,
  String name, {
  Query$Apps$apps$owner? owner,
  Enum$Sharing sharing = Enum$Sharing.JUST_ME,
}) => Query$Apps$apps(
  slug: slug,
  name: name,
  link: 'https://humhive.tail-test.ts.net:${_ports[slug]}/',
  owner: owner ?? ownedBy('Gman'),
  sharing: sharing,
);

/// An app's owner, as the `apps` query returns them: [name], with a login
/// made from the name unless [login] is given.
Query$Apps$apps$owner ownedBy(String name, {String? login}) =>
    Query$Apps$apps$owner(
      login: login ?? '${name.toLowerCase()}@example.com',
      name: name,
    );

/// The store's node on the tailnet, as the `Apps` query returns it: joined
/// by default, or waiting for the owner to log in with [loginLink], or for
/// HTTPS certificates to be turned on at [httpsLink] (Tailscale's one-click
/// page unless [oneClick] is false).
Query$Apps$tailnet tailnet({
  String? loginLink,
  String? domain = 'humhive.tail-test.ts.net',
  String? httpsLink,
  bool oneClick = true,
}) => Query$Apps$tailnet(
  loginLink: loginLink,
  domain: domain,
  turnOnHTTPS: httpsLink == null
      ? null
      : Query$Apps$tailnet$turnOnHTTPS(link: httpsLink, oneClick: oneClick),
);

/// A login link, as the real store gives one while it waits for the login.
const loginLink = 'https://login.tailscale.com/a/abc123';

/// Who is looking at the page, as the `Apps` query returns them: [name]
/// signed in to Tailscale as [login] (a login made from the name by
/// default), the admin if [admin] says so.
Query$Apps$me signedIn(String name, {String? login, bool admin = false}) =>
    Query$Apps$me(
      login: login ?? '${name.toLowerCase()}@example.com',
      name: name,
      admin: admin,
    );

/// Whoever is on the store's laptop before the store has joined the tailnet:
/// the admin, with no login yet, and the store's name for them.
final laptopOwner = Query$Apps$me(
  login: null,
  name: "the laptop's owner",
  admin: true,
);

/// The store's reply to the `Apps` query: [apps], on a store that has joined
/// the tailnet unless [on] says otherwise, looked at by [me] (Gman, not the
/// admin, by default).
Query$Apps store(
  List<Query$Apps$apps> apps, {
  Query$Apps$tailnet? on,
  Query$Apps$me? me,
}) => Query$Apps(
  me: me ?? signedIn('Gman'),
  apps: apps,
  tailnet: on ?? tailnet(),
);

/// A store still waiting for the owner's Tailscale login: no domain yet.
final waitingForLogin = tailnet(loginLink: loginLink, domain: null);

/// An [AppsSource] that answers each call with the next completer's future,
/// so a test decides when and how each load and each share finishes.
class FakeAppsSource implements AppsSource {
  final calls = <Completer<Query$Apps>>[];

  /// Each share asked for: the app's slug, the sharing, and its answer.
  final shares = <(String, Enum$Sharing, Completer<void>)>[];

  @override
  Future<Query$Apps> apps() {
    final call = Completer<Query$Apps>();
    calls.add(call);
    return call.future;
  }

  @override
  Future<void> share(String slug, Enum$Sharing sharing) {
    final call = Completer<void>();
    shares.add((slug, sharing, call));
    return call.future;
  }

  /// Each start of letting someone in, with its answer.
  final starts = <Completer<Fragment$LettingIn>>[];

  /// Each ask of how it's going, with its answer.
  final asks = <Completer<Fragment$LettingIn>>[];

  @override
  Future<Fragment$LettingIn> startLettingSomeoneIn() {
    final call = Completer<Fragment$LettingIn>();
    starts.add(call);
    return call.future;
  }

  @override
  Future<Fragment$LettingIn> letSomeoneIn() {
    final call = Completer<Fragment$LettingIn>();
    asks.add(call);
    return call.future;
  }
}

/// Tailscale's Users page, as the store gives it.
const usersPage = 'https://login.tailscale.com/admin/users';

/// The link to turn on HTTPS, as the store gives it when HTTPS is off and
/// Tailscale gives its one-click page.
const httpsLink = 'https://login.tailscale.com/f/serve?node=nHumhive';

/// The admin console's DNS page, which the store gives to turn on HTTPS
/// when Tailscale gives no one-click page.
const dnsPage = 'https://login.tailscale.com/admin/dns';

/// Tailscale's Machines page, as the store gives it.
const machinesPage = 'https://login.tailscale.com/admin/machines';

/// The store page's address, for the QR code once someone has joined.
const storePageAddress = 'https://humhive.tail-test.ts.net/';

/// How letting someone in is going, as the store says: started and waiting
/// by default, with HTTPS on and the store page's address; with
/// [httpsLink] (Tailscale's one-click page unless [oneClick] is false)
/// while HTTPS is off; and, once [joined] names someone, their phone
/// ([device]). [started] false is a store that hasn't started (or forgot,
/// restarting).
Fragment$LettingIn lettingIn({
  String users = usersPage,
  String? httpsLink,
  bool oneClick = true,
  bool started = true,
  String? joined,
  String device = 'Family phone',
  String? storePage = storePageAddress,
}) => Fragment$LettingIn(
  usersPage: users,
  machinesPage: machinesPage,
  turnOnHTTPS: httpsLink == null
      ? null
      : Fragment$LettingIn$turnOnHTTPS(link: httpsLink, oneClick: oneClick),
  started: started,
  joined: joined == null
      ? null
      : Fragment$LettingIn$joined(
          name: device,
          owner: Fragment$LettingIn$joined$owner(
            login: 'sam@example.com',
            name: joined,
          ),
        ),
  storePage: storePage,
);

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

/// A new [FakeUrlLauncher], installed as url_launcher's platform side.
FakeUrlLauncher installFakeUrlLauncher() {
  final launcher = FakeUrlLauncher();
  UrlLauncherPlatform.instance = launcher;
  return launcher;
}
