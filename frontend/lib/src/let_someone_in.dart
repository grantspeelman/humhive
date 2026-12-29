import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:qr_flutter/qr_flutter.dart';
import 'package:url_launcher/link.dart';

import '../graphql/let_someone_in.graphql.dart';
import 'store_page.dart';

/// Tailscale's User management settings, where "Manually approve new users"
/// (User Approval) keeps anyone out until the admin approves them.
const userApprovalPage =
    'https://login.tailscale.com/admin/settings/user-management';

/// The steps of letting someone in, in order. [https] comes first, and only
/// while HTTPS certificates are off in the tailnet.
enum _Step { https, invite, theyJoin, waiting }

/// The admin's walkthrough for letting someone into their tailnet (D19 of
/// the family plan), one step at a time, done beside the family member:
/// turn on HTTPS if it's off (once per tailnet), invite them on Tailscale's
/// Users page, what they do on their phone, then wait for their phone to
/// join. Opening it carries on where it was, if it's waiting for someone;
/// otherwise it starts, and the store notes the devices on the tailnet then.
/// "Start over" always starts afresh. The store notices a join only while
/// the page asks, every [pollInterval] on the last step. Once someone has
/// joined, it says who, as plain text, and shows a QR code of the store
/// page for them to scan.
class LetSomeoneInPage extends StatefulWidget {
  const LetSomeoneInPage({
    super.key,
    required this.source,
    this.adminLogin,
    this.pollInterval = joinPollInterval,
  });

  final AppsSource source;

  /// The admin's Tailscale login, which the Tailscale app shows for their
  /// tailnet, so the family member knows which to pick; null before the
  /// store has joined.
  final String? adminLogin;

  /// How long the page waits before asking again while it waits for
  /// someone to join.
  final Duration pollInterval;

  @override
  State<LetSomeoneInPage> createState() => _LetSomeoneInPageState();
}

class _LetSomeoneInPageState extends State<LetSomeoneInPage> {
  /// How it's going, as the store last said, or null before it has.
  Fragment$LettingIn? _letting;

  /// Why the store couldn't be asked, or refused, to show; null when it
  /// answered.
  String? _problem;

  _Step _step = _Step.invite;

  /// Whether the store restarted while the page waited, and so forgot it
  /// was letting someone in.
  bool _restarted = false;

  /// The next ask, while it waits.
  Timer? _poll;

  /// How many times it has started: an answer to an ask from before the
  /// latest start is no longer news.
  int _starts = 0;

  @override
  void initState() {
    super.initState();
    _open();
  }

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  /// Carries on waiting, if the store is waiting for someone to join, or
  /// for the store page's address to show them; otherwise starts.
  Future<void> _open() async {
    setState(() => _problem = null);
    final Fragment$LettingIn letting;
    try {
      letting = await widget.source.letSomeoneIn();
    } catch (error) {
      if (mounted) setState(() => _problem = _why(error));
      return;
    }
    if (!mounted) return;
    // Waiting for someone, or for the code to show them: carry on.
    if (letting.started &&
        (letting.joined == null || letting.storePage == null)) {
      setState(() => _letting = letting);
      _go(_Step.waiting);
    } else {
      _start();
    }
  }

  /// Starts letting someone in (again, for "Start over"), then goes to the
  /// first step there is.
  Future<void> _start() async {
    _poll?.cancel();
    _starts++;
    setState(() {
      _letting = null;
      _problem = null;
      _restarted = false;
    });
    final Fragment$LettingIn letting;
    try {
      letting = await widget.source.startLettingSomeoneIn();
    } catch (error) {
      if (mounted) setState(() => _problem = _why(error));
      return;
    }
    if (!mounted) return;
    setState(() {
      _letting = letting;
      _step = letting.turnOnHTTPS != null ? _Step.https : _Step.invite;
    });
  }

  /// Goes to [step]; on the last one, starts asking how it's going.
  void _go(_Step step) {
    setState(() => _step = step);
    if (step == _Step.waiting) _ask();
  }

  /// Asks the store how it's going, and again after
  /// [LetSomeoneInPage.pollInterval] until someone has joined and there's a
  /// store page address for them. A failed ask is shown, and asked again.
  /// If the store has forgotten it started (it restarted), it stops asking
  /// and says so.
  Future<void> _ask() async {
    _poll?.cancel();
    final starts = _starts;
    Fragment$LettingIn? letting;
    String? problem;
    try {
      letting = await widget.source.letSomeoneIn();
    } catch (error) {
      problem = _why(error);
    }
    if (!mounted || starts != _starts) return;
    final restarted = letting != null && !letting.started;
    setState(() {
      _letting = letting ?? _letting;
      _problem = problem;
      _restarted = restarted;
    });
    final now = _letting!;
    if (!restarted && (now.joined == null || now.storePage == null)) {
      _poll = Timer(widget.pollInterval, _ask);
    }
  }

  /// What to say about [error]: the store's own reason for a refusal, or
  /// that it couldn't be asked.
  String _why(Object error) {
    if (error is StoreRefusal) return error.message;
    // The details are for the browser's console, not the page.
    debugPrint("Couldn't ask Humhive about letting someone in: $error");
    return "Couldn't reach Humhive. Is it running?";
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Let someone in')),
      body: Align(
        alignment: Alignment.topCenter,
        child: SingleChildScrollView(
          // A new step opens at its top, and so does the news that someone
          // joined.
          key: ValueKey((_step, _letting?.joined != null)),
          padding: const EdgeInsets.all(16),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 600),
            child: _body(),
          ),
        ),
      ),
    );
  }

  Widget _body() {
    final letting = _letting;
    final problem = _problem;
    if (letting == null) {
      if (problem == null) {
        return const Center(
          child: CircularProgressIndicator(semanticsLabel: 'Starting'),
        );
      }
      return _StepView(
        title: "Couldn't start",
        children: [
          _Problem(problem),
          FilledButton(onPressed: _open, child: const Text('Try again')),
        ],
      );
    }
    final usersPage = letting.usersPage;
    final https = letting.turnOnHTTPS;
    return switch (_step) {
      _Step.https => _StepView(
        title: 'First, turn on HTTPS',
        children: [
          // The step is only there while HTTPS is off, and stays as it was
          // shown until Next.
          if (https != null) ...[
            Text(_turnOnHTTPSText(https.oneClick)),
            _ExternalLink(
              link: https.link,
              label: 'Turn on HTTPS',
              filled: true,
            ),
          ],
          _Next(onPressed: () => _go(_Step.invite)),
        ],
      ),
      _Step.invite => _StepView(
        title: 'Invite them',
        children: [
          _ExternalLink(
            link: usersPage,
            label: "Open Tailscale's Users page",
            filled: true,
          ),
          const _Numbered([
            'Click "Invite users".',
            'Leave the role as Member.',
            'Click "Copy invite link", and send the link to them yourself.',
          ]),
          const Text(
            'Check that "Manually approve new users" is on in Tailscale\'s '
            'User management settings, so no one gets in until you approve '
            'them, even with a link that got out.',
          ),
          const _ExternalLink(
            link: userApprovalPage,
            label: "Open Tailscale's User management settings",
          ),
          _Next(onPressed: () => _go(_Step.theyJoin)),
        ],
      ),
      _Step.theyJoin => _StepView(
        title: 'What they do',
        children: [
          _Numbered([
            'They open the link, sign up, and install Tailscale on their '
                'phone.',
            'The first time they sign in, Tailscale gives them a tailnet of '
                'their own. In the Tailscale app, they pick yours'
                '${widget.adminLogin == null ? '' : ': the one with ${widget.adminLogin}'}.',
            'If their phone joined their own tailnet: tap the account icon, '
                'then "Add another account", sign in with the same account, '
                'and pick your tailnet.',
            "Then you approve them on Tailscale's Users page.",
          ]),
          _Next(onPressed: () => _go(_Step.waiting)),
        ],
      ),
      _Step.waiting => _waiting(letting, problem),
    };
  }

  /// The last step: waiting for them to join, then who joined, with the
  /// store page's QR code.
  Widget _waiting(Fragment$LettingIn letting, String? problem) {
    final usersPage = letting.usersPage;
    final storePage = letting.storePage;
    final joined = letting.joined;
    final startOver = OutlinedButton(
      onPressed: _start,
      child: const Text('Start over'),
    );
    if (_restarted) {
      return _StepView(
        title: 'Humhive restarted',
        children: [
          const Text(
            'Humhive restarted, so it stopped watching for them to join. '
            'Start over to watch again.',
          ),
          startOver,
        ],
      );
    }
    if (joined == null) {
      return _StepView(
        title: 'Waiting for them to join\u2026',
        children: [
          const LinearProgressIndicator(
            semanticsLabel: 'Waiting for them to join',
          ),
          const Text(
            'Keep this page open: Humhive only notices them join while '
            "it's open.",
          ),
          const Text(
            "Approve them on Tailscale's Users page once they've signed up; "
            'their phone shows up here then.',
          ),
          _ExternalLink(link: usersPage, label: "Open Tailscale's Users page"),
          const Text(
            'If nothing shows, check their phone has picked your tailnet.',
          ),
          if (problem != null) _Problem(problem),
          if (storePage != null) ...[
            const Text(
              'Already approved them and nothing shows? Have them scan this:',
            ),
            _StorePageCode(storePage),
          ],
          const Text(
            'Lost the link, or did it expire? Unused invite links expire '
            'after 30 days. Start over and send a new one.',
          ),
          startOver,
        ],
      );
    }
    final https = letting.turnOnHTTPS;
    return _StepView(
      // Plain text: whatever a name holds, markup included, shows as it is.
      title: '${joined.owner.name} has joined on ${joined.name}',
      children: [
        if (storePage != null) ...[
          const Text(
            'On their phone, they scan this, open the page, and add it to '
            'their Home Screen.',
          ),
          _StorePageCode(storePage),
        ] else if (https != null) ...[
          Text(
            'HTTPS is still off in your tailnet. ${_turnOnHTTPSText(https.oneClick)} '
            'The code for them to scan then shows here by itself.',
          ),
          _ExternalLink(link: https.link, label: 'Turn on HTTPS', filled: true),
        ] else
          const Text(
            "Getting the store page's address. The code shows here in a "
            'moment.',
          ),
        if (problem != null) _Problem(problem),
        const Text(
          'Humhive only notices someone join while this page is open, and '
          'names their first device. Not who you expected? Remove them on '
          "Tailscale's Users page, or a device on the Machines page.",
        ),
        _ExternalLink(link: usersPage, label: "Open Tailscale's Users page"),
        _ExternalLink(
          link: letting.machinesPage,
          label: "Open Tailscale's Machines page",
        ),
        FilledButton(
          onPressed: () => Navigator.of(context).pop(),
          child: const Text('Done'),
        ),
      ],
    );
  }
}

/// What to do on the page that turns on HTTPS: Tailscale's one-click page,
/// or else the admin console's DNS page.
String _turnOnHTTPSText(bool oneClick) => oneClick
    ? 'Your tailnet needs HTTPS turned on once, so apps open safely on every '
          'phone. Tailscale\'s page says "Start using Serve": click "Enable '
          'HTTPS" there, then come back here.'
    : 'Your tailnet needs HTTPS turned on once, so apps open safely on every '
          "phone. On Tailscale's DNS page, click Enable under HTTPS "
          "Certificates (and turn on MagicDNS if it's off), then come back "
          'here.';

/// One step: its title, a header that screen readers announce, then its
/// parts, spaced apart.
class _StepView extends StatelessWidget {
  const _StepView({required this.title, required this.children});

  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 16,
      children: [
        Semantics(
          header: true,
          liveRegion: true,
          child: Text(title, style: Theme.of(context).textTheme.headlineSmall),
        ),
        ...children,
      ],
    );
  }
}

/// What went wrong, in the theme's error colour, announced as it shows.
class _Problem extends StatelessWidget {
  const _Problem(this.text);

  final String text;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      liveRegion: true,
      child: Text(
        text,
        style: TextStyle(color: Theme.of(context).colorScheme.error),
      ),
    );
  }
}

/// The store page's QR code, with its address under it.
class _StorePageCode extends StatelessWidget {
  const _StorePageCode(this.address);

  final String address;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 8,
      children: [
        QrImageView(
          // qr_flutter keeps the encoded data private, so the widget is
          // keyed by it for the tests to check.
          key: ValueKey(address),
          data: address,
          size: 200,
          // Dark modules on white, so a phone can read it in any theme.
          backgroundColor: Colors.white,
          semanticsLabel: 'QR code for the store page',
        ),
        Text(address),
      ],
    );
  }
}

/// The button to the next step.
class _Next extends StatelessWidget {
  const _Next({required this.onPressed});

  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return FilledButton(onPressed: onPressed, child: const Text('Next'));
  }
}

/// Numbered lines, one per thing to do.
class _Numbered extends StatelessWidget {
  const _Numbered(this.lines);

  final List<String> lines;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 8,
      children: [
        for (final (i, line) in lines.indexed) Text('${i + 1}. $line'),
      ],
    );
  }
}

/// A button that opens [link], on Tailscale's site, in a new tab, as an
/// app's link does (D34). A malformed link is shown as plain text, without
/// a tap action.
class _ExternalLink extends StatelessWidget {
  const _ExternalLink({
    required this.link,
    required this.label,
    this.filled = false,
  });

  final String link;
  final String label;

  /// Whether it's the step's main button.
  final bool filled;

  @override
  Widget build(BuildContext context) {
    final uri = Uri.tryParse(link);
    if (uri == null) return Text(link);
    return Link(
      uri: uri,
      target: LinkTarget.blank,
      builder: (context, followLink) => Semantics(
        link: true,
        linkUrl: uri,
        label: label,
        onTap: followLink,
        excludeSemantics: true,
        child: filled
            ? FilledButton(onPressed: followLink, child: Text(label))
            : OutlinedButton(onPressed: followLink, child: Text(label)),
      ),
    );
  }
}
