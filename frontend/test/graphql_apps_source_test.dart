import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:graphql/client.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:humhive/src/graphql_apps_source.dart';

void main() {
  late List<http.Request> requests;

  /// The adapter, over a store that answers every request with [body] and
  /// [status].
  GraphqlAppsSource sourceAnswering(
    Map<String, Object?> body, {
    int status = 200,
  }) {
    requests = [];
    final store = MockClient((request) async {
      requests.add(request);
      return http.Response(
        jsonEncode(body),
        status,
        headers: {'content-type': 'application/json'},
      );
    });
    return GraphqlAppsSource(storeClient(httpClient: store));
  }

  test('sends the apps query to /graphql with the custom header', () async {
    final source = sourceAnswering({
      'data': {
        '__typename': 'Query',
        'me': {'__typename': 'Me', 'login': 'sam@example.com', 'name': 'Sam'},
        'apps': [
          {
            '__typename': 'App',
            'slug': 'todo',
            'name': 'Todo',
            'link': 'https://humhive.tail-test.ts.net/apps/todo/',
          },
          {
            '__typename': 'App',
            'slug': 'budget',
            'name': 'Budget',
            'link': 'https://humhive.tail-test.ts.net/apps/budget/',
          },
        ],
        'tailnet': {
          '__typename': 'Tailnet',
          'loginLink': 'https://login.tailscale.com/a/abc123',
          'domain': null,
        },
      },
    });

    final store = await source.apps();
    final apps = store.apps;

    expect(store.me.login, 'sam@example.com');
    expect(store.me.name, 'Sam');
    expect(apps.map((a) => a.slug), ['todo', 'budget']);
    expect(apps.first.name, 'Todo');
    expect(apps.first.link, 'https://humhive.tail-test.ts.net/apps/todo/');
    expect(store.tailnet.loginLink, 'https://login.tailscale.com/a/abc123');
    expect(store.tailnet.domain, isNull);

    final request = requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/graphql');
    expect(request.url.hasAuthority, isFalse);
    expect(request.headers['X-Humhive'], '1');
    final sent = jsonDecode(request.body) as Map<String, Object?>;
    expect(
      (sent['query'] as String).replaceAll(RegExp(r'\s+'), ' '),
      contains(
        'query Apps { me { login name __typename } '
        'apps { slug name link __typename } '
        'tailnet { loginLink domain __typename } __typename }',
      ),
    );
  });

  test('asks the store again on every call', () async {
    final source = sourceAnswering({
      'data': {
        '__typename': 'Query',
        'me': {'__typename': 'Me', 'login': 'sam@example.com', 'name': 'Sam'},
        'apps': <Object>[],
        'tailnet': {
          '__typename': 'Tailnet',
          'loginLink': null,
          'domain': 'humhive.tail-test.ts.net',
        },
      },
    });

    expect((await source.apps()).apps, isEmpty);
    expect((await source.apps()).apps, isEmpty);
    expect(requests, hasLength(2));
  });

  test('throws the GraphQL errors the store returns', () async {
    final source = sourceAnswering({
      'errors': [
        {'message': 'missing X-Humhive header'},
      ],
    });

    await expectLater(
      source.apps(),
      throwsA(
        isA<OperationException>().having(
          (e) => e.graphqlErrors.single.message,
          'message',
          'missing X-Humhive header',
        ),
      ),
    );
  });

  test('throws when the store is unreachable', () async {
    requests = [];
    final store = MockClient((request) async {
      throw http.ClientException('connection refused', request.url);
    });
    final source = GraphqlAppsSource(storeClient(httpClient: store));

    await expectLater(
      source.apps(),
      throwsA(
        isA<OperationException>().having(
          (e) => e.linkException,
          'linkException',
          isA<ServerException>(),
        ),
      ),
    );
  });

  test('throws when the store answers with no data', () async {
    final source = sourceAnswering({'data': null});

    await expectLater(source.apps(), throwsA(isA<OperationException>()));
  });
}
