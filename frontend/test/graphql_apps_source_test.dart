import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:graphql/client.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:humhive/graphql/schema.graphql.dart';
import 'package:humhive/src/graphql_apps_source.dart';
import 'package:humhive/src/store_page.dart';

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

  /// The adapter, over a store it can't reach.
  GraphqlAppsSource unreachableSource() => GraphqlAppsSource(
    storeClient(
      httpClient: MockClient((request) async {
        throw http.ClientException('connection refused', request.url);
      }),
    ),
  );

  /// The one request the store got, checked to be a POST to /graphql on
  /// the page's own origin with the custom header, as its JSON body, with
  /// the query's whitespace collapsed to single spaces.
  Map<String, Object?> sentToTheStore() {
    final request = requests.single;
    expect(request.method, 'POST');
    expect(request.url.path, '/graphql');
    expect(request.url.hasAuthority, isFalse);
    expect(request.headers['X-Humhive'], '1');
    final sent = jsonDecode(request.body) as Map<String, Object?>;
    return {
      ...sent,
      'query': (sent['query'] as String).replaceAll(RegExp(r'\s+'), ' '),
    };
  }

  test('sends the apps query to /graphql with the custom header', () async {
    final source = sourceAnswering({
      'data': {
        '__typename': 'Query',
        'me': {
          '__typename': 'Me',
          'login': 'sam@example.com',
          'name': 'Sam',
          'admin': false,
        },
        'apps': [
          {
            '__typename': 'App',
            'slug': 'todo',
            'name': 'Todo',
            'link': 'https://humhive.tail-test.ts.net:8400/',
            'owner': {
              '__typename': 'Person',
              'login': 'sam@example.com',
              'name': 'Sam',
            },
            'sharing': 'JUST_ME',
          },
          {
            '__typename': 'App',
            'slug': 'budget',
            'name': 'Budget',
            'link': 'https://humhive.tail-test.ts.net:8401/',
            'owner': null,
            'sharing': 'FAMILY',
          },
        ],
        'tailnet': {
          '__typename': 'Tailnet',
          'loginLink': null,
          'domain': null,
          'turnOnHTTPS': {
            '__typename': 'TurnOnHTTPS',
            'link': 'https://login.tailscale.com/admin/dns',
            'oneClick': false,
          },
        },
      },
    });

    final store = await source.apps();
    final apps = store.apps;

    expect(store.me.login, 'sam@example.com');
    expect(store.me.name, 'Sam');
    expect(store.me.admin, isFalse);
    expect(apps.map((a) => a.slug), ['todo', 'budget']);
    expect(apps.first.name, 'Todo');
    expect(apps.first.link, 'https://humhive.tail-test.ts.net:8400/');
    expect(apps.first.owner?.name, 'Sam');
    expect(apps.first.sharing, Enum$Sharing.JUST_ME);
    expect(apps.last.owner, isNull);
    expect(apps.last.sharing, Enum$Sharing.FAMILY);
    expect(store.tailnet.loginLink, isNull);
    expect(store.tailnet.domain, isNull);
    expect(
      store.tailnet.turnOnHTTPS?.link,
      'https://login.tailscale.com/admin/dns',
    );
    expect(store.tailnet.turnOnHTTPS?.oneClick, isFalse);

    expect(
      sentToTheStore()['query'],
      contains(
        'query Apps { me { login name admin __typename } '
        'apps { slug name link owner { login name __typename } sharing '
        '__typename } '
        'tailnet { loginLink domain turnOnHTTPS { link oneClick __typename } '
        '__typename } __typename }',
      ),
    );
  });

  test('asks the store again on every call', () async {
    final source = sourceAnswering({
      'data': {
        '__typename': 'Query',
        'me': {
          '__typename': 'Me',
          'login': 'sam@example.com',
          'name': 'Sam',
          'admin': false,
        },
        'apps': <Object>[],
        'tailnet': {
          '__typename': 'Tailnet',
          'loginLink': null,
          'domain': 'humhive.tail-test.ts.net',
          'turnOnHTTPS': null,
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

  test('throws when the store is unreachable, for the query and the '
      'mutation', () async {
    final source = unreachableSource();
    final unreachable = throwsA(
      isA<OperationException>().having(
        (e) => e.linkException,
        'linkException',
        isA<ServerException>(),
      ),
    );

    await expectLater(source.apps(), unreachable);
    await expectLater(source.share('todo', Enum$Sharing.FAMILY), unreachable);
  });

  test('throws when the store answers with no data', () async {
    final source = sourceAnswering({'data': null});

    await expectLater(source.apps(), throwsA(isA<OperationException>()));
  });

  group('share', () {
    test('sends the shareApp mutation with the slug and sharing', () async {
      final source = sourceAnswering({
        'data': {
          '__typename': 'Mutation',
          'shareApp': {
            '__typename': 'App',
            'slug': 'todo',
            'sharing': 'FAMILY',
          },
        },
      });

      await source.share('todo', Enum$Sharing.FAMILY);

      final sent = sentToTheStore();
      expect(
        sent['query'],
        contains(
          r'mutation ShareApp($slug: String!, $sharing: Sharing!) '
          r'{ shareApp(slug: $slug, with: $sharing) { slug sharing __typename } '
          '__typename }',
        ),
      );
      expect(sent['variables'], {'slug': 'todo', 'sharing': 'FAMILY'});
    });

    test("throws the store's refusal, with its reason", () async {
      final source = sourceAnswering({
        'data': null,
        'errors': [
          {
            'message': "that app isn't yours; only its owner or the admin can change it",
          },
        ],
      });

      await expectLater(
        source.share('todo', Enum$Sharing.JUST_ME),
        throwsA(
          isA<StoreRefusal>().having(
            (e) => e.toString(),
            'message',
            "that app isn't yours; only its owner or the admin can change it",
          ),
        ),
      );
    });
  });

  group('letting someone in', () {
    /// How it's going, as the store's JSON gives it: waiting, with HTTPS
    /// off, or, once [joined] names someone, joined on a family phone.
    Map<String, Object?> letting({String? joined}) => {
      '__typename': 'LetSomeoneIn',
      'usersPage': 'https://login.tailscale.com/admin/users',
      'machinesPage': 'https://login.tailscale.com/admin/machines',
      'turnOnHTTPS': {
        '__typename': 'TurnOnHTTPS',
        'link': 'https://login.tailscale.com/f/serve?node=n1',
        'oneClick': true,
      },
      'started': true,
      'joined': joined == null
          ? null
          : {
              '__typename': 'Device',
              'name': 'Family phone',
              'owner': {
                '__typename': 'Person',
                'login': 'sam@example.com',
                'name': joined,
              },
            },
      'storePage': 'https://humhive.tail-test.ts.net/',
    };

    const fields =
        'fragment LettingIn on LetSomeoneIn { usersPage machinesPage '
        'turnOnHTTPS { link oneClick __typename } started '
        'joined { name owner { login name __typename } __typename } '
        'storePage __typename }';

    test('sends the startLettingSomeoneIn mutation', () async {
      final source = sourceAnswering({
        'data': {'__typename': 'Mutation', 'startLettingSomeoneIn': letting()},
      });

      final started = await source.startLettingSomeoneIn();

      expect(started.usersPage, 'https://login.tailscale.com/admin/users');
      expect(
        started.machinesPage,
        'https://login.tailscale.com/admin/machines',
      );
      expect(
        started.turnOnHTTPS?.link,
        'https://login.tailscale.com/f/serve?node=n1',
      );
      expect(started.turnOnHTTPS?.oneClick, isTrue);
      expect(started.started, isTrue);
      expect(started.joined, isNull);
      expect(started.storePage, 'https://humhive.tail-test.ts.net/');
      final query = sentToTheStore()['query'];
      expect(
        query,
        contains(
          'mutation StartLettingSomeoneIn { startLettingSomeoneIn '
          '{ ...LettingIn __typename } __typename }',
        ),
      );
      expect(query, contains(fields));
    });

    test('sends the letSomeoneIn query, every time', () async {
      final source = sourceAnswering({
        'data': {'__typename': 'Query', 'letSomeoneIn': letting(joined: 'Sam')},
      });

      final joined = await source.letSomeoneIn();
      await source.letSomeoneIn();

      expect(joined.joined?.owner.name, 'Sam');
      expect(joined.joined?.name, 'Family phone');
      expect(joined.storePage, 'https://humhive.tail-test.ts.net/');
      expect(requests, hasLength(2));
      requests.removeLast();
      final query = sentToTheStore()['query'];
      expect(
        query,
        contains(
          'query LetSomeoneIn { letSomeoneIn { ...LettingIn __typename } '
          '__typename }',
        ),
      );
      expect(query, contains(fields));
    });

    test("throws the store's refusal, with its reason", () async {
      final source = sourceAnswering({
        'data': null,
        'errors': [
          {'message': 'only the admin can let someone in'},
        ],
      });
      final refused = throwsA(
        isA<StoreRefusal>().having(
          (e) => e.message,
          'message',
          'only the admin can let someone in',
        ),
      );

      await expectLater(source.startLettingSomeoneIn(), refused);
      await expectLater(source.letSomeoneIn(), refused);
    });

    test('throws when the store is unreachable', () async {
      final source = unreachableSource();
      final unreachable = throwsA(isA<OperationException>());

      await expectLater(source.startLettingSomeoneIn(), unreachable);
      await expectLater(source.letSomeoneIn(), unreachable);
    });
  });
}
