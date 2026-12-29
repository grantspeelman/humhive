package core

import (
	"context"
	"net/url"
)

// DNSPage is the Tailscale admin console's DNS page, where the owner turns
// on HTTPS certificates (Enable, under HTTPS Certificates), and MagicDNS,
// which they need. It's where the store points when Tailscale gives no
// one-click link it may offer.
const DNSPage = "https://login.tailscale.com/admin/dns"

// TurnOnHTTPS says where to turn on HTTPS certificates in the tailnet.
type TurnOnHTTPS struct {
	// Link is Tailscale's one-click page ("Start using Serve", with an
	// "Enable HTTPS" button) when OneClick is set, else DNSPage.
	Link string
	// OneClick is whether Link is Tailscale's one-click page.
	OneClick bool
}

// TurnOnHTTPSAt returns where to turn on HTTPS certificates, given the link
// Tailscale gave for it ("" for none): that link if SafeHTTPSLink accepts
// it, else the admin console's DNS page.
func TurnOnHTTPSAt(link string) TurnOnHTTPS {
	if safe := SafeHTTPSLink(link); safe != "" {
		return TurnOnHTTPS{Link: safe, OneClick: true}
	}
	return TurnOnHTTPS{Link: DNSPage}
}

// TurnOnHTTPS returns where to turn on HTTPS certificates while the tailnet
// gives out none, for the admin, who turns them on; or nil when it does,
// when the store can't tell (its node isn't on the tailnet), or for anyone
// else.
func (s *Service) TurnOnHTTPS(ctx context.Context) *TurnOnHTTPS {
	if s.admin(ctx) != nil {
		return nil
	}
	off, link, err := s.tailnet.HTTPSOff(ctx)
	if err != nil || !off {
		return nil
	}
	at := TurnOnHTTPSAt(link)
	return &at
}

// httpsLinkHosts are the only hosts an HTTPS link from Tailscale may lead
// to: Tailscale's own login and admin hosts.
var httpsLinkHosts = map[string]bool{"login.tailscale.com": true, "console.tailscale.com": true}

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
