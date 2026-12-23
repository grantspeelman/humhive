import 'package:graphql/client.dart';
import 'package:http/http.dart' as http;

import '../graphql/apps.graphql.dart';
import '../graphql/let_someone_in.graphql.dart';
import '../graphql/schema.graphql.dart';
import '../graphql/share_app.graphql.dart';
import 'store_page.dart';

/// The store's GraphQL endpoint. Relative, because the page is served from
/// the store's own origin, and that origin differs between `localhost` and
/// the tailnet name.
const storeEndpoint = '/graphql';

/// Every request to the store must carry this header, which a cross-site
/// form or a page reached through DNS rebinding can't send.
const storeHeaders = {'X-Humhive': '1'};

/// A GraphQL client for the store's API. [httpClient] is for tests.
GraphQLClient storeClient({http.Client? httpClient}) => GraphQLClient(
  link: HttpLink(
    storeEndpoint,
    defaultHeaders: storeHeaders,
    httpClient: httpClient,
  ),
  cache: GraphQLCache(),
);

/// [AppsSource] over the store's GraphQL API, with the client generated from
/// schema.graphql.
class GraphqlAppsSource implements AppsSource {
  GraphqlAppsSource(this._client);

  final GraphQLClient _client;

  @override
  Future<Query$Apps> apps() async {
    final result = await _client.query$Apps(
      // Always ask the store: the list changes whenever Claude deploys, and
      // the tailnet once the owner logs in.
      Options$Query$Apps(fetchPolicy: FetchPolicy.networkOnly),
    );
    final exception = result.exception;
    if (exception != null) {
      throw exception;
    }
    // The client reports a reply without data as an exception, above.
    return result.parsedData!;
  }

  @override
  Future<void> share(String slug, Enum$Sharing sharing) async {
    final result = await _client.mutate$ShareApp(
      Options$Mutation$ShareApp(
        variables: Variables$Mutation$ShareApp(slug: slug, sharing: sharing),
      ),
    );
    _refused(result);
  }

  @override
  Future<Fragment$LettingIn> startLettingSomeoneIn() async {
    final result = await _client.mutate$StartLettingSomeoneIn();
    _refused(result);
    // A reply without errors has its data.
    return result.parsedData!.startLettingSomeoneIn;
  }

  @override
  Future<Fragment$LettingIn> letSomeoneIn() async {
    final result = await _client.query$LetSomeoneIn(
      // Always ask the store: that's how it notices someone join.
      Options$Query$LetSomeoneIn(fetchPolicy: FetchPolicy.networkOnly),
    );
    _refused(result);
    return result.parsedData!.letSomeoneIn;
  }
}

/// Throws a [StoreRefusal] when the store said no to [result], with its
/// reason, which the page shows as it is. Anything else that went wrong (it
/// couldn't be reached, say) is thrown as it came.
void _refused(QueryResult<Object?> result) {
  final exception = result.exception;
  if (exception == null) return;
  final errors = exception.graphqlErrors;
  if (errors.isNotEmpty) {
    throw StoreRefusal(errors.map((e) => e.message).join('; '));
  }
  throw exception;
}
