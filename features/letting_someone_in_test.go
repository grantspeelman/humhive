package features

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"

	"github.com/grantspeelman/humhive/internal/core"
)

// usersPage is Tailscale's Users page, where the admin invites someone,
// approves them, and removes them.
const usersPage = "https://login.tailscale.com/admin/users"

// dnsPage is the admin console's DNS page, where HTTPS certificates are
// turned on when Tailscale gives no link for it.
const dnsPage = "https://login.tailscale.com/admin/dns"

// httpsLink is the link Tailscale gives to turn on HTTPS certificates, in
// the scenarios where they're off.
const httpsLink = "https://login.tailscale.com/f/serve?node=nHumhive"

// letSomeoneIn is how letting someone in is going, as the API gives it.
type letSomeoneIn struct {
	UsersPage   string `json:"usersPage"`
	TurnOnHTTPS *struct {
		Link     string `json:"link"`
		OneClick bool   `json:"oneClick"`
	} `json:"turnOnHTTPS"`
	Started bool `json:"started"`
	Joined  *struct {
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
			Name  string `json:"name"`
		} `json:"owner"`
	} `json:"joined"`
	StorePage *string `json:"storePage"`
}

// letSomeoneInFields are the fields of LetSomeoneIn the steps ask for.
const letSomeoneInFields = "{ usersPage turnOnHTTPS { link oneClick } started joined { name owner { login name } } storePage }"

func (s *store) lettingSomeoneInSteps(sc *godog.ScenarioContext) {
	sc.When(`^I start letting someone in$`, s.startLettingSomeoneIn)
	sc.Given(`^I have started letting someone in$`, s.startLettingSomeoneIn)
	sc.When(`^I try to start letting someone in$`, func() { s.err = s.startLettingSomeoneIn() })
	sc.When(`^I start letting someone in again$`, s.startLettingSomeoneIn)
	sc.When(`^"([^"]*)"'s phone joins the tailnet$`, s.phoneJoins)
	sc.Given(`^"([^"]*)"'s phone is on the tailnet$`, s.phoneJoins)
	sc.Given(`^"([^"]*)"'s phone has joined the tailnet$`, func(name string) error {
		s.phoneJoins(name)
		return s.toldJoined(name)
	})
	sc.Given(`^Tailscale gives no link to turn them on$`, func() { s.tailnet.TurnHTTPSOff("") })
	// Nothing to do: no device has joined since I started.
	sc.Given(`^nobody has joined yet$`, func() {})
	sc.When(`^I look at the store page$`, s.lookAtLettingSomeoneIn)
	sc.Given(`^HTTPS certificates are off in the tailnet$`, func() { s.tailnet.TurnHTTPSOff(httpsLink) })
	sc.Given(`^"([^"]*)" has opened the store page$`, func(name string) error {
		return s.as(name, func() error {
			s.openStore()
			return s.err
		})
	})
	sc.When(`^"([^"]*)" shares "([^"]*)" with "([^"]*)"$`, func(name, title, with string) error {
		return s.as(name, func() error { return s.share(title, with) })
	})
	sc.Then(`^I'm taken to Tailscale's page for inviting people$`, s.takenToUsersPage)
	sc.Then(`^I'm shown a QR code for the store page$`, s.shownStorePage)
	sc.Then(`^I'm told "([^"]*)" has joined$`, s.toldJoined)
	sc.Then(`^I'm told "([^"]*)" has joined, named by their login "([^"]*)"$`, s.toldJoinedAs)
	sc.Then(`^I'm told the store is waiting for them to join$`, s.toldWaiting)
	sc.Then(`^I'm given Tailscale's link to remove "([^"]*)"$`, s.givenLinkToRemove)
	sc.Then(`^I'm told to approve them on Tailscale's Users page$`, s.toldToApprove)
	sc.Then(`^I'm offered one click to turn on HTTPS$`, func() error { return s.offeredHTTPS(httpsLink, true) })
	sc.Then(`^I'm shown Tailscale's DNS page to turn on HTTPS$`, func() error { return s.offeredHTTPS(dnsPage, false) })
}

// startLettingSomeoneIn starts letting someone in, as the store page's
// "Let someone in" does.
func (s *store) startLettingSomeoneIn() error {
	var data struct {
		Start letSomeoneIn `json:"startLettingSomeoneIn"`
	}
	err := s.graphql(strings.NewReader(`{"query":"mutation { startLettingSomeoneIn `+letSomeoneInFields+` }"}`), "application/json", &data)
	s.letIn = data.Start
	return err
}

// lookAtLettingSomeoneIn asks how letting someone in is going, as the store
// page does every few seconds while it waits.
func (s *store) lookAtLettingSomeoneIn() error {
	var data struct {
		LetSomeoneIn letSomeoneIn `json:"letSomeoneIn"`
	}
	err := s.graphql(strings.NewReader(`{"query":"{ letSomeoneIn `+letSomeoneInFields+` }"}`), "application/json", &data)
	s.letIn = data.LetSomeoneIn
	return err
}

// phoneJoins puts name's phone on the tailnet, signed in as them, as once
// the admin has approved them.
func (s *store) phoneJoins(name string) {
	s.tailnet.AddDevice(core.Device{ID: "phone-" + strings.ToLower(name), Name: name + "'s phone", Owner: s.person(name)})
}

func (s *store) takenToUsersPage() error {
	if s.letIn.UsersPage != usersPage {
		return fmt.Errorf("I'm taken to %q, want Tailscale's Users page %q", s.letIn.UsersPage, usersPage)
	}
	return nil
}

// joined looks at the store page, as it asks while it waits, and returns
// how it's going once someone has joined.
func (s *store) joined() (letSomeoneIn, error) {
	if err := s.lookAtLettingSomeoneIn(); err != nil {
		return letSomeoneIn{}, err
	}
	if s.letIn.Joined == nil {
		return letSomeoneIn{}, fmt.Errorf("the store page says no one has joined: %+v", s.letIn)
	}
	return s.letIn, nil
}

func (s *store) shownStorePage() error {
	in, err := s.joined()
	if err != nil {
		return err
	}
	want := "https://humhive.tail-test.ts.net/"
	if in.StorePage == nil || *in.StorePage != want {
		return fmt.Errorf("the QR code is for %v, want the store page %q", in.StorePage, want)
	}
	return nil
}

// toldJoined checks the store page names name, shown by their display
// name, as who joined, on their phone.
func (s *store) toldJoined(name string) error {
	return s.toldJoinedAs(name, name)
}

// toldJoinedAs checks the store page names name's phone as having joined,
// with name shown as shown.
func (s *store) toldJoinedAs(name, shown string) error {
	in, err := s.joined()
	if err != nil {
		return err
	}
	owner := in.Joined.Owner
	if owner.Login != s.person(name).Login || owner.Name != shown || in.Joined.Name != name+"'s phone" {
		return fmt.Errorf("I'm told %+v joined on %q, want %q, shown as %q, on their phone", owner, in.Joined.Name, name, shown)
	}
	return nil
}

// toldWaiting looks at the store page and checks it says it's waiting for
// someone to join.
func (s *store) toldWaiting() error {
	if err := s.lookAtLettingSomeoneIn(); err != nil {
		return err
	}
	if !s.letIn.Started || s.letIn.Joined != nil {
		return fmt.Errorf("the store page says %+v, want it waiting for them to join", s.letIn)
	}
	return nil
}

func (s *store) givenLinkToRemove(name string) error {
	if err := s.toldJoined(name); err != nil {
		return err
	}
	return s.takenToUsersPage()
}

func (s *store) toldToApprove() error {
	if err := s.toldWaiting(); err != nil {
		return err
	}
	return s.takenToUsersPage()
}

// offeredHTTPS checks I'm offered link to turn on HTTPS, Tailscale's
// one-click page if oneClick says so.
func (s *store) offeredHTTPS(link string, oneClick bool) error {
	got := s.letIn.TurnOnHTTPS
	if got == nil || got.Link != link || got.OneClick != oneClick {
		return fmt.Errorf("I'm offered %+v to turn on HTTPS, want %q (one click: %v)", got, link, oneClick)
	}
	return nil
}
