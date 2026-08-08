package service

import (
	"context"

	"hydrogen-drink/water-server/internal/module/store/domain"
	"hydrogen-drink/water-server/internal/module/store/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

type Service struct {
	repo *repo.StoreRepo
}

func New(r *repo.StoreRepo) *Service { return &Service{repo: r} }

// Create 创建门店
func (s *Service) Create(ctx context.Context, st *domain.Store) error {
	if st.Status == 0 {
		st.Status = domain.StoreStatusOpen
	}
	if st.ShareRate < 0 || st.ShareRate > 1 {
		return errcode.ErrParam
	}
	return s.repo.Create(ctx, st)
}

// Update 更新门店信息
func (s *Service) Update(ctx context.Context, st *domain.Store) error {
	if st.ShareRate < 0 || st.ShareRate > 1 {
		return errcode.ErrParam
	}
	exist, err := s.repo.FindByID(ctx, st.ID)
	if err != nil {
		return err
	}
	if exist == nil {
		return errcode.ErrNotFound
	}
	return s.repo.Update(ctx, st)
}

// UpdateStatus 开店/停业
func (s *Service) UpdateStatus(ctx context.Context, id uint64, status int8) error {
	return s.repo.UpdateStatus(ctx, id, status)
}

// FindByID 查询门店详情(供其他模块调用)
func (s *Service) FindByID(ctx context.Context, id uint64) (*domain.Store, error) {
	st, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, errcode.ErrNotFound
	}
	return st, nil
}

// List B端门店分页
func (s *Service) List(ctx context.Context, page, size int) (int64, []domain.Store, error) {
	return s.repo.List(ctx, page, size)
}

// ListAll 营业中门店(下拉选择)
func (s *Service) ListAll(ctx context.Context) ([]domain.Store, error) {
	return s.repo.ListAll(ctx)
}
