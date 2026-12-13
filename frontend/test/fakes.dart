// Fakes for the store page's ports (lib/src/ports.dart).

import 'dart:async';

import 'package:humhive/graphql/apps.graphql.dart';
import 'package:humhive/src/ports.dart';

/// An app as the `apps` query returns it.
Query$Apps$apps app(String slug, String name) => Query$Apps$apps(
  slug: slug,
  name: name,
  link: 'http://localhost:4747/apps/$slug/',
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

/// A [LinkOpener] that records the links it was asked to open.
class FakeLinkOpener implements LinkOpener {
  FakeLinkOpener({this.succeeds = true});

  final bool succeeds;
  final opened = <Uri>[];

  @override
  Future<bool> open(Uri link) async {
    opened.add(link);
    return succeeds;
  }
}
