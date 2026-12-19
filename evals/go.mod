// Not Go code: this go.mod only marks evals/ as a module of its own, so the
// root module's ./... leaves it out. npm installs promptfoo into
// evals/skill/node_modules, and promptfoo ships Go files there (its Go
// provider's wrapper), which don't build as part of humhive.
module github.com/grantspeelman/humhive/evals

go 1.27.4
