import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';
import 'package:url_launcher/link.dart';

import '../graphql/apps.graphql.dart';
import '../graphql/let_someone_in.graphql.dart';
import '../graphql/schema.graphql.dart';
import 'let_someone_in.dart';

// The page's port: what it needs from the outside world. It has a real
// adapter (graphql_apps_source.dart) and a fake for the widget tests
// (test/fakes.dart).

/// Where the store page gets the apps from, and shares them.
abstract interface class AppsSource {
  /// The `Apps` query's reply: who is looking at the page, the apps they can
  /// open, oldest first, and the store's node on the tailnet (its login link
  /// while it waits for the owner's Tailscale login).
  Future<Query$Apps> apps();

  /// Shares the app with [slug] with [sharing]: the family, or Just me. It
  /// throws a [StoreRefusal] when the store refuses, with the store's
  /// reason, and another error when it can't ask the store.
  Future<void> share(String slug, Enum$Sharing sharing);

  /// Starts letting someone in (or starts over), and returns how it's
  /// going. Only the admin may: the store refuses anyone else. It throws as
  /// [share] does.
  Future<Fragment$LettingIn> startLettingSomeoneIn();

  /// How letting someone in is going: asking is how the store notices
  /// someone join. It throws as [share] does.
  Future<Fragment$LettingIn> letSomeoneIn();
}

/// The store's refusal of a change, with its reason, to show as it is.
class StoreRefusal implements Exception {
  const StoreRefusal(this.message);

  /// Why the store refused, in its words, like "that app isn't yours; only
  /// its owner or the admin can change it".
  final String message;

  @override
  String toString() => message;
}

/// How often the page asks the store again while it hasn't joined the
/// tailnet, so the login banner goes and the apps' links come by themselves
/// once the owner has logged in (D39).
const joinPollInterval = Duration(seconds: 3);

/// The one page: who you're signed in as, and the apps you can open, each
/// with its link and a QR code of the link, so a phone can open it. An app
/// someone else owns shows whose it is; on each app you may change (your own,
/// or any app for the admin), a switch shares it with the family or takes it
/// back to Just me. While the store waits for the owner's Tailscale login, a
/// banner at the top gives the login link.
class StorePage extends StatefulWidget {
  const StorePage({
    super.key,
    required this.apps,
    this.pollInterval = joinPollInterval,
  });

  final AppsSource apps;

  /// How long the page waits before asking again while the store hasn't
  /// joined the tailnet.
  final Duration pollInterval;

  @override
  State<StorePage> createState() => _StorePageState();
}

class _StorePageState extends State<StorePage> {
  /// The store's latest reply, or null before the first one (or after a
  /// failure, until a retry has an answer).
  Query$Apps? _store;
  bool _failed = false;

  /// The next ask, while the store hasn't joined the tailnet.
  Timer? _poll;

  /// The slugs of the apps whose sharing is being changed, whose switches
  /// wait for the store meanwhile.
  final _sharing = <String>{};

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    // A load in between (after a change of sharing) makes a waiting ask
    // needless; this load asks again if it needs to.
    _poll?.cancel();
    final Query$Apps store;
    try {
      store = await widget.apps.apps();
    } catch (error) {
      // The details are for the browser's console, not the page.
      debugPrint("Couldn't load the apps: $error");
      if (mounted) setState(() => _failed = true);
      return;
    }
    if (!mounted) return;
    setState(() => _store = store);
    final tailnet = store.tailnet;
    // Until the store has joined (and so while it waits for the login, or
    // for HTTPS certificates), ask again, so the page changes by itself
    // after the login, or once HTTPS is on. Once it has joined, the page is
    // as the store gives it, without asking again.
    if (tailnet.domain == null ||
        tailnet.loginLink != null ||
        tailnet.turnOnHTTPS != null) {
      _poll = Timer(widget.pollInterval, _load);
    }
  }

  /// Asks the store to share [app] with [sharing], then loads the apps
  /// again to show it. A refusal or a failure is shown in a snack bar, as
  /// plain text, and the app stays as it was.
  Future<void> _share(Query$Apps$apps app, Enum$Sharing sharing) async {
    setState(() => _sharing.add(app.slug));
    String? problem;
    try {
      await widget.apps.share(app.slug, sharing);
    } on StoreRefusal catch (refusal) {
      problem = refusal.message;
    } catch (error) {
      // The details are for the browser's console, not the page.
      debugPrint("Couldn't share ${app.slug}: $error");
      problem = 'Is Humhive running?';
    }
    if (!mounted) return;
    if (problem != null) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            "Couldn't change who ${app.name} is shared with: $problem",
          ),
        ),
      );
    } else {
      await _load();
      if (!mounted) return;
    }
    setState(() => _sharing.remove(app.slug));
  }

  /// Opens the walkthrough for letting someone in, on a page of its own.
  void _letSomeoneIn() {
    final login = _store?.me.login;
    Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => LetSomeoneInPage(
          source: widget.apps,
          // No login, or an empty one, names no tailnet to pick.
          adminLogin: login == null || login.isEmpty ? null : login,
          pollInterval: widget.pollInterval,
        ),
      ),
    );
  }

  void _retry() {
    setState(() {
      _failed = false;
      _store = null;
    });
    _load();
  }

  @override
  Widget build(BuildContext context) {
    final store = _store;
    final loginLink = store?.tailnet.loginLink;
    // Only the admin turns HTTPS on (the store tells no one else).
    final https = store != null && store.me.admin
        ? store.tailnet.turnOnHTTPS
        : null;
    return Scaffold(
      appBar: AppBar(title: const Text('Humhive')),
      // One scroll view, banners and all, so nothing overflows on a small
      // screen with large text. Its padding replaces the list's own, so it
      // keeps the safe area's bottom inset.
      body: ListView(
        padding: EdgeInsets.only(
          bottom: 16 + MediaQuery.paddingOf(context).bottom,
        ),
        children: [
          if (!_failed && loginLink != null)
            _LinkBanner(
              text:
                  'Put Humhive on your tailnet, so your apps get their links:',
              label: 'Log in to Tailscale',
              link: loginLink,
            ),
          if (!_failed && https != null)
            _LinkBanner(
              text: https.oneClick
                  ? 'Turn on HTTPS in your tailnet, so your apps get their '
                        'links. Tailscale\'s page says "Start using Serve": '
                        'click "Enable HTTPS".'
                  : 'Turn on HTTPS in your tailnet, so your apps get their '
                        "links. On Tailscale's DNS page, click Enable under "
                        "HTTPS Certificates (and turn on MagicDNS if it's "
                        'off).',
              label: 'Turn on HTTPS',
              link: https.link,
            ),
          if (!_failed && store != null) _SignedInAs(me: store.me),
          // Only the admin lets people in (the store checks too), once the
          // store is on the tailnet.
          if (!_failed && store != null && store.me.admin && loginLink == null)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
              child: Align(
                alignment: Alignment.centerLeft,
                child: FilledButton.tonal(
                  onPressed: _letSomeoneIn,
                  child: const Text('Let someone in'),
                ),
              ),
            ),
          ..._body(store),
        ],
      ),
    );
  }

  /// The page's items under the header: the apps, or why there are none.
  List<Widget> _body(Query$Apps? store) {
    if (_failed) {
      return [_ErrorView(onRetry: _retry)];
    }
    if (store == null) {
      return const [
        Padding(
          padding: EdgeInsets.all(24),
          child: Center(
            child: CircularProgressIndicator(semanticsLabel: 'Loading apps'),
          ),
        ),
      ];
    }
    final apps = store.apps;
    if (apps.isEmpty) {
      return const [
        Padding(
          padding: EdgeInsets.all(24),
          child: Text(
            'No apps yet. Ask Claude to build one and put it on your '
            'phone.',
            textAlign: TextAlign.center,
          ),
        ),
      ];
    }
    final me = store.me;
    return [
      // With the cards' own margins of 4: 20 above the first card and at
      // its sides, and 8 between cards, as before the header scrolled with
      // them.
      const SizedBox(height: 16),
      for (final app in apps)
        Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: _AppCard(
            app: app,
            // Someone else's app says whose it is.
            owner: app.owner?.login == me.login ? null : app.owner?.name,
            // The owner and the admin may change who an app is shared with
            // (the store checks too); others get no switch.
            onShare: me.admin || app.owner?.login == me.login
                ? (sharing) => _share(app, sharing)
                : null,
            busy: _sharing.contains(app.slug),
          ),
        ),
    ];
  }
}

/// Asks the owner to do something in Tailscale before the store can give
/// their apps links, with the link the store gave: log in to Tailscale,
/// while the store waits for that login to join their tailnet, or turn on
/// HTTPS certificates, while the store waits for those.
class _LinkBanner extends StatelessWidget {
  const _LinkBanner({
    required this.text,
    required this.label,
    required this.link,
  });

  final String text;
  final String label;
  final String link;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final uri = Uri.tryParse(link);
    // The text and the link are nodes of their own, for screen readers
    // (and Playwright), rather than one list item's merged label.
    return Semantics(
      explicitChildNodes: true,
      child: Material(
        color: colors.secondaryContainer,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
          child: Wrap(
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: 8,
            children: [
              Text(text, style: TextStyle(color: colors.onSecondaryContainer)),
              if (uri == null)
                // The store gives the link, but a malformed one must not break
                // the page: it is shown as plain text, without a tap action.
                Text(link)
              else
                // Opens Tailscale in a new tab, as an app's link does (D34).
                Link(
                  uri: uri,
                  target: LinkTarget.blank,
                  builder: (context, followLink) => Semantics(
                    link: true,
                    linkUrl: uri,
                    label: label,
                    onTap: followLink,
                    excludeSemantics: true,
                    child: FilledButton(
                      onPressed: followLink,
                      child: Text(label),
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Who the store says is looking at the page: their Tailscale name, or,
/// with no login (on the store's laptop before it has joined the tailnet),
/// that they're the laptop's owner. Nobody has signed in then, so the page
/// doesn't say they have.
class _SignedInAs extends StatelessWidget {
  const _SignedInAs({required this.me});

  final Query$Apps$me me;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 0),
      child: Text(
        me.login == null
            ? "You're the laptop's owner"
            : 'Signed in as ${me.name}',
        // A very long name mustn't squeeze the apps off the page.
        maxLines: 2,
        overflow: TextOverflow.ellipsis,
        style: Theme.of(context).textTheme.bodyMedium,
      ),
    );
  }
}

class _ErrorView extends StatelessWidget {
  const _ErrorView({required this.onRetry});

  final VoidCallback onRetry;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const Text(
              "Couldn't load the apps. Is Humhive running?",
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 16),
            FilledButton(onPressed: onRetry, child: const Text('Try again')),
          ],
        ),
      ),
    );
  }
}

class _AppCard extends StatelessWidget {
  const _AppCard({
    required this.app,
    required this.owner,
    required this.onShare,
    required this.busy,
  });

  final Query$Apps$apps app;

  /// The name of the app's owner, to show beside its name, or null for an
  /// app of the viewer's own (or one with no owner yet).
  final String? owner;

  /// Shares the app, or null when the viewer may not change its sharing.
  final ValueChanged<Enum$Sharing>? onShare;

  /// Whether a change of its sharing is waiting for the store.
  final bool busy;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context).textTheme;
    // Names are plain text: whatever a name holds, markup included, shows
    // as it is.
    final name = Text.rich(
      TextSpan(
        text: app.name,
        children: [
          if (owner != null)
            TextSpan(text: ', by $owner', style: theme.bodyLarge),
        ],
      ),
      style: theme.titleLarge,
    );
    final share = onShare;
    final family = app.sharing == Enum$Sharing.FAMILY;
    final sharing = share == null
        ? null
        : SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('Share with the family'),
            subtitle: Text(
              family
                  ? 'Family: everyone on the tailnet can open it.'
                  : 'Just me: only its owner and the admin can open it.',
            ),
            value: family,
            onChanged: busy
                ? null
                : (on) =>
                      share(on ? Enum$Sharing.FAMILY : Enum$Sharing.JUST_ME),
          );
    final text = app.link;
    // No link until the store has joined the person's tailnet.
    if (text == null) {
      return Card(
        semanticContainer: false,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              name,
              const Text("No link yet: Humhive hasn't joined your tailnet."),
              ?sharing,
            ],
          ),
        ),
      );
    }
    // The store builds the links, but a malformed one must not break the
    // page: it is shown as plain text, without a tap action.
    final link = Uri.tryParse(text);
    return Card(
      // Keep the name, link and QR code separate nodes for screen readers
      // (and Playwright); a semantic container would merge them into one.
      semanticContainer: false,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            name,
            if (link == null)
              Text(text)
            else
              // Opens the app in a new tab and leaves this one on the store.
              // On the web the link's semantics node is an <a href> (its link
              // role, for screen readers and Playwright, needs the href),
              // which the browser would also follow in this tab. Link tags
              // that <a>, so url_launcher_web catches the click and cancels
              // the browser's navigation; followLink then opens the app in a
              // new tab. LinkTarget.blank is the fallback for when the
              // browser follows the <a> itself.
              Link(
                uri: link,
                target: LinkTarget.blank,
                builder: (context, followLink) => Semantics(
                  link: true,
                  linkUrl: link,
                  label: 'Open ${app.name}',
                  onTap: followLink,
                  excludeSemantics: true,
                  child: TextButton(onPressed: followLink, child: Text(text)),
                ),
              ),
            QrImageView(
              // qr_flutter keeps the encoded data private, so the widget is
              // keyed by it for the tests to check.
              key: ValueKey(text),
              data: text,
              size: 160,
              // Dark modules on white, so a phone can read it in any theme.
              backgroundColor: Colors.white,
              semanticsLabel: 'QR code for ${app.name}',
            ),
            ?sharing,
          ],
        ),
      ),
    );
  }
}
