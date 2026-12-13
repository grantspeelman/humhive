import 'package:flutter_test/flutter_test.dart';
import 'package:humhive/main.dart' as app;
import 'package:humhive/src/graphql_apps_source.dart';
import 'package:humhive/src/store_page.dart';
import 'package:humhive/src/url_launcher_link_opener.dart';

void main() {
  testWidgets('main starts the store page with the real adapters', (
    tester,
  ) async {
    app.main();
    await tester.pump();

    final page = tester.widget<StorePage>(find.byType(StorePage));
    expect(page.apps, isA<GraphqlAppsSource>());
    expect(page.links, isA<UrlLauncherLinkOpener>());
  });
}
