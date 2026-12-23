package core

import (
	"context"
	"errors"
	"sync"
)

// UsersPage is Tailscale's Users page in the admin console, where the admin
// invites someone ("Invite users", then "Copy invite link"), approves them
// once they've signed up, and removes them. It's a fixed link: nothing
// about a person or a device goes into it.
const UsersPage = "https://login.tailscale.com/admin/users"

// MachinesPage is Tailscale's Machines page in the admin console, where the
// admin removes a device. It's a fixed link too.
const MachinesPage = "https://login.tailscale.com/admin/machines"

// ErrNotOnTailnet is returned when the store's node isn't on the tailnet
// (it isn't running, or waits for the owner's Tailscale login), so it can't
// tell which devices are on it.
var ErrNotOnTailnet = errors.New("Humhive isn't on your tailnet yet; log in to Tailscale first")

// ErrCantCheckTailnet is what the admin is told when Tailscale couldn't say
// which devices are on the tailnet. The error it comes in has Tailscale's
// own as well (errors.Is finds both).
var ErrCantCheckTailnet = errors.New("Humhive couldn't check with Tailscale. Try again in a moment.")

// ErrOnlyAdminLetsIn is returned when someone other than the admin starts
// letting someone in, or asks how it's going.
var ErrOnlyAdminLetsIn = errors.New("only the admin can let someone in")

// LetSomeoneIn is how letting someone in is going, as the admin's
// walkthrough on the store page shows it.
type LetSomeoneIn struct {
	// UsersPage is Tailscale's Users page, where the admin invites them,
	// approves them, and removes them if someone else joined.
	UsersPage string
	// MachinesPage is Tailscale's Machines page, where the admin removes a
	// device that joined.
	MachinesPage string
	// TurnOnHTTPS says where to turn on HTTPS certificates in the tailnet,
	// while they're off; nil when they're on, or the store can't tell.
	TurnOnHTTPS *TurnOnHTTPS
	// Started is whether the admin has started letting someone in since the
	// store started.
	Started bool
	// Joined is the first device to join the tailnet since then, with who
	// it belongs to, or nil while the store waits for one.
	Joined *Device
	// StorePage is the store page's address, https://<domain>/, for the
	// one who joins to open; "" until the store serves on the tailnet (it
	// hasn't joined, or HTTPS certificates are off).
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
		devices, err := s.devices(ctx)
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
		devices, err := s.devices(ctx)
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
	in := LetSomeoneIn{UsersPage: UsersPage, MachinesPage: MachinesPage, Started: s.letting.before != nil}
	if joined := s.letting.joined; joined != nil {
		// A copy, so no one changes the one noted.
		d := *joined
		in.Joined = &d
	}
	return in, nil
}

// devices returns the devices on the tailnet, or ErrNotOnTailnet when the
// store's node isn't on it, or else an error that's ErrCantCheckTailnet and
// Tailscale's.
func (s *Service) devices(ctx context.Context) ([]Device, error) {
	devices, err := s.tailnet.Devices(ctx)
	if err != nil && !errors.Is(err, ErrNotOnTailnet) {
		return nil, cantCheck{err}
	}
	return devices, err
}

// cantCheck is ErrCantCheckTailnet, with Tailscale's error: its message is
// the plain one, and errors.Is finds both.
type cantCheck struct{ err error }

func (e cantCheck) Error() string   { return ErrCantCheckTailnet.Error() }
func (e cantCheck) Unwrap() []error { return []error{ErrCantCheckTailnet, e.err} }

// withLinks returns in with the store page's address, once the store has a
// name on the tailnet, and where to turn on HTTPS, while it's off.
func (s *Service) withLinks(ctx context.Context, in LetSomeoneIn) LetSomeoneIn {
	if domain := s.tailnet.Domain(); domain != "" {
		in.StorePage = "https://" + domain + "/"
	}
	in.TurnOnHTTPS = s.TurnOnHTTPS(ctx)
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
