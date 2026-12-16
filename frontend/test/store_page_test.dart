import 'package:flutter_test/flutter_test.dart';
import 'package:humhive/graphql/apps.graphql.dart';
import 'package:humhive/src/app.dart';
import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';
import 'package:url_launcher/link.dart';
import 'package:url_launcher_platform_interface/url_launcher_platform_interface.dart';

import 'fakes.dart';

void main() {
  late FakeAppsSource source;
  late FakeUrlLauncher launcher;

  setUp(() {
    source = FakeAppsSource();
    launcher = FakeUrlLauncher();
    UrlLauncherPlatform.instance = launcher;
  });

  Future<void> showPage(WidgetTester tester) =>
      tester.pumpWidget(StoreApp(apps: source));

  /// The links url_launcher was asked to open.
  List<String> launched() => [for (final (url, _) in launcher.launches) url];

  testWidgets('shows a spinner while the apps load', (tester) async {
    await showPage(tester);

    expect(find.bySemanticsLabel('Loading apps'), findsOneWidget);
    expect(source.calls, hasLength(1));
  });

  testWidgets('lists every app with its link and QR code, in order', (
    tester,
  ) async {
    await showPage(tester);
    source.calls.single.complete([
      app('todo', 'Todo'),
      app('budget', 'Budget'),
    ]);
    await tester.pumpAndSettle();

    expect(find.text('Todo'), findsOneWidget);
    expect(
      find.text('https://humhive.tail-test.ts.net/apps/todo/'),
      findsOneWidget,
    );
    expect(find.bySemanticsLabel('Open Todo'), findsOneWidget);
    expect(find.bySemanticsLabel('QR code for Todo'), findsOneWidget);
    expect(find.text('Budget'), findsOneWidget);
    expect(
      tester.getTopLeft(find.text('Todo')).dy,
      lessThan(tester.getTopLeft(find.text('Budget')).dy),
    );
    // qr_flutter keeps the encoded data private, so the page keys each QR
    // code by the data it encodes.
    expect(tester.widgetList(find.byType(QrImageView)).map((qr) => qr.key), [
      const ValueKey('https://humhive.tail-test.ts.net/apps/todo/'),
      const ValueKey('https://humhive.tail-test.ts.net/apps/budget/'),
    ]);
  });

  testWidgets('gives each link the link role and its address', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    final link = tester.getSemantics(find.bySemanticsLabel('Open Todo'));
    expect(
      link,
      isSemantics(label: 'Open Todo', isLink: true, hasTapAction: true),
    );
    expect(
      link.getSemanticsData().linkUrl,
      Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'),
    );
  });

  testWidgets('opens each link in a new tab', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    // On the web, url_launcher's Link gives the link's <a> target="_blank",
    // so the browser opens the app in a new tab and leaves the store's tab
    // where it is.
    final link = tester.widget<Link>(find.byType(Link));
    expect(link.uri, Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'));
    expect(link.target, LinkTarget.blank);
  });

  testWidgets('opens an app link when tapped', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('Open Todo'));
    await tester.pumpAndSettle();

    expect(launched(), ['https://humhive.tail-test.ts.net/apps/todo/']);
  });

  testWidgets('opens an app link through its semantics action', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    tester.semantics.tap(find.semantics.byLabel('Open Todo'));
    await tester.pumpAndSettle();

    expect(launched(), ['https://humhive.tail-test.ts.net/apps/todo/']);
  });

  testWidgets('shows a malformed link as plain text, with its QR code', (
    tester,
  ) async {
    await showPage(tester);
    source.calls.single.complete([
      Query$Apps$apps(slug: 'bad', name: 'Bad', link: 'http://[oops/'),
    ]);
    await tester.pumpAndSettle();

    expect(find.text('http://[oops/'), findsOneWidget);
    expect(find.bySemanticsLabel('Open Bad'), findsNothing);
    expect(find.byType(TextButton), findsNothing);
    expect(find.byKey(const ValueKey('http://[oops/')), findsOneWidget);

    expect(find.byType(Link), findsNothing);
    await tester.tap(find.text('http://[oops/'));
    await tester.pump();
    expect(launcher.launches, isEmpty);
  });

  testWidgets('shows an app without a link until the tailnet is joined', (
    tester,
  ) async {
    await showPage(tester);
    source.calls.single.complete([
      Query$Apps$apps(slug: 'todo', name: 'Todo', link: null),
    ]);
    await tester.pumpAndSettle();

    expect(find.text('Todo'), findsOneWidget);
    expect(
      find.text("No link yet: Humhive hasn't joined your tailnet."),
      findsOneWidget,
    );
    expect(find.bySemanticsLabel('Open Todo'), findsNothing);
    expect(find.byType(TextButton), findsNothing);
    expect(find.byType(QrImageView), findsNothing);
  });

  testWidgets('a reload shows an updated app and not a removed one', (
    tester,
  ) async {
    await showPage(tester);
    source.calls.single.complete([
      app('todo', 'Todo'),
      app('budget', 'Budget'),
    ]);
    await tester.pumpAndSettle();

    // Reloading the page loads the list again: todo was updated (same slug
    // and link, new name) and budget removed.
    await tester.pumpWidget(const SizedBox());
    await showPage(tester);
    expect(source.calls, hasLength(2));
    source.calls.last.complete([app('todo', 'Chores')]);
    await tester.pumpAndSettle();

    expect(find.text('Chores'), findsOneWidget);
    expect(
      find.text('https://humhive.tail-test.ts.net/apps/todo/'),
      findsOneWidget,
    );
    // The renamed app's link goes to the same address, in a new tab.
    final link = tester.widget<Link>(find.byType(Link));
    expect(link.uri, Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'));
    expect(link.target, LinkTarget.blank);
    expect(
      tester
          .getSemantics(find.bySemanticsLabel('Open Chores'))
          .getSemanticsData()
          .linkUrl,
      Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'),
    );
    expect(find.text('Todo'), findsNothing);
    expect(find.bySemanticsLabel('Open Todo'), findsNothing);
    expect(find.text('Budget'), findsNothing);
    expect(find.bySemanticsLabel('Open Budget'), findsNothing);
  });

  testWidgets('says there are no apps yet', (tester) async {
    await showPage(tester);
    source.calls.single.complete([]);
    await tester.pumpAndSettle();

    expect(find.textContaining('No apps yet.'), findsOneWidget);
    expect(find.byType(QrImageView), findsNothing);
  });

  testWidgets('shows an error with a retry that loads again', (tester) async {
    await showPage(tester);
    source.calls.single.completeError(Exception('store unreachable'));
    await tester.pumpAndSettle();

    expect(
      find.text("Couldn't load the apps. Is Humhive running?"),
      findsOneWidget,
    );

    await tester.tap(find.widgetWithText(FilledButton, 'Try again'));
    await tester.pump();

    expect(source.calls, hasLength(2));
    expect(find.bySemanticsLabel('Loading apps'), findsOneWidget);

    source.calls.last.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    expect(find.text('Todo'), findsOneWidget);
    expect(find.textContaining("Couldn't load the apps."), findsNothing);
  });
}
