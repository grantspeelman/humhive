// Package core is Humhive's domain: apps, how they are named and added, and
// who is calling (caller.go): the adapters that take requests put the
// Caller in the request's context, and the core decides who that is and
// whether they're the admin. It talks to the outside world only through the
// ports in ports.go.
package core

import (
	"errors"
	"fmt"
	"time"
)

// App is one app in the store: a single HTML file with a name and a slug.
type App struct {
	// ID identifies the app inside the store; it never changes.
	ID string
	// Slug names the app in the API, unique in the store. A removed app's
	// slug can be given to a later app.
	Slug string
	// Name is the app's <title>.
	Name string
	// HTML is the app's file. Store.List leaves it empty.
	HTML []byte
	// CreatedAt is when the app was first added. Updates keep it.
	CreatedAt time.Time
	// Owner is who deployed the app, with the name they had then. Apps
	// from before apps had owners, and apps deployed on the laptop before
	// the store joined the tailnet, have none until the admin is known,
	// then go to the admin. Updates keep it.
	Owner Person
	// Sharing is who else may open the app: no one (JustMe, every new
	// app's, the family plan's D10) or everyone on the tailnet (Family).
	// Its owner and the admin may always open it (Me.MayOpen). Updates keep
	// it.
	Sharing Sharing
	// Port is the port of the store's node the app is served on, its own
	// origin (ADRs 0025 and 0028), from AppPorts. It's given when the app is
	// added and never changes; once the app is removed no other app gets it.
	Port int
}

// PortRange is a range of ports, First to Last, both included.
type PortRange struct {
	First, Last int
}

// AppPorts are the ports apps are given, 8400 to 8999 (ADR 0025 and
// docs/spike-findings.md, "Per-app ports"). The range is fixed: a family
// grant would name it.
var AppPorts = PortRange{First: 8400, Last: 8999}

// ErrNoPortsLeft is returned by Deploy once every port in AppPorts has been
// given to an app. Ports are never given twice, so removing apps frees
// none. Its message is written for the owner and the assistant.
var ErrNoPortsLeft = fmt.Errorf("the store has given out every app address it has (ports %d to %d) "+
	"and never gives one out twice, so it can't add a new app, even after removing one; "+
	"replace an app you no longer need instead, by updating it with the new app", AppPorts.First, AppPorts.Last)

// Sharing is who an app is shared with.
type Sharing string

// The two ways an app can be shared. The values are what the store keeps.
const (
	// JustMe is an app only its owner and the admin may open: every new
	// app's sharing (the family plan's D10).
	JustMe Sharing = "just_me"
	// Family is an app everyone on the owner's tailnet may open.
	Family Sharing = "family"
)

// ErrNoSuchSharing is returned for a sharing other than JustMe or Family.
var ErrNoSuchSharing = errors.New("an app is shared with Just me or Family")

// ErrNoTitle is returned for HTML without a <title>, or with an empty one.
// Its message is written for the assistant that built the app.
var ErrNoTitle = errors.New("the HTML has no <title>: add one inside <head>, " +
	"for example <title>Todo list</title>; Humhive names the app after it")

// ErrNotFound is returned when no app has the slug asked for.
var ErrNotFound = errors.New("no app with that slug")

// ErrNoAppToUpdate is returned for an update of a slug no app has. It is an
// ErrNotFound, with a message that tells the caller how to add the app
// instead.
var ErrNoAppToUpdate = fmt.Errorf("%w; omit slug to create one", ErrNotFound)

// ErrNotYours is returned when someone other than an app's owner or the
// admin tries to update or remove it (the family plan's D5). Nothing
// changes. Its wording is the owner's.
var ErrNotYours = errors.New("that app isn't yours; only its owner or the admin can change it")

// ErrNotShared is returned when someone tries to open an app that isn't
// shared with them: a Just me app that isn't theirs, for anyone but the
// admin (the family plan's S3). It names no one, not even the owner.
var ErrNotShared = errors.New("that app is not shared with you")

// ErrSlugTaken is returned by Store.Add when another app has the slug.
var ErrSlugTaken = errors.New("slug already taken")

// ErrNoIconSize is returned for an icon size an app doesn't have; icons
// are 192 and 512 pixels.
var ErrNoIconSize = errors.New("no icon of that size: icons are 192 and 512 pixels")
