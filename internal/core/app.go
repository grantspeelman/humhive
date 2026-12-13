// Package core is Humhive's domain: apps, how they are named and added. It
// talks to the outside world only through the ports in ports.go.
package core

import (
	"errors"
	"time"
)

// App is one app in the store: a single HTML file with a name and a slug.
type App struct {
	// ID identifies the app inside the store; it never changes.
	ID string
	// Slug is the last part of the app's address, unique in the store.
	Slug string
	// Name is the app's <title>.
	Name string
	// HTML is the app's file. Store.List leaves it empty.
	HTML []byte
	// CreatedAt is when the app was first added.
	CreatedAt time.Time
}

// ErrNoTitle is returned for HTML without a <title>, or with an empty one.
// Its message is written for the assistant that built the app.
var ErrNoTitle = errors.New("the HTML has no <title>: add one inside <head>, " +
	"for example <title>Todo list</title>; Humhive names the app and its address after it")

// ErrNotFound is returned when no app has the slug asked for.
var ErrNotFound = errors.New("no app with that slug")

// ErrSlugTaken is returned by Store.Add when another app has the slug.
var ErrSlugTaken = errors.New("slug already taken")

// ErrNoIconSize is returned for an icon size an app doesn't have; icons
// are 192 and 512 pixels.
var ErrNoIconSize = errors.New("no icon of that size: icons are 192 and 512 pixels")
