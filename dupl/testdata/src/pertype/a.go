package fixture

import (
	"context"
	"errors"
	"fmt"
)

type ListActorsRequest struct{ Space string }

type ListActorsResponse struct {
	Actors []string
	Next   string
}

type ListActorTemplatesRequest struct{ Space string }

type ListActorTemplatesResponse struct {
	ActorTemplates []string
	Next           string
}

type page struct {
	Items []string
	Next  string
}

type impl struct{}

func (impl) ListActors(context.Context, string, options) (page, error)         { return page{}, nil }
func (impl) ListActorTemplates(context.Context, string, options) (page, error) { return page{}, nil }
func (impl) DeleteActors(context.Context, string, options) (page, error)       { return page{}, nil }

func ValidateListActorsRequest(*ListActorsRequest) []error                 { return nil }
func ValidateListActorTemplatesRequest(*ListActorTemplatesRequest) []error { return nil }

type service struct{ impl impl }

type options struct{ limit int }

func withSpace(ctx context.Context, _ string, _ bool) context.Context { return ctx }

func toOptions(o options) options  { return o }
func mapListError(err error) error { return err }
func toAPIError(err error) error   { return err }

func (*ListActorsRequest) GetOptions() options         { return options{} }
func (*ListActorTemplatesRequest) GetOptions() options { return options{} }

// ListActors and ListActorTemplates are one RPC handler per type: validate,
// call, wrap. From substrate: every difference spells the type, and a
// shared function would need a parameter for each.
func (s *service) ListActors(ctx context.Context, req *ListActorsRequest) (*ListActorsResponse, error) {
	if errs := ValidateListActorsRequest(req); len(errs) > 0 {
		return nil, toAPIError(errors.Join(errs...))
	}
	ctx = withSpace(ctx, req.Space, len(req.Space) > 0)
	p, err := s.impl.ListActors(ctx, req.Space, toOptions(req.GetOptions()))
	if err != nil {
		return nil, mapListError(fmt.Errorf("while listing actors in db: %w", err))
	}
	return &ListActorsResponse{Actors: p.Items, Next: p.Next}, nil
}
