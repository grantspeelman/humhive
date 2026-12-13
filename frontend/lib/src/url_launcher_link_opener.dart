import 'package:url_launcher/url_launcher.dart';

import 'store_page.dart';

/// [LinkOpener] with url_launcher: on the web, a new browser tab, so the
/// store page stays open behind the app.
class UrlLauncherLinkOpener implements LinkOpener {
  const UrlLauncherLinkOpener();

  @override
  Future<bool> open(Uri link) => launchUrl(link, webOnlyWindowName: '_blank');
}
