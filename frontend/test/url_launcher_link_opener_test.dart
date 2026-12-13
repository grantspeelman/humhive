import 'package:flutter_test/flutter_test.dart';
import 'package:humhive/src/url_launcher_link_opener.dart';
import 'package:plugin_platform_interface/plugin_platform_interface.dart';
import 'package:url_launcher_platform_interface/link.dart';
import 'package:url_launcher_platform_interface/url_launcher_platform_interface.dart';

/// Stands in for url_launcher's platform side (on the web, url_launcher_web),
/// recording each launch.
class FakeUrlLauncher extends UrlLauncherPlatform
    with MockPlatformInterfaceMixin {
  FakeUrlLauncher({required this.succeeds});

  final bool succeeds;
  final launches = <(String, LaunchOptions)>[];

  @override
  LinkDelegate? get linkDelegate => null;

  @override
  Future<bool> launchUrl(String url, LaunchOptions options) async {
    launches.add((url, options));
    return succeeds;
  }
}

void main() {
  test('opens the link in a new browser tab', () async {
    final launcher = FakeUrlLauncher(succeeds: true);
    UrlLauncherPlatform.instance = launcher;

    final opened = await const UrlLauncherLinkOpener().open(
      Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'),
    );

    expect(opened, isTrue);
    final (url, options) = launcher.launches.single;
    expect(url, 'https://humhive.tail-test.ts.net/apps/todo/');
    expect(options.webOnlyWindowName, '_blank');
  });

  test('reports a link it could not open', () async {
    UrlLauncherPlatform.instance = FakeUrlLauncher(succeeds: false);

    final opened = await const UrlLauncherLinkOpener().open(
      Uri.parse('https://humhive.tail-test.ts.net/apps/todo/'),
    );

    expect(opened, isFalse);
  });
}
