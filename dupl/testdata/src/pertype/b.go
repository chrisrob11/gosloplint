package fixture

import (
	"context"
	"errors"
	"fmt"
)

func (s *service) ListActorTemplates(ctx context.Context, req *ListActorTemplatesRequest) (*ListActorTemplatesResponse, error) {
	if errs := ValidateListActorTemplatesRequest(req); len(errs) > 0 {
		return nil, toAPIError(errors.Join(errs...))
	}
	ctx = withSpace(ctx, req.Space, len(req.Space) > 0)
	p, err := s.impl.ListActorTemplates(ctx, req.Space, toOptions(req.GetOptions()))
	if err != nil {
		return nil, mapListError(fmt.Errorf("while listing actor templates in db: %w", err))
	}
	return &ListActorTemplatesResponse{ActorTemplates: p.Items, Next: p.Next}, nil
}
