import 'package:flutter_test/flutter_test.dart';
import 'package:humhive/graphql/apps.graphql.dart';
import 'package:humhive/src/app.dart';
import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';

import 'fakes.dart';

void main() {
  late FakeAppsSource source;
  late FakeLinkOpener links;

  setUp(() {
    source = FakeAppsSource();
    links = FakeLinkOpener();
  });

  Future<void> showPage(WidgetTester tester) =>
      tester.pumpWidget(StoreApp(apps: source, links: links));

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

  testWidgets('opens an app link when tapped', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('Open Todo'));
    await tester.pumpAndSettle();

    expect(links.opened, [
      Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'),
    ]);
    expect(find.byType(SnackBar), findsNothing);
  });

  testWidgets('opens an app link through its semantics action', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    tester.semantics.tap(find.semantics.byLabel('Open Todo'));
    await tester.pumpAndSettle();

    expect(links.opened, [
      Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'),
    ]);
  });

  testWidgets('says so when a link could not be opened', (tester) async {
    links = FakeLinkOpener(succeeds: false);
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('Open Todo'));
    await tester.pump();

    expect(
      find.text("Couldn't open https://humhive.tail-test.ts.net/apps/todo/"),
      findsOneWidget,
    );
  });

  testWidgets('says so when opening a link throws', (tester) async {
    links = FakeLinkOpener(throws: true);
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('Open Todo'));
    await tester.pump();

    expect(links.opened, hasLength(1));
    expect(
      find.text("Couldn't open https://humhive.tail-test.ts.net/apps/todo/"),
      findsOneWidget,
    );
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

    await tester.tap(find.text('http://[oops/'));
    await tester.pump();
    expect(links.opened, isEmpty);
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
    expect(find.text('Todo'), findsNothing);
    expect(find.text('Budget'), findsNothing);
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
