package core

import (
	"context"
	"errors"
)

// Person is someone on the owner's tailnet, as Tailscale knows them.
type Person struct {
	// Login is their Tailscale login, like sam@example.com.
	Login string
	// Name is their Tailscale display name, like Sam. It can be empty;
	// shown falls back to the login.
	Name string
}

// shown returns p with the name to show: their display name, or their
// login when they have none.
func (p Person) shown() Person {
	if p.Name == "" {
		p.Name = p.Login
	}
	return p
}

// Caller is who made a request, as the listener it arrived on says (ADR
// 0024, D9): someone on the tailnet that WhoIs identified, or whoever is on
// the store's laptop. The Host header and the remote address never decide
// it.
type Caller struct {
	// Person is who WhoIs says a tailnet caller is. It's empty for a caller
	// on the loopback listener.
	Person
	// Loopback is set for a request that arrived on the loopback listener:
	// someone on the store's laptop, who counts as the admin (the family
	// plan's A3).
	Loopback bool
}

// identified reports whether the store can tell who the caller is: they're
// on the laptop, or WhoIs gave them a login.
func (c Caller) identified() bool {
	return c.Loopback || c.Login != ""
}

// ErrUnidentified is returned when the store can't tell who is calling: the
// request came in without a caller, or with a tailnet caller WhoIs gave no
// login (WhoIs failed, or the device is tagged and belongs to no one). Such
// a caller gets nothing.
var ErrUnidentified = errors.New("the store can't tell who you are")

// callerKey is the context key of the Caller.
type callerKey struct{}

// WithCaller returns ctx carrying who is calling. The adapters that take
// requests set it: the loopback listener and the tailnet node.
func WithCaller(ctx context.Context, c Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, c)
}

// CallerOf returns who is calling, from ctx, or ErrUnidentified when ctx
// carries no caller, or one the store can't tell (no login, not on the
// laptop). It fails closed: a request no listener vouched for gets nothing.
func CallerOf(ctx context.Context) (Caller, error) {
	c, ok := ctx.Value(callerKey{}).(Caller)
	if !ok || !c.identified() {
		return Caller{}, ErrUnidentified
	}
	return c, nil
}

// LaptopName is the name shown for someone on the store's laptop before the
// store has joined the tailnet, when there's no admin login to show yet.
const LaptopName = "the laptop's owner"

// Me is who a caller is, as the store shows them.
type Me struct {
	// Person is their login and the name to show (never empty). A caller on
	// the laptop is the admin, and has no login until the store has joined
	// the tailnet; their name is then LaptopName.
	Person
	// Admin is whether they're the store's admin: on the laptop, or signed
	// in as the login that joined the store to the tailnet (D9).
	Admin bool
}

// MayChange reports whether m may update or remove an app owner owns (the
// family plan's D5): the admin may change any app, and anyone else only the
// apps whose owner has their login. An empty login matches no one, so an app
// with no owner yet is only the admin's to change.
func (m Me) MayChange(owner Person) bool {
	return m.Admin || (m.Login != "" && m.Login == owner.Login)
}

// MayOpen reports whether m may open app: the admin may open every app,
// its owner theirs (as MayChange decides), and everyone else only an app
// shared with the family. Me is always someone the store can tell, so
// Family means everyone on the tailnet WhoIs names, and no one else.
func (m Me) MayOpen(app App) bool {
	return m.MayChange(app.Owner) || app.Sharing == Family
}

// Me returns who the caller in ctx is, and whether they're the admin: a
// caller on the loopback listener is the admin, shown as the admin's login
// once the store has one; a tailnet caller is the admin when their login is
// the one recorded when the store first joined. It returns ErrUnidentified
// for a caller the store can't tell.
func (s *Service) Me(ctx context.Context) (Me, error) {
	c, err := CallerOf(ctx)
	if err != nil {
		return Me{}, err
	}
	admin, err := s.store.Admin(ctx)
	if err != nil {
		return Me{}, err
	}
	if c.Loopback {
		if admin.Login == "" {
			return Me{Person: Person{Name: LaptopName}, Admin: true}, nil
		}
		return Me{Person: admin.shown(), Admin: true}, nil
	}
	return Me{Person: c.Person.shown(), Admin: admin.Login != "" && c.Login == admin.Login}, nil
}

// Joined records who joined the store to the tailnet, each time its node
// comes up (at its first join and at every start): the first login it
// joins as is the admin, for good (D9), and every app without an owner yet
// goes to the admin. owner is empty for a tagged node, which belongs to no
// login; the admin recorded earlier stays. Then it asks the node to open
// every app's port (Tailnet.ServeApp), which it does once it serves. The
// node calls it without holding any lock of its own, as ServeApp takes
// them.
func (s *Service) Joined(ctx context.Context, owner Person) error {
	if owner.Login != "" {
		owner = owner.shown()
	}
	if _, err := s.store.RecordAdmin(ctx, owner); err != nil {
		return err
	}
	apps, err := s.store.List(ctx)
	if err != nil {
		return err
	}
	for _, app := range apps {
		s.tailnet.ServeApp(app.Port)
	}
	return nil
}

// owner returns who owns an app the caller deploys: a tailnet caller owns
// it, and a caller on the laptop deploys as the admin (an empty Person
// before the store has joined; the app goes to the admin at the join).
func (s *Service) owner(ctx context.Context) (Person, error) {
	c, err := CallerOf(ctx)
	if err != nil {
		return Person{}, err
	}
	if c.Loopback {
		return s.store.Admin(ctx)
	}
	return c.Person.shown(), nil
}
