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

  /// Shows the store page, with no apps, to Gman, the admin if [admin],
  /// signed in as [login] (gman@example.com by default).
  Future<void> showStorePage(
    WidgetTester tester, {
    required bool admin,
    String? login,
  }) async {
    await tester.pumpWidget(StoreApp(apps: source));
    source.calls.single.complete(
      store(
        [],
        me: signedIn('Gman', login: login, admin: admin),
      ),
    );
    await tester.pumpAndSettle();
  }

  /// Opens the walkthrough from the store page, as the admin, signed in as
  /// [login], and answers its first ask with [answer].
  Future<void> openAnswering(
    WidgetTester tester,
    Fragment$LettingIn answer, {
    String? login,
  }) async {
    await showStorePage(tester, admin: true, login: login);
    await tester.tap(find.text('Let someone in'));
    await tester.pump();
    source.asks.single.complete(answer);
    await tester.pump();
  }

  /// Taps "Start over", and answers the start with [letting] (by default,
  /// waiting with HTTPS on).
  Future<void> startOver(
    WidgetTester tester, {
    Fragment$LettingIn? letting,
  }) async {
    await tester.ensureVisible(find.text('Start over'));
    await tester.tap(find.text('Start over'));
    await tester.pump();
    source.starts.last.complete(letting ?? lettingIn());
    await tester.pumpAndSettle();
  }

  /// Opens the walkthrough from the store page, as the admin, and answers
  /// its first ask with a store that hasn't started, so it starts.
  Future<void> openToStart(WidgetTester tester, {String? login}) =>
      openAnswering(tester, lettingIn(started: false), login: login);

  /// Opens the walkthrough from the store page, as the admin, answers its
  /// first ask with a store that hasn't started, and its start with
  /// [letting] (by default, waiting with HTTPS on).
  Future<void> openWalkthrough(
    WidgetTester tester, {
    Fragment$LettingIn? letting,
    String? login,
  }) async {
    await openToStart(tester, login: login);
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
    expect(find.bySemanticsLabel('Starting'), findsOneWidget);
    // It asks first whether it's already waiting for someone.
    expect(source.asks, hasLength(1));
    expect(source.starts, isEmpty);
    source.asks.single.complete(lettingIn(started: false));
    await tester.pump();

    expect(source.starts, hasLength(1));
    expect(find.bySemanticsLabel('Starting'), findsOneWidget);
  });

  testWidgets('has no "Let someone in" button before the store has joined', (
    tester,
  ) async {
    await tester.pumpWidget(StoreApp(apps: source));
    source.calls.single.complete(
      store([], on: waitingForLogin, me: signedIn('Gman', admin: true)),
    );
    await tester.pump();

    expect(find.text('Let someone in'), findsNothing);
  });

  testWidgets('carries on waiting when reopened, without starting again', (
    tester,
  ) async {
    await showStorePage(tester, admin: true);
    await tester.tap(find.text('Let someone in'));
    await tester.pump();

    source.asks.single.complete(lettingIn());
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));

    expect(source.starts, isEmpty);
    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    // And asks how it's going.
    expect(source.asks, hasLength(2));
  });

  testWidgets('starts afresh when reopened after someone joined', (
    tester,
  ) async {
    await openAnswering(tester, lettingIn(joined: 'Sam'));

    expect(source.starts, hasLength(1));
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

  testWidgets("with HTTPS off and no one-click page, gives Tailscale's DNS "
      'page', (tester) async {
    await openWalkthrough(
      tester,
      letting: lettingIn(httpsLink: dnsPage, oneClick: false),
    );

    expect(find.text('First, turn on HTTPS'), findsOneWidget);
    expect(
      find.textContaining(
        "On Tailscale's DNS page, click Enable under HTTPS Certificates (and "
        "turn on MagicDNS if it's off)",
      ),
      findsOneWidget,
    );
    expect(find.textContaining('Start using Serve'), findsNothing);
    expectLink(tester, 'Turn on HTTPS', dnsPage);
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
    expect(
      find.textContaining('"Manually approve new users" is on'),
      findsOneWidget,
    );
    expectLink(
      tester,
      "Open Tailscale's User management settings",
      userApprovalPage,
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
    // The Tailscale app shows the admin's login for the admin's tailnet.
    expect(
      find.textContaining('they pick yours: the one with gman@example.com.'),
      findsOneWidget,
    );
    expect(find.textContaining('"Add another account"'), findsOneWidget);
    expect(
      find.textContaining("approve them on Tailscale's Users page"),
      findsOneWidget,
    );
    expect(source.asks, hasLength(1), reason: 'only the ask on opening');
  });

  testWidgets('waits for them to join, asking every few seconds', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    expect(find.bySemanticsLabel('Waiting for them to join'), findsOneWidget);
    expect(source.asks, hasLength(2));
    source.asks.last.complete(lettingIn());
    await tester.pump();
    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    expect(find.textContaining('Keep this page open'), findsOneWidget);
    expect(find.textContaining('Approve them on'), findsOneWidget);
    expectLink(tester, "Open Tailscale's Users page", usersPage);
    expect(
      find.text('If nothing shows, check their phone has picked your tailnet.'),
      findsOneWidget,
    );
    // A way out: their phone can open the store page anyway.
    expect(
      find.text(
        'Already approved them and nothing shows? Have them scan this:',
      ),
      findsOneWidget,
    );
    expect(
      tester.widget<QrImageView>(find.byType(QrImageView)).key,
      const ValueKey(storePageAddress),
    );
    expect(find.textContaining('expire after 30 days'), findsOneWidget);

    await tester.pump(joinPollInterval);
    expect(source.asks, hasLength(3));
  });

  testWidgets('has no store page code to scan while it has no address', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(lettingIn(storePage: null));
    await tester.pump();

    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    expect(find.textContaining('Have them scan this'), findsNothing);
    expect(find.byType(QrImageView), findsNothing);
  });

  testWidgets("says when it can't ask, and asks again", (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.completeError(Exception('offline'));
    await tester.pump();
    const problem = "Couldn't reach Humhive. Is it running?";
    expect(find.text(problem), findsOneWidget);
    final context = tester.element(find.text(problem));
    expect(
      tester.widget<Text>(find.text(problem)).style?.color,
      Theme.of(context).colorScheme.error,
    );
    expect(
      tester.getSemantics(find.text(problem)),
      isSemantics(label: problem, isLiveRegion: true),
    );

    await tester.pump(joinPollInterval);
    source.asks.last.complete(lettingIn());
    await tester.pump();
    expect(find.text(problem), findsNothing);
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
    expect(source.asks, hasLength(3));

    await tester.ensureVisible(find.text('Start over'));
    await tester.tap(find.text('Start over'));
    await tester.pump();
    expect(source.starts, hasLength(2));
    // Its answer is from before the start over: no news.
    source.asks.last.complete(lettingIn(joined: 'Alex'));
    await tester.pump();
    expect(find.textContaining('has joined'), findsNothing);
    source.starts.last.complete(lettingIn());
    await tester.pumpAndSettle();

    expect(find.text('Invite them'), findsOneWidget);
    expect(find.textContaining('has joined'), findsNothing);
    await tester.pump(joinPollInterval * 3);
    expect(source.asks, hasLength(3), reason: 'no asks until it waits again');
  });

  testWidgets('starts over at turning on HTTPS while it is still off', (
    tester,
  ) async {
    await openWalkthrough(tester, letting: lettingIn(httpsLink: httpsLink));
    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();
    await goToWaiting(tester);
    source.asks.last.complete(lettingIn(httpsLink: httpsLink));
    await tester.pump();

    await startOver(tester, letting: lettingIn(httpsLink: httpsLink));

    expect(find.text('First, turn on HTTPS'), findsOneWidget);
  });

  testWidgets('says who joined, as plain text, with the store page QR code', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(lettingIn(joined: '<b>Sam</b>'));
    await tester.pumpAndSettle();

    expect(find.text('<b>Sam</b> has joined on Family phone'), findsOneWidget);
    expect(
      tester.getSemantics(find.text('<b>Sam</b> has joined on Family phone')),
      isSemantics(isHeader: true, isLiveRegion: true),
    );
    expect(find.bySemanticsLabel('QR code for the store page'), findsOneWidget);
    expect(
      tester.widget<QrImageView>(find.byType(QrImageView)).key,
      const ValueKey(storePageAddress),
    );
    expect(find.text(storePageAddress), findsOneWidget);
    expect(find.textContaining('only notices someone join'), findsOneWidget);
    expect(
      find.textContaining(
        "Not who you expected? Remove them on Tailscale's Users page, or a "
        'device on the Machines page.',
      ),
      findsOneWidget,
    );
    expectLink(tester, "Open Tailscale's Users page", usersPage);
    expectLink(tester, "Open Tailscale's Machines page", machinesPage);
    // Someone has joined, with a code to scan: it stops asking.
    await tester.pump(joinPollInterval * 3);
    expect(source.asks, hasLength(2));

    await tester.ensureVisible(find.text('Done'));
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    expect(find.byType(LetSomeoneInPage), findsNothing);
    expect(find.textContaining('No apps yet'), findsOneWidget);
  });

  testWidgets('once someone joins while HTTPS is off, offers to turn it on, '
      'and shows the code once it is', (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(
      lettingIn(joined: 'Sam', storePage: null, httpsLink: httpsLink),
    );
    await tester.pumpAndSettle();
    expect(find.text('Sam has joined on Family phone'), findsOneWidget);
    expect(find.textContaining('HTTPS is still off'), findsOneWidget);
    expectLink(tester, 'Turn on HTTPS', httpsLink);
    expect(find.byType(QrImageView), findsNothing);

    // It keeps asking, says when it can't, and the code shows once HTTPS
    // is on.
    await tester.pump(joinPollInterval);
    source.asks.last.completeError(Exception('offline'));
    // The error takes a frame longer than an answer to come through.
    await tester.pump();
    await tester.pump();
    expect(find.text("Couldn't reach Humhive. Is it running?"), findsOneWidget);
    expect(find.text('Sam has joined on Family phone'), findsOneWidget);
    await tester.pump(joinPollInterval);
    source.asks.last.complete(lettingIn(joined: 'Sam'));
    await tester.pumpAndSettle();
    expect(find.textContaining('HTTPS is still off'), findsNothing);
    expect(find.byType(QrImageView), findsOneWidget);
    await tester.pump(joinPollInterval * 3);
    expect(source.asks, hasLength(4));
  });

  testWidgets('says the code is coming while there is no store page address', (
    tester,
  ) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(lettingIn(joined: 'Sam', storePage: null));
    await tester.pumpAndSettle();

    expect(find.text('Sam has joined on Family phone'), findsOneWidget);
    expect(find.byType(QrImageView), findsNothing);
    expect(
      find.text(
        "Getting the store page's address. The code shows here in a moment.",
      ),
      findsOneWidget,
    );
  });

  testWidgets('carries on when reopened while the code has yet to show', (
    tester,
  ) async {
    await openAnswering(tester, lettingIn(joined: 'Sam', storePage: null));
    await tester.pumpAndSettle();

    expect(source.starts, isEmpty);
    expect(find.text('Sam has joined on Family phone'), findsOneWidget);
  });

  testWidgets('says when Humhive restarted while it waited', (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    source.asks.last.complete(lettingIn(started: false));
    await tester.pumpAndSettle();

    expect(find.text('Humhive restarted'), findsOneWidget);
    expect(find.textContaining('stopped watching for them'), findsOneWidget);
    await tester.pump(joinPollInterval * 3);
    expect(source.asks, hasLength(2), reason: 'it stops asking');

    await startOver(tester);
    expect(find.text('Invite them'), findsOneWidget);

    // Starting over forgets the restart: it waits again.
    await goToWaiting(tester);
    expect(find.text('Waiting for them to join\u2026'), findsOneWidget);
    expect(find.text('Humhive restarted'), findsNothing);
  });

  testWidgets('starting over drops the ask it had waiting', (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);
    // Answered, so the next ask waits on its timer.
    source.asks.last.complete(lettingIn());
    await tester.pump();

    await startOver(tester);
    await tester.pump(joinPollInterval * 3);

    expect(source.asks, hasLength(2), reason: 'no ask after starting over');
  });

  testWidgets('each step, and the news that someone joined, opens at its '
      'top', (tester) async {
    tester.view.physicalSize = const Size(320, 480);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    double scrolled() => tester
        .state<ScrollableState>(find.byType(Scrollable).last)
        .position
        .pixels;
    await openWalkthrough(tester);

    await tester.scrollUntilVisible(find.text('Next'), 100);
    expect(scrolled(), greaterThan(0));
    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();
    expect(find.text('What they do'), findsOneWidget);
    expect(scrolled(), 0);

    await tester.scrollUntilVisible(find.text('Next'), 100);
    await tester.tap(find.text('Next'));
    await tester.pump();
    expect(scrolled(), 0);
    source.asks.last.complete(lettingIn());
    await tester.pump();
    await tester.scrollUntilVisible(find.text('Start over'), 100);
    expect(scrolled(), greaterThan(0));
    await tester.pump(joinPollInterval);
    source.asks.last.complete(lettingIn(joined: 'Sam'));
    await tester.pumpAndSettle();
    expect(find.text('Sam has joined on Family phone'), findsOneWidget);
    expect(scrolled(), 0);
  });

  testWidgets('stops asking once the page is closed', (tester) async {
    await openWalkthrough(tester);
    await goToWaiting(tester);

    await tester.pageBack();
    await tester.pumpAndSettle();
    source.asks.last.complete(lettingIn(joined: 'Sam'));
    await tester.pump(joinPollInterval * 3);

    expect(source.asks, hasLength(2));
    expect(find.byType(LetSomeoneInPage), findsNothing);
  });

  testWidgets("shows the store's refusal on opening, and tries again", (
    tester,
  ) async {
    await showStorePage(tester, admin: true);
    await tester.tap(find.text('Let someone in'));
    await tester.pump();

    source.asks.single.completeError(
      const StoreRefusal(
        "Humhive isn't on your tailnet yet; log in to Tailscale first",
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text("Couldn't start"), findsOneWidget);
    expect(
      find.text("Humhive isn't on your tailnet yet; log in to Tailscale first"),
      findsOneWidget,
    );

    await tester.tap(find.text('Try again'));
    await tester.pump();
    expect(source.asks, hasLength(2));
  });

  testWidgets("shows the store's refusal to start", (tester) async {
    await openToStart(tester);

    source.starts.single.completeError(
      const StoreRefusal('only the admin can let someone in'),
    );
    await tester.pumpAndSettle();
    expect(find.text("Couldn't start"), findsOneWidget);
    expect(find.text('only the admin can let someone in'), findsOneWidget);
  });

  testWidgets("says when it can't reach Humhive to start", (tester) async {
    await openToStart(tester);

    source.starts.single.completeError(Exception('offline'));
    await tester.pumpAndSettle();

    expect(find.text("Couldn't reach Humhive. Is it running?"), findsOneWidget);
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
      source.asks.single.complete(lettingIn(started: false));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      await tester.pageBack();
      await tester.pumpAndSettle();

      answer(source.starts.single);
      await tester.pumpAndSettle();

      expect(find.byType(LetSomeoneInPage), findsNothing);
    });
  }

  for (final (what, answer) in [
    (
      'an ask',
      (Completer<Fragment$LettingIn> c) =>
          c.complete(lettingIn(started: false)),
    ),
    (
      'a failed ask',
      (Completer<Fragment$LettingIn> c) =>
          c.completeError(Exception('offline')),
    ),
  ]) {
    testWidgets('$what on opening answered after the page closed changes '
        'nothing', (tester) async {
      await showStorePage(tester, admin: true);
      await tester.tap(find.text('Let someone in'));
      await tester.pump();
      await tester.pump(const Duration(seconds: 1));
      await tester.pageBack();
      await tester.pumpAndSettle();

      answer(source.asks.single);
      await tester.pumpAndSettle();

      expect(source.starts, isEmpty);
      expect(find.byType(LetSomeoneInPage), findsNothing);
    });
  }

  testWidgets('shows a malformed link as plain text', (tester) async {
    await openWalkthrough(tester, letting: lettingIn(users: 'http://[oops/'));

    expect(find.text('http://[oops/'), findsOneWidget);
    expect(find.text("Open Tailscale's Users page"), findsNothing);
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
    source.asks.single.complete(lettingIn(started: false));
    await tester.pump();
    source.starts.single.complete(lettingIn());
    await tester.pumpAndSettle();
    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();
    // Without the admin's login, it says only to pick theirs.
    expect(find.textContaining('they pick yours.'), findsOneWidget);
    await tester.tap(find.text('Next'));
    await tester.pump();
    source.asks.last.complete(lettingIn());
    await tester.pump();

    await tester.pump(const Duration(seconds: 1));

    expect(source.asks, hasLength(3));
  });

  testWidgets('names no tailnet to pick for an admin with no login', (
    tester,
  ) async {
    await openWalkthrough(tester, login: '');

    await tester.tap(find.text('Next'));
    await tester.pumpAndSettle();

    expect(find.textContaining('they pick yours.'), findsOneWidget);
  });
}
