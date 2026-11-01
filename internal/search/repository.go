package search

import "context"

// Repository runs full-text queries.
type Repository interface {
	Search(ctx context.Context, query Query) ([]Result, error)
}
