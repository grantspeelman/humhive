import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:humhive/main.dart' as app;
import 'package:humhive/src/graphql_apps_source.dart';
import 'package:humhive/src/store_page.dart';
import 'package:humhive/src/url_launcher_link_opener.dart';

void main() {
  testWidgets('main starts the store page with the real adapters', (
    tester,
  ) async {
    final requests = <http.Request>[];
    // Every http.Client made inside runWithClient is this mock, so main's
    // real GraphQL client asks it rather than the network.
    http.runWithClient(
      app.main,
      () => MockClient((request) async {
        requests.add(request);
        return http.Response(
          jsonEncode({
            'data': {'__typename': 'Query', 'apps': <Object>[]},
          }),
          200,
          headers: {'content-type': 'application/json'},
        );
      }),
    );
    await tester.pump();

    final page = tester.widget<StorePage>(find.byType(StorePage));
    expect(page.apps, isA<GraphqlAppsSource>());
    expect(page.links, isA<UrlLauncherLinkOpener>());

    await tester.runAsync(() => Future<void>.delayed(Duration.zero));
    await tester.pumpAndSettle();
    expect(requests.single.headers['X-Humhive'], '1');
    expect(find.textContaining('No apps yet.'), findsOneWidget);

    // main turned the semantics tree on, so the page's elements have roles
    // and labels (for Playwright, say).
    expect(tester.binding.semanticsEnabled, isTrue);
    app.semantics.dispose();
  });
}
