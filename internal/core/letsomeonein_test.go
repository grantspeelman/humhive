package core_test

import (
	"errors"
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
	samsPhone   = core.Device{ID: "n3", Name: "Pixel 10a", Owner: sam}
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

// waitingIn is how letting someone in goes once started, before anyone has
// joined.
var waitingIn = core.LetSomeoneIn{UsersPage: core.UsersPage, Started: true}

// joinedIn is how it goes once d has joined the store humhive.tail-test.ts.net.
func joinedIn(d core.Device) core.LetSomeoneIn {
	return core.LetSomeoneIn{UsersPage: core.UsersPage, Started: true, Joined: &d, StorePage: "https://" + fake.TailnetDomain + "/"}
}

func TestLettingSomeoneInStartsAtTailscalesUsersPage(t *testing.T) {
	service, _ := lettingIn(t)

	before, started := beforeAndOnStarting(t, service)

	assert.Equal(t, "https://login.tailscale.com/admin/users", core.UsersPage)
	assert.Equal(t, core.LetSomeoneIn{UsersPage: core.UsersPage}, before, "before starting")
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
	assert.Equal(t, core.LetSomeoneIn{UsersPage: core.UsersPage}, before)
}

func TestLettingSomeoneInReportsWhenTheTailnetCantTell(t *testing.T) {
	service, tailnet := lettingIn(t)
	notRunning := errors.New("not running")
	tailnet.DevicesErr = notRunning

	_, err := service.StartLettingSomeoneIn(onLaptop(t))
	assert.ErrorIs(t, err, notRunning, "StartLettingSomeoneIn()")

	tailnet.DevicesErr = nil
	_, err = service.StartLettingSomeoneIn(onLaptop(t))
	require.NoError(t, err)
	tailnet.DevicesErr = notRunning
	_, err = service.LetSomeoneIn(onLaptop(t))
	assert.ErrorIs(t, err, notRunning, "LetSomeoneIn()")
}

func TestThereIsNoStorePageToShowBeforeTheStoreJoinsTheTailnet(t *testing.T) {
	tailnet := fake.NewTailnet("")
	service, _ := storetest.NewService(t, now, tailnet)

	joined := startedThenJoins(t, service, tailnet, samsPhone)

	want := joinedIn(samsPhone)
	want.StorePage = ""
	assert.Equal(t, want, joined)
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

func TestTheHTTPSLinkIsOfferedOnlyWhenHTTPSIsOffAndTheLinkIsSafe(t *testing.T) {
	for name, tc := range map[string]struct {
		off  bool
		link string
		err  error
		want string
	}{
		"HTTPS on":                 {want: ""},
		"HTTPS off, with a link":   {off: true, link: "https://login.tailscale.com/f/serve?node=n1", want: "https://login.tailscale.com/f/serve?node=n1"},
		"HTTPS off, with no link":  {off: true, want: ""},
		"HTTPS off, a hostile one": {off: true, link: "https://evil.example/f/serve", want: ""},
		"Tailscale can't tell":     {err: errors.New("control unreachable"), want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			service, tailnet := lettingIn(t)
			if tc.off {
				tailnet.TurnHTTPSOff(tc.link)
			}
			tailnet.HTTPSLinkErr = tc.err

			before, started := beforeAndOnStarting(t, service)

			assert.Equal(t, tc.want, before.HTTPSLink, "before starting")
			assert.Equal(t, tc.want, started.HTTPSLink, "once started")
		})
	}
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
