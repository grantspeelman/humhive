import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';

import '../graphql/apps.graphql.dart';

// The page's ports: what it needs from the outside world. Each has a real
// adapter (graphql_apps_source.dart, url_launcher_link_opener.dart) and a
// fake for the widget tests (test/fakes.dart).

/// Where the store page gets the apps from.
abstract interface class AppsSource {
  /// Every app in the store, oldest first, as the `apps` query returns them.
  Future<List<Query$Apps$apps>> apps();
}

/// Opens an app's link for the person looking at the page.
abstract interface class LinkOpener {
  /// Opens [link] in a new browser tab. Returns false (or throws) if it
  /// couldn't.
  Future<bool> open(Uri link);
}

/// The one page: every app in the store with its link and a QR code of the
/// link, so a phone can open it.
class StorePage extends StatefulWidget {
  const StorePage({super.key, required this.apps, required this.links});

  final AppsSource apps;
  final LinkOpener links;

  @override
  State<StorePage> createState() => _StorePageState();
}

class _StorePageState extends State<StorePage> {
  late Future<List<Query$Apps$apps>> _apps = widget.apps.apps();

  void _retry() {
    setState(() {
      _apps = widget.apps.apps();
    });
  }

  Future<void> _open(Uri link) async {
    bool opened;
    try {
      opened = await widget.links.open(link);
    } catch (error) {
      debugPrint("Couldn't open $link: $error");
      opened = false;
    }
    if (!opened && mounted) {
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text("Couldn't open $link")));
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Humhive')),
      body: FutureBuilder<List<Query$Apps$apps>>(
        future: _apps,
        builder: (context, snapshot) {
          if (snapshot.connectionState != ConnectionState.done) {
            return const Center(
              child: CircularProgressIndicator(semanticsLabel: 'Loading apps'),
            );
          }
          if (snapshot.hasError) {
            // The details are for the browser's console, not the page.
            debugPrint("Couldn't load the apps: ${snapshot.error}");
            return _ErrorView(onRetry: _retry);
          }
          final apps = snapshot.requireData;
          if (apps.isEmpty) {
            return const Center(
              child: Padding(
                padding: EdgeInsets.all(24),
                child: Text(
                  'No apps yet. Ask Claude to build one and put it on your '
                  'phone.',
                  textAlign: TextAlign.center,
                ),
              ),
            );
          }
          return ListView(
            padding: const EdgeInsets.all(16),
            children: [
              for (final app in apps) _AppCard(app: app, onOpen: _open),
            ],
          );
        },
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
  const _AppCard({required this.app, required this.onOpen});

  final Query$Apps$apps app;
  final ValueChanged<Uri> onOpen;

  @override
  Widget build(BuildContext context) {
    final name = Text(app.name, style: Theme.of(context).textTheme.titleLarge);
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
              const Text(
                'No link yet: Humhive is waiting for the Tailscale login.',
              ),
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
              // A link, by role and name, for screen readers and Playwright.
              Semantics(
                link: true,
                linkUrl: link,
                label: 'Open ${app.name}',
                onTap: () => onOpen(link),
                excludeSemantics: true,
                child: TextButton(
                  onPressed: () => onOpen(link),
                  child: Text(text),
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
          ],
        ),
      ),
    );
  }
}
