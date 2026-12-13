// Fakes for the store page's ports (lib/src/store_page.dart).

import 'dart:async';

import 'package:humhive/graphql/apps.graphql.dart';
import 'package:humhive/src/store_page.dart';

/// An app as the `apps` query returns it.
Query$Apps$apps app(String slug, String name) => Query$Apps$apps(
  slug: slug,
  name: name,
  link: 'https://humhive.tail-test.ts.net/apps/$slug/',
);

/// An [AppsSource] that answers each call with the next completer's future,
/// so a test decides when and how each load finishes.
class FakeAppsSource implements AppsSource {
  final calls = <Completer<List<Query$Apps$apps>>>[];

  @override
  Future<List<Query$Apps$apps>> apps() {
    final call = Completer<List<Query$Apps$apps>>();
    calls.add(call);
    return call.future;
  }
}

/// A [LinkOpener] that records the links it was asked to open, and then
/// succeeds, fails or throws.
class FakeLinkOpener implements LinkOpener {
  FakeLinkOpener({this.succeeds = true, this.throws = false});

  final bool succeeds;
  final bool throws;
  final opened = <Uri>[];

  @override
  Future<bool> open(Uri link) async {
    opened.add(link);
    if (throws) {
      throw Exception('no browser');
    }
    return succeeds;
  }
}
