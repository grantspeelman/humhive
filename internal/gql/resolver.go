// Package gql is the GraphQL API (schema.graphql at the repo root): gqlgen's
// resolvers over core.Service. The executable schema gqlgen generates is in
// gql/generated; NewHandler puts the two together.
package gql

//go:generate go tool gqlgen generate

import (
	"net/http"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/grantspeelman/humhive/internal/core"
	"github.com/grantspeelman/humhive/internal/gql/generated"
)

// MaxUploadSize caps an uploaded app (and the whole multipart request).
const MaxUploadSize = 10 << 20

// Resolver answers the schema's queries and mutations.
type Resolver struct {
	service *core.Service
}

// NewHandler returns the GraphQL endpoint. It takes JSON POSTs and multipart
// uploads only: no GET (so no queries from links) and no websockets. The
// Host and X-Humhive checks are internal/web's, as is turning away a caller
// the store can't tell; the resolvers take who is calling from the
// request's context (core.CallerOf).
func NewHandler(service *core.Service) http.Handler {
	srv := handler.New(generated.NewExecutableSchema(generated.Config{
		Resolvers: &Resolver{service: service},
	}))
	srv.AddTransport(transport.POST{})
	srv.AddTransport(transport.MultipartForm{MaxUploadSize: MaxUploadSize, MaxMemory: MaxUploadSize})
	srv.Use(extension.Introspection{})
	return srv
}

// orNull returns s, or nil (GraphQL's null) for "".
func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// letSomeoneIn returns in as the API gives it, with null for each link
// there's none of, or err.
func letSomeoneIn(in core.LetSomeoneIn, err error) (*generated.LetSomeoneIn, error) {
	if err != nil {
		return nil, err
	}
	return &generated.LetSomeoneIn{
		UsersPage:    in.UsersPage,
		MachinesPage: in.MachinesPage,
		TurnOnHTTPS:  in.TurnOnHTTPS,
		Started:      in.Started,
		Joined:       in.Joined,
		StorePage:    orNull(in.StorePage),
	}, nil
}
