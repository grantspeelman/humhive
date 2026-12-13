import 'package:flutter_test/flutter_test.dart';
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
    expect(find.text('http://localhost:4747/apps/todo/'), findsOneWidget);
    expect(find.bySemanticsLabel('Open Todo'), findsOneWidget);
    expect(find.bySemanticsLabel('QR code for Todo'), findsOneWidget);
    expect(find.text('Budget'), findsOneWidget);
    expect(
      tester.getTopLeft(find.text('Todo')).dy,
      lessThan(tester.getTopLeft(find.text('Budget')).dy),
    );
    expect(tester.widgetList(find.byType(QrImageView)).map((qr) => qr.key), [
      const ValueKey('qr http://localhost:4747/apps/todo/'),
      const ValueKey('qr http://localhost:4747/apps/budget/'),
    ]);
  });

  testWidgets('gives each link the link role and its address', (tester) async {
    final semantics = tester.ensureSemantics();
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
      Uri.parse('http://localhost:4747/apps/todo/'),
    );
    semantics.dispose();
  });

  testWidgets('opens an app link when tapped', (tester) async {
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('Open Todo'));
    await tester.pumpAndSettle();

    expect(links.opened, [Uri.parse('http://localhost:4747/apps/todo/')]);
    expect(find.byType(SnackBar), findsNothing);
  });

  testWidgets('opens an app link through its semantics action', (tester) async {
    final semantics = tester.ensureSemantics();
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    tester.semantics.tap(find.semantics.byLabel('Open Todo'));
    await tester.pumpAndSettle();

    expect(links.opened, [Uri.parse('http://localhost:4747/apps/todo/')]);
    semantics.dispose();
  });

  testWidgets('says so when a link could not be opened', (tester) async {
    links = FakeLinkOpener(succeeds: false);
    await showPage(tester);
    source.calls.single.complete([app('todo', 'Todo')]);
    await tester.pumpAndSettle();

    await tester.tap(find.bySemanticsLabel('Open Todo'));
    await tester.pump();

    expect(
      find.text("Couldn't open http://localhost:4747/apps/todo/"),
      findsOneWidget,
    );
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
