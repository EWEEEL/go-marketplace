package service

import "context"

func (s *Service) Owned(ctx context.Context, uid, id int64) error {
	owner, err := s.products.ProductOwner(ctx, id)
	if err != nil {
		return err
	}
	if owner != uid {
		return Forbidden
	}
	return nil
}
