import 'package:material_ui/material_ui.dart';

import 'store_page.dart';

/// The store page as an app, with its port.
class StoreApp extends StatelessWidget {
  const StoreApp({super.key, required this.apps});

  final AppsSource apps;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Humhive',
      theme: ThemeData(colorSchemeSeed: Colors.amber),
      home: StorePage(apps: apps),
    );
  }
}
