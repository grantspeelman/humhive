import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';

import '../graphql/apps.graphql.dart';
import 'ports.dart';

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

  Future<void> _open(Query$Apps$apps app) async {
    final opened = await widget.links.open(Uri.parse(app.link));
    if (!opened && mounted) {
      ScaffoldMessenger.of(context)
          .showSnackBar(SnackBar(content: Text("Couldn't open ${app.link}")));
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
              for (final app in apps)
                _AppCard(app: app, onOpen: () => _open(app)),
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
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    return Card(
      // Keep the name, link and QR code separate nodes for screen readers
      // (and Playwright); a semantic container would merge them into one.
      semanticContainer: false,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(app.name, style: Theme.of(context).textTheme.titleLarge),
            // A link, by role and name, for screen readers and Playwright.
            Semantics(
              link: true,
              linkUrl: Uri.parse(app.link),
              label: 'Open ${app.name}',
              onTap: onOpen,
              excludeSemantics: true,
              child: TextButton(onPressed: onOpen, child: Text(app.link)),
            ),
            QrImageView(
              // qr_flutter keeps the data private; the key lets tests check it.
              key: ValueKey('qr ${app.link}'),
              data: app.link,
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
