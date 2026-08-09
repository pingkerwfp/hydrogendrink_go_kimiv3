// Package service 实现门店业务编排, 包括创建/更新/状态切换与查询, 并做分账比例等参数校验。
package service

import (
	"context"

	"hydrogen-drink/water-server/internal/module/store/domain"
	"hydrogen-drink/water-server/internal/module/store/repo"
	"hydrogen-drink/water-server/internal/pkg/errcode"
)

// Service 门店业务服务。
type Service struct {
	repo *repo.StoreRepo
}

// New 构造门店 service, 注入门店 repo。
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

// List B端门店分页(支持名称/状态过滤)
func (s *Service) List(ctx context.Context, page, size int, keyword string, status *int8) (int64, []domain.Store, error) {
	return s.repo.List(ctx, page, size, keyword, status)
}

// Delete 删除门店(须存在)
func (s *Service) Delete(ctx context.Context, id uint64) error {
	exist, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}
	if exist == nil {
		return errcode.ErrNotFound
	}
	return s.repo.Delete(ctx, id)
}

// ListAll 营业中门店(下拉选择)
func (s *Service) ListAll(ctx context.Context) ([]domain.Store, error) {
	return s.repo.ListAll(ctx)
}
