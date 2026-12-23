import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:humhive/graphql/let_someone_in.graphql.dart';
import 'package:humhive/src/app.dart';
import 'package:humhive/src/let_someone_in.dart';
import 'package:humhive/src/store_page.dart';
import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';
import 'package:url_launcher/link.dart';

import 'fakes.dart';

void main() {
  late FakeAppsSource source;
  late FakeUrlLauncher launcher;

  setUp(() {
    source = FakeAppsSource();
    launcher = installFakeUrlLauncher();
  });

  /// The links url_launcher was asked to open.
  List<String> launched() => [for (final (url, _) in launcher.launches) url];

  /// Shows the store page, with no apps, to Gman, the admin if [admin].
  Future<void> showStorePage(WidgetTester tester, {required bool admin}) async {
    await tester.pumpWidget(StoreApp(apps: source));
    source.calls.single.complete(store([], me: signedIn('Gman', admin: admin)));
    await tester.pumpAndSettle();
  }

  /// Opens the walkthrough from the store page, as the admin, and answers
  /// its start with [letting] (by default, waiting with HTTPS on).
  Future<void> openWalkthrough(
    WidgetTester tester, {
    Fragment$LettingIn? letting,
  }) async {
    await showStorePage(tester, admin: true);
    await tester.tap(find.text('Let someone in'));
    await tester.pump();
    source.starts.single.complete(letting ?? lettingIn());
    await tester.pumpAndSettle();
  }

  /// Goes from the invite step to the waiting step.
  Future<void> goToWaiting(WidgetTester tester) async {
    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Next'));
    await tester.pump();
  }

  /// The link button labelled [label], checked to open [uri] in a new tab.
  void expectLink(WidgetTester tester, String label, String uri) {
    final node = tester.getSemantics(find.bySemanticsLabel(label));
    expect(node, isSemantics(label: label, isLink: true, hasTapAction: true));
    expect(node.getSemanticsData().linkUrl, Uri.parse(uri));
    final link = tester.widget<Link>(
      find.ancestor(of: find.text(label), matching: find.byType(Link)),
    );
    expect(link.target, LinkTarget.blank);
  }

  testWidgets('only the admin gets the "Let someone in" button', (
    tester,
  ) async {
    await showStorePage(tester, admin: false);

    expect(find.text('Let someone in'), findsNothing);
  });

  testWidgets('starts letting someone in when the admin opens it', (
    tester,
  ) async {
    await showStorePage(tester, admin: true);

    await tester.tap(find.text('Let someone in'));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 500));

    expect(source.starts, hasLength(1));
    expect(find.bySemanticsLabel('Starting'), findsOneWidget);
  });

  testWidgets('with HTTPS off, offers one click to turn it on first', (
    tester,
  ) async {
    await openWalkthrough(tester, letting: lettingIn(httpsLink: httpsLink));

    expect(find.text('First, turn on HTTPS'), findsOneWidget);
    expect(find.textContaining('"Start using Serve"'), findsOneWidget);
    expect(find.textContaining('"Enable HTTPS"'), findsOneWidget);
    expectLink(tester, 'Turn on HTTPS', httpsLink);
    await tester.tap(find.widgetWithText(FilledButton, 'Turn on HTTPS'));
    await tester.pumpAndSettle();
    expect(launched(), [httpsLink]);

    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();

    expect(find.text('Invite them'), findsOneWidget);
  });

  testWidgets('with HTTPS on, starts at inviting them on the Users page', (
    tester,
  ) async {
    await openWalkthrough(tester);

    expect(find.textContaining('HTTPS'), findsNothing);
    expect(find.text('Invite them'), findsOneWidget);
    expectLink(tester, "Open Tailscale's Users page", usersPage);
    expect(find.text('1. Click "Invite users".'), findsOneWidget);
    expect(find.text('2. Leave the role as Member.'), findsOneWidget);
    expect(
      find.text(
        '3. Click "Copy invite link", and send the link to them yourself.',
      ),
      findsOneWidget,
    );
    await tester.tap(find.text("Open Tailscale's Users page"));
    await tester.pumpAndSettle();
    expect(launched(), [usersPage]);
  });

  testWidgets('shows what they do on their phone, and which tailnet to pick', (
    tester,
  ) async {
    await openWalkthrough(tester);

    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();

    expect(find.text('What they do'), findsOneWidget);
    expect(find.textContaining('install Tailscale'), findsOneWidget);
    expect(find.textContaining('they pick yours'), findsOneWidget);
    expect(find.textContaining('"Add another account"'), findsOneWidget);
    expect(
      find.textContaining("approve them on Tailscale's Users page"),
      findsOneWidget,
    );
    expect(source.asks, isEmpty);
  });

  testWidgets('waits for them to join, asking every few seconds', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    expect(source.asks, hasLength(1));
    source.asks.last.complete(lettingIn());
    await tester.pump();
    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    expect(find.textContaining('Approve them on'), findsOneWidget);
    expectLink(tester, "Open Tailscale's Users page", usersPage);
    expect(find.textContaining('expire after 30 days'), findsOneWidget);

    await tester.pump(joinPollInterval);
    expect(source.asks, hasLength(2));
  });

  testWidgets('says when it can\'t ask, and asks again', (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.completeError(Exception('offline'));
    await tester.pump();
    expect(find.text("Couldn't ask Humhive. Is it running?"), findsOneWidget);

    await tester.pump(joinPollInterval);
    source.asks.last.complete(lettingIn());
    await tester.pump();
    expect(find.text("Couldn't ask Humhive. Is it running?"), findsNothing);
    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
  });

  testWidgets('starts over from the waiting step, back at the invite', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);
    source.asks.last.complete(lettingIn());
    await tester.pump();
    // An ask that's still out when it starts over.
    await tester.pump(joinPollInterval);
    expect(source.asks, hasLength(2));

    await tester.tap(find.text('Start over'));
    await tester.pump();
    expect(source.starts, hasLength(2));
    // Its answer is from before the start over: no news.
    source.asks.last.complete(lettingIn(joined: 'Alex'));
    await tester.pump();
    source.starts.last.complete(lettingIn());
    await tester.pumpAndSettle();

    expect(find.text('Invite them'), findsOneWidget);
    expect(find.textContaining('has joined'), findsNothing);
    await tester.pump(joinPollInterval * 3);
    expect(source.asks, hasLength(2), reason: 'no asks until it waits again');
  });

  testWidgets('says who joined, as plain text, with the store page QR code', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(lettingIn(joined: '<b>Sam</b>'));
    await tester.pumpAndSettle();

    expect(find.text('<b>Sam</b> has joined on Pixel 10a'), findsOneWidget);
    expect(find.bySemanticsLabel('QR code for the store page'), findsOneWidget);
    expect(
      tester.widget<QrImageView>(find.byType(QrImageView)).key,
      const ValueKey(storePageAddress),
    );
    expect(find.text(storePageAddress), findsOneWidget);
    expect(find.textContaining('only notices someone join'), findsOneWidget);
    expect(find.textContaining('Not who you expected?'), findsOneWidget);
    expectLink(tester, "Open Tailscale's Users page", usersPage);
    // Someone has joined: it stops asking.
    await tester.pump(joinPollInterval * 3);
    expect(source.asks, hasLength(1));

    await tester.ensureVisible(find.text('Done'));
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    expect(find.byType(LetSomeoneInPage), findsNothing);
    expect(find.textContaining('No apps yet'), findsOneWidget);
  });

  testWidgets('says there is no store page address before the store joins', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(lettingIn(joined: 'Sam', storePage: null));
    await tester.pumpAndSettle();

    expect(find.text('Sam has joined on Pixel 10a'), findsOneWidget);
    expect(find.byType(QrImageView), findsNothing);
    expect(find.textContaining("Humhive hasn't joined"), findsOneWidget);
  });

  testWidgets('stops asking once the page is closed', (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    await tester.pageBack();
    await tester.pumpAndSettle();
    source.asks.last.complete(lettingIn(joined: 'Sam'));
    await tester.pump(joinPollInterval * 3);

    expect(source.asks, hasLength(1));
    expect(find.byType(LetSomeoneInPage), findsNothing);
  });

  testWidgets("shows the store's refusal, and tries again", (tester) async {
    await showStorePage(tester, admin: true);
    await tester.tap(find.text('Let someone in'));
    await tester.pump();

    source.starts.single.completeError(
      const StoreRefusal('only the admin can let someone in'),
    );
    await tester.pumpAndSettle();
    expect(find.text("Couldn't start"), findsOneWidget);
    expect(find.text('only the admin can let someone in'), findsOneWidget);

    await tester.tap(find.text('Try again'));
    await tester.pump();
    expect(source.starts, hasLength(2));
    source.starts.last.completeError(Exception('offline'));
    await tester.pumpAndSettle();
    expect(find.text("Couldn't ask Humhive. Is it running?"), findsOneWidget);
  });

  for (final (what, answer) in [
    ('a start', (Completer<Fragment$LettingIn> c) => c.complete(lettingIn())),
    (
      'a failed start',
      (Completer<Fragment$LettingIn> c) =>
          c.completeError(Exception('offline')),
    ),
  ]) {
    testWidgets('$what answered after the page closed changes nothing', (
      tester,
    ) async {
      await showStorePage(tester, admin: true);
      await tester.tap(find.text('Let someone in'));
      // The page opens, still starting (its spinner never settles).
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      await tester.pageBack();
      await tester.pumpAndSettle();

      answer(source.starts.single);
      await tester.pumpAndSettle();

      expect(find.byType(LetSomeoneInPage), findsNothing);
    });
  }

  testWidgets('shows a malformed link as plain text', (tester) async {
    await openWalkthrough(tester, letting: lettingIn(users: 'http://[oops/'));

    expect(find.text('http://[oops/'), findsOneWidget);
    expect(find.byType(Link), findsNothing);
  });

  testWidgets('asks at the interval it is given', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        home: LetSomeoneInPage(
          source: source,
          pollInterval: const Duration(seconds: 1),
        ),
      ),
    );
    source.starts.single.complete(lettingIn());
    await tester.pumpAndSettle();
    await goToWaiting(tester);
    source.asks.last.complete(lettingIn());
    await tester.pump();

    await tester.pump(const Duration(seconds: 1));

    expect(source.asks, hasLength(2));
  });
}
