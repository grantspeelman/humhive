package core_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/fake"
	"github.com/grantspeelman/humhive/internal/storetest"
)

// The devices of the tests here: the admin's laptop, a tagged server, and
// Sam's and Alex's phones.
var (
	gmansLaptop = core.Device{ID: "n1", Name: "laptop", Owner: gman}
	server      = core.Device{ID: "n2", Name: "server"}
	samsPhone   = core.Device{ID: "n3", Name: "Family phone", Owner: sam}
	alexsPhone  = core.Device{ID: "n4", Name: "iPhone", Owner: core.Person{Login: "alex@example.com", Name: "Alex"}}
)

// lettingIn returns a service whose store Gman joined to the tailnet, with
// Gman's laptop on it, and the tailnet.
func lettingIn(t *testing.T) (*core.Service, *fake.Tailnet) {
	t.Helper()
	tailnet := fake.NewTailnet(fake.TailnetDomain)
	tailnet.AddDevice(gmansLaptop)
	service, _ := storetest.NewService(t, now, tailnet)
	require.NoError(t, service.Joined(t.Context(), gman))
	return service, tailnet
}

// beforeAndOnStarting returns how letting someone in goes before the admin
// starts, and as they start.
func beforeAndOnStarting(t *testing.T, service *core.Service) (before, started core.LetSomeoneIn) {
	t.Helper()
	before, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	started, err = service.StartLettingSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	return before, started
}

// startedThenJoins starts letting someone in, on the laptop, then puts d on
// the tailnet, and returns how it goes then.
func startedThenJoins(t *testing.T, service *core.Service, tailnet *fake.Tailnet, d core.Device) core.LetSomeoneIn {
	t.Helper()
	_, err := service.StartLettingSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	tailnet.AddDevice(d)
	in, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	return in
}

// storePage is the store page's address, on humhive.tail-test.ts.net.
const storePage = "https://" + fake.TailnetDomain + "/"

// notStarted is how letting someone in goes before the admin starts.
var notStarted = core.LetSomeoneIn{UsersPage: core.UsersPage, MachinesPage: core.MachinesPage, StorePage: storePage}

// waitingIn is how letting someone in goes once started, before anyone has
// joined.
var waitingIn = core.LetSomeoneIn{UsersPage: core.UsersPage, MachinesPage: core.MachinesPage, Started: true, StorePage: storePage}

// joinedIn is how it goes once d has joined.
func joinedIn(d core.Device) core.LetSomeoneIn {
	return core.LetSomeoneIn{UsersPage: core.UsersPage, MachinesPage: core.MachinesPage, Started: true, Joined: &d, StorePage: storePage}
}

func TestLettingSomeoneInStartsAtTailscalesUsersPage(t *testing.T) {
	service, _ := lettingIn(t)

	before, started := beforeAndOnStarting(t, service)

	assert.Equal(t, "https://login.tailscale.com/admin/users", core.UsersPage)
	assert.Equal(t, notStarted, before, "before starting")
	assert.Equal(t, waitingIn, started, "once started")
}

func TestTheFirstDeviceWithALoginToJoinIsWhoJoined(t *testing.T) {
	service, tailnet := lettingIn(t)
	_, err := service.StartLettingSomeoneIn(onTailnet(t, gman))
	require.NoError(t, err)

	waiting, err := service.LetSomeoneIn(onTailnet(t, gman))
	require.NoError(t, err)
	assert.Equal(t, waitingIn, waiting, "before anyone joins")

	// A tagged device belongs to no one to name.
	tailnet.AddDevice(server)
	waiting, err = service.LetSomeoneIn(onTailnet(t, gman))
	require.NoError(t, err)
	assert.Equal(t, waitingIn, waiting, "once a tagged device joins")

	tailnet.AddDevice(samsPhone)
	tailnet.AddDevice(alexsPhone)
	joined, err := service.LetSomeoneIn(onTailnet(t, gman))
	require.NoError(t, err)
	assert.Equal(t, joinedIn(samsPhone), joined, "once Sam's and Alex's phones join")

	// It keeps naming the first, without asking the tailnet again.
	tailnet.DevicesErr = errors.New("not running")
	again, err := service.LetSomeoneIn(onTailnet(t, gman))
	require.NoError(t, err)
	assert.Equal(t, joinedIn(samsPhone), again, "asked again")
}

func TestWhoJoinedIsShownByTheirLoginWithoutADisplayName(t *testing.T) {
	service, tailnet := lettingIn(t)
	nameless := core.Device{ID: "n5", Name: "phone", Owner: core.Person{Login: "kim@example.com"}}

	joined := startedThenJoins(t, service, tailnet, nameless)

	require.NotNil(t, joined.Joined)
	assert.Equal(t, core.Person{Login: "kim@example.com", Name: "kim@example.com"}, joined.Joined.Owner)
}

func TestWhoJoinedCantBeChangedThroughWhatsReturned(t *testing.T) {
	service, tailnet := lettingIn(t)
	joined := startedThenJoins(t, service, tailnet, samsPhone)
	require.NotNil(t, joined.Joined)

	joined.Joined.Name = "changed"

	again, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	assert.Equal(t, joinedIn(samsPhone), again)
}

func TestStartingOverForgetsWhoJoined(t *testing.T) {
	service, tailnet := lettingIn(t)
	startedThenJoins(t, service, tailnet, alexsPhone)

	over, err := service.StartLettingSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	assert.Equal(t, waitingIn, over, "started over")
	// Alex's phone was there when it started over.
	waiting, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	assert.Equal(t, waitingIn, waiting, "after starting over")

	tailnet.AddDevice(samsPhone)
	joined, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	assert.Equal(t, joinedIn(samsPhone), joined, "once Sam's phone joins")
}

func TestTheStoreAsksForTheDevicesOnlyWhileItWaits(t *testing.T) {
	service, tailnet := lettingIn(t)
	tailnet.DevicesErr = errors.New("not running")

	before, err := service.LetSomeoneIn(onLaptop(t))

	require.NoError(t, err)
	assert.Equal(t, notStarted, before)
}

func TestLettingSomeoneInSaysWhenTailscaleCantSay(t *testing.T) {
	service, tailnet := lettingIn(t)
	unreachable := errors.New("Tailscale isn't answering")
	tailnet.DevicesErr = unreachable

	_, err := service.StartLettingSomeoneIn(onLaptop(t))
	assert.ErrorIs(t, err, unreachable, "StartLettingSomeoneIn()")
	assert.ErrorIs(t, err, core.ErrCantCheckTailnet, "StartLettingSomeoneIn()")
	assert.EqualError(t, err, "Humhive couldn't check with Tailscale. Try again in a moment.")

	tailnet.DevicesErr = nil
	_, err = service.StartLettingSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	tailnet.DevicesErr = unreachable
	_, err = service.LetSomeoneIn(onLaptop(t))
	assert.ErrorIs(t, err, unreachable, "LetSomeoneIn()")
	assert.ErrorIs(t, err, core.ErrCantCheckTailnet, "LetSomeoneIn()")
}

// Off the tailnet there's no list of devices to note, so letting someone in
// can't start, rather than starting from an empty list.
func TestLettingSomeoneInNeedsTheStoreOnTheTailnet(t *testing.T) {
	service, tailnet := lettingIn(t)
	tailnet.DevicesErr = core.ErrNotOnTailnet

	_, err := service.StartLettingSomeoneIn(onLaptop(t))

	assert.Equal(t, core.ErrNotOnTailnet, err)
	assert.EqualError(t, err, "Humhive isn't on your tailnet yet; log in to Tailscale first")
	tailnet.DevicesErr = nil
	in, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	assert.False(t, in.Started, "started, after the refusal")
}

func TestThereIsNoStorePageToShowBeforeTheStoreServesOnTheTailnet(t *testing.T) {
	// On the tailnet, but with no name there: it waits for HTTPS
	// certificates.
	tailnet := fake.NewTailnet("")
	tailnet.TurnHTTPSOff("")
	service, _ := storetest.NewService(t, now, tailnet)

	joined := startedThenJoins(t, service, tailnet, samsPhone)

	want := joinedIn(samsPhone)
	want.StorePage = ""
	want.TurnOnHTTPS = &core.TurnOnHTTPS{Link: core.DNSPage}
	assert.Equal(t, want, joined)
}

// Asks at once note one joiner, the first, whichever ask notes it.
func TestAsksAtOnceNoteOneJoiner(t *testing.T) {
	service, tailnet := lettingIn(t)
	_, err := service.StartLettingSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	tailnet.AddDevice(samsPhone)
	tailnet.AddDevice(alexsPhone)

	var wg sync.WaitGroup
	got := make([]core.LetSomeoneIn, 8)
	for i := range got {
		wg.Go(func() {
			in, err := service.LetSomeoneIn(onLaptop(t))
			assert.NoError(t, err)
			got[i] = in
		})
	}
	wg.Wait()

	for i, in := range got {
		assert.Equal(t, joinedIn(samsPhone), in, "ask %d", i)
	}
}

func TestOnlyTheAdminLetsSomeoneIn(t *testing.T) {
	service, _ := lettingIn(t)
	for name, tc := range map[string]struct {
		as   func(t *testing.T) error
		want error
	}{
		"Sam starting": {func(t *testing.T) error {
			_, err := service.StartLettingSomeoneIn(onTailnet(t, sam))
			return err
		}, core.ErrOnlyAdminLetsIn},
		"Sam asking": {func(t *testing.T) error {
			_, err := service.LetSomeoneIn(onTailnet(t, sam))
			return err
		}, core.ErrOnlyAdminLetsIn},
		"no caller starting": {func(t *testing.T) error {
			_, err := service.StartLettingSomeoneIn(t.Context())
			return err
		}, core.ErrUnidentified},
		"no caller asking": {func(t *testing.T) error {
			_, err := service.LetSomeoneIn(t.Context())
			return err
		}, core.ErrUnidentified},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorIs(t, tc.as(t), tc.want)
		})
	}
	assert.EqualError(t, core.ErrOnlyAdminLetsIn, "only the admin can let someone in")
	// Nothing was started.
	in, err := service.LetSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	assert.False(t, in.Started, "started, after the refusals")
}

func TestWhereToTurnOnHTTPSIsOfferedWhileItsOff(t *testing.T) {
	oneClick := "https://login.tailscale.com/f/serve?node=n1"
	for name, tc := range map[string]struct {
		off  bool
		link string
		err  error
		want *core.TurnOnHTTPS
	}{
		"HTTPS on":                 {want: nil},
		"HTTPS off, with a link":   {off: true, link: oneClick, want: &core.TurnOnHTTPS{Link: oneClick, OneClick: true}},
		"HTTPS off, with no link":  {off: true, want: &core.TurnOnHTTPS{Link: core.DNSPage}},
		"HTTPS off, a hostile one": {off: true, link: "https://evil.example/f/serve", want: &core.TurnOnHTTPS{Link: core.DNSPage}},
		"the store can't tell":     {err: core.ErrNotOnTailnet, want: nil},
	} {
		t.Run(name, func(t *testing.T) {
			service, tailnet := lettingIn(t)
			if tc.off {
				tailnet.TurnHTTPSOff(tc.link)
			}
			tailnet.HTTPSErr = tc.err

			before, started := beforeAndOnStarting(t, service)

			assert.Equal(t, tc.want, before.TurnOnHTTPS, "before starting")
			assert.Equal(t, tc.want, started.TurnOnHTTPS, "once started")
			assert.Equal(t, tc.want, service.TurnOnHTTPS(onLaptop(t)), "TurnOnHTTPS()")
		})
	}
	assert.Equal(t, "https://login.tailscale.com/admin/dns", core.DNSPage)
}

// Only the admin, who turns HTTPS on, is told where.
func TestOnlyTheAdminIsToldWhereToTurnOnHTTPS(t *testing.T) {
	service, tailnet := lettingIn(t)
	tailnet.TurnHTTPSOff("")

	assert.Nil(t, service.TurnOnHTTPS(onTailnet(t, sam)), "for Sam")
	assert.Nil(t, service.TurnOnHTTPS(t.Context()), "for no one")
	assert.NotNil(t, service.TurnOnHTTPS(onTailnet(t, gman)), "for Gman")
	assert.Equal(t, "https://login.tailscale.com/admin/machines", core.MachinesPage)
}

func TestSafeHTTPSLink(t *testing.T) {
	for link, want := range map[string]string{
		"https://login.tailscale.com/f/serve?node=nABC": "https://login.tailscale.com/f/serve?node=nABC",
		"https://console.tailscale.com/admin/dns":       "https://console.tailscale.com/admin/dns",
		"":                                               "",
		"http://login.tailscale.com/f/serve":             "",
		"HTTPS://login.tailscale.com/f/serve":            "https://login.tailscale.com/f/serve",
		"javascript:alert(1)":                            "",
		"https://evil.example/f/serve":                   "",
		"https://login.tailscale.com.evil.example/":      "",
		"https://evil.example/login.tailscale.com":       "",
		"https://login.tailscale.com@evil.example/":      "",
		"https://user:pass@login.tailscale.com/f/serve":  "",
		"https://login.tailscale.com:8443/f/serve":       "",
		"https://LOGIN.TAILSCALE.COM/f/serve":            "",
		"//login.tailscale.com/f/serve":                  "",
		"/f/serve":                                       "",
		"https://login.tailscale.com\\@evil.example/":    "",
		"https://login.tailscale.com%2f@evil.example/":   "",
		"https://[::1]/f/serve":                          "",
		"https://login.tailscale.com/%zz":                "",
		"https:login.tailscale.com/f/serve":              "",
		" https://login.tailscale.com/f/serve":           "",
		"https://login.tailscale.com/f/serve\n<b>x</b>":  "",
		"data:text/html,<script>alert(1)</script>":       "",
		"https://login.tailscale.com./f/serve":           "",
		"https://xn--login-tailscale-com.evil.example/x": "",
	} {
		assert.Equal(t, want, core.SafeHTTPSLink(link), "SafeHTTPSLink(%q)", link)
	}
}
