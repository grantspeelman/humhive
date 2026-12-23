package core

import (
	"context"
	"errors"
	"net/url"
	"sync"
)

// UsersPage is Tailscale's Users page in the admin console, where the admin
// invites someone ("Invite users", then "Copy invite link"), approves them
// once they've signed up, and removes them. It's a fixed link: nothing
// about a person or a device goes into it.
const UsersPage = "https://login.tailscale.com/admin/users"

// ErrOnlyAdminLetsIn is returned when someone other than the admin starts
// letting someone in, or asks how it's going.
var ErrOnlyAdminLetsIn = errors.New("only the admin can let someone in")

// httpsLinkHosts are the only hosts an HTTPS link from Tailscale may lead
// to: Tailscale's own login and admin hosts.
var httpsLinkHosts = map[string]bool{"login.tailscale.com": true, "console.tailscale.com": true}

// LetSomeoneIn is how letting someone in is going, as the admin's
// walkthrough on the store page shows it.
type LetSomeoneIn struct {
	// UsersPage is Tailscale's Users page, where the admin invites them,
	// approves them, and removes them if someone else joined.
	UsersPage string
	// HTTPSLink is the link to turn on HTTPS certificates in the tailnet,
	// when they're off and Tailscale gave a safe link (SafeHTTPSLink);
	// otherwise "".
	HTTPSLink string
	// Started is whether the admin has started letting someone in since the
	// store started.
	Started bool
	// Joined is the first device to join the tailnet since then, with who
	// it belongs to, or nil while the store waits for one.
	Joined *Device
	// StorePage is the store page's address, https://<domain>/, for the
	// one who joined to open, once someone has; "" until then, or before
	// the store has joined the tailnet.
	StorePage string
}

// letting is what the store remembers while the admin lets someone in, in
// memory only: a restart forgets it.
type letting struct {
	mu sync.Mutex
	// before holds the IDs of the devices on the tailnet when the admin
	// started; nil until they have.
	before map[string]bool
	// joined is the first device found since, with a login; nil until then.
	joined *Device
}

// StartLettingSomeoneIn starts letting someone in (D19 of the family plan,
// ADR 0035): it notes every device on the tailnet now, so the first device
// with a login that isn't one of them, once Tailscale lets it in, is who
// joined. Starting again starts over, forgetting whoever joined before. Only
// the admin may: anyone else gets ErrOnlyAdminLetsIn, and a caller the store
// can't tell ErrUnidentified. It returns how it's going, as LetSomeoneIn
// does.
func (s *Service) StartLettingSomeoneIn(ctx context.Context) (LetSomeoneIn, error) {
	if err := s.admin(ctx); err != nil {
		return LetSomeoneIn{}, err
	}
	in, err := s.noting(func() error {
		devices, err := s.tailnet.Devices(ctx)
		if err != nil {
			return err
		}
		before := map[string]bool{}
		for _, d := range devices {
			before[d.ID] = true
		}
		s.letting.before, s.letting.joined = before, nil
		return nil
	})
	if err != nil {
		return LetSomeoneIn{}, err
	}
	return s.withLinks(ctx, in), nil
}

// LetSomeoneIn returns how letting someone in is going: while the admin has
// started and no one has joined yet, it looks at the devices on the tailnet
// now for the first one with a login that wasn't there when they started;
// once one is found, it keeps naming that one. So the store only notices a
// join while the admin's store page asks. Only the admin may ask, with
// StartLettingSomeoneIn's errors.
func (s *Service) LetSomeoneIn(ctx context.Context) (LetSomeoneIn, error) {
	if err := s.admin(ctx); err != nil {
		return LetSomeoneIn{}, err
	}
	in, err := s.noting(func() error {
		if s.letting.before == nil || s.letting.joined != nil {
			return nil
		}
		devices, err := s.tailnet.Devices(ctx)
		if err != nil {
			return err
		}
		for _, d := range devices {
			// A tagged device belongs to no one to name.
			if !s.letting.before[d.ID] && d.Owner.Login != "" {
				d.Owner = d.Owner.shown()
				s.letting.joined = &d
				break
			}
		}
		return nil
	})
	if err != nil {
		return LetSomeoneIn{}, err
	}
	return s.withLinks(ctx, in), nil
}

// noting runs note with the walkthrough's lock held, so two asks at once
// can't both note a join, then returns how it's going.
func (s *Service) noting(note func() error) (LetSomeoneIn, error) {
	s.letting.mu.Lock()
	defer s.letting.mu.Unlock()
	if err := note(); err != nil {
		return LetSomeoneIn{}, err
	}
	in := LetSomeoneIn{UsersPage: UsersPage, Started: s.letting.before != nil}
	if joined := s.letting.joined; joined != nil {
		// A copy, so no one changes the one noted.
		d := *joined
		in.Joined = &d
	}
	return in, nil
}

// withLinks returns in with the store page's address, once someone has
// joined and the store has a name on the tailnet, and the HTTPS link, if
// HTTPS is off and Tailscale gave a safe one.
func (s *Service) withLinks(ctx context.Context, in LetSomeoneIn) LetSomeoneIn {
	if domain := s.tailnet.Domain(); in.Joined != nil && domain != "" {
		in.StorePage = "https://" + domain + "/"
	}
	// A link Tailscale couldn't give is no link to offer: the walkthrough
	// goes on without the HTTPS step.
	if link, err := s.tailnet.HTTPSLink(ctx); err == nil {
		in.HTTPSLink = SafeHTTPSLink(link)
	}
	return in
}

// admin returns nil if the caller in ctx is the admin, ErrOnlyAdminLetsIn
// for anyone else, or Me's error.
func (s *Service) admin(ctx context.Context) error {
	me, err := s.Me(ctx)
	if err != nil {
		return err
	}
	if !me.Admin {
		return ErrOnlyAdminLetsIn
	}
	return nil
}

// SafeHTTPSLink returns link if it's one the store may offer for turning on
// HTTPS: an https URL on Tailscale's own login or admin host
// (login.tailscale.com or console.tailscale.com), with no user name or
// password and no port. Anything else gives "".
func SafeHTTPSLink(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil || !httpsLinkHosts[u.Host] {
		return ""
	}
	return u.String()
}
