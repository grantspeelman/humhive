import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:humhive/main.dart' as app;
import 'package:humhive/src/graphql_apps_source.dart';
import 'package:humhive/src/store_page.dart';

void main() {
  testWidgets('main starts the store page with the real adapter', (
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
            'data': {
              '__typename': 'Query',
              'me': {
                '__typename': 'Me',
                'login': 'gman@example.com',
                'name': 'Gman',
                'admin': true,
              },
              'apps': <Object>[],
              'tailnet': {
                '__typename': 'Tailnet',
                'loginLink': null,
                'domain': 'humhive.tail-test.ts.net',
                'turnOnHTTPS': null,
              },
            },
          }),
          200,
          headers: {'content-type': 'application/json'},
        );
      }),
    );
    await tester.pump();

    final page = tester.widget<StorePage>(find.byType(StorePage));
    expect(page.apps, isA<GraphqlAppsSource>());

    await tester.runAsync(() => Future<void>.delayed(Duration.zero));
    await tester.pumpAndSettle();
    expect(requests.single.headers['X-Humhive'], '1');
    expect(find.textContaining('No apps yet.'), findsOneWidget);
    expect(find.text('Signed in as Gman'), findsOneWidget);

    // main turned the semantics tree on, so the page's elements have roles
    // and labels (for Playwright, say).
    expect(tester.binding.semanticsEnabled, isTrue);
    app.semantics.dispose();
  });
}
