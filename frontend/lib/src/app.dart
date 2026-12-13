import 'package:material_ui/material_ui.dart';

import 'ports.dart';
import 'store_page.dart';

/// The store page as an app, with its ports.
class StoreApp extends StatelessWidget {
  const StoreApp({super.key, required this.apps, required this.links});

  final AppsSource apps;
  final LinkOpener links;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Humhive',
      theme: ThemeData(colorSchemeSeed: Colors.amber),
      home: StorePage(apps: apps, links: links),
    );
  }
}
