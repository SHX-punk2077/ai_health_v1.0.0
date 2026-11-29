package service

import (
	"context"

	"ai_health/internal/dto/response"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
)

// OnlineQuotaLimit 是问安在线咨询的终身累计上限（产品冻结值）。
const OnlineQuotaLimit = 3

// OnlineQuota 是在线额度门禁依赖的最小接口；nil 表示未启用产品额度门禁（测试/旧路径）。
type OnlineQuota interface {
	Reserve(ctx context.Context, uid uint64) (bool, error)
	Release(ctx context.Context, uid uint64) error
	Status(ctx context.Context, uid uint64) (used int, remaining int, err error)
}

// OnlineQuotaService 用 sys_user.online_deepseek_used 持久化终身累计次数。
// 计数不按日/月重置；离线问答不经过这里。
type OnlineQuotaService struct {
	users *repository.UserRepo
}

func NewOnlineQuotaService(users *repository.UserRepo) *OnlineQuotaService {
	return &OnlineQuotaService{users: users}
}

// Reserve 原子预占一次额度。已满返回 (false,nil)；用户不存在返回认证错误。
func (s *OnlineQuotaService) Reserve(ctx context.Context, uid uint64) (bool, error) {
	ok, err := s.users.ReserveOnlineQuota(ctx, uid, OnlineQuotaLimit)
	if err != nil {
		return false, errcode.ErrInternal.WithDetail("reserve online quota: %v", err)
	}
	if ok {
		return true, nil
	}
	user, lookupErr := s.users.GetByID(ctx, uid)
	if lookupErr != nil {
		return false, errcode.ErrInternal.WithDetail("check user: %v", lookupErr)
	}
	if user == nil {
		return false, errcode.ErrUnauthorized
	}
	return false, nil
}

// Release 仅用于“确认尚未发出 HTTP”的预占回滚。
func (s *OnlineQuotaService) Release(ctx context.Context, uid uint64) error {
	return s.users.ReleaseOnlineQuota(ctx, uid)
}

// Status 返回已用/剩余次数；用户不存在返回认证错误。
func (s *OnlineQuotaService) Status(ctx context.Context, uid uint64) (int, int, error) {
	user, err := s.users.GetByID(ctx, uid)
	if err != nil {
		return 0, 0, errcode.ErrInternal.WithDetail("get user: %v", err)
	}
	if user == nil {
		return 0, 0, errcode.ErrUnauthorized
	}
	used := int(user.OnlineDeepSeekUsed)
	if used < 0 {
		used = 0
	}
	if used > OnlineQuotaLimit {
		used = OnlineQuotaLimit
	}
	return used, OnlineQuotaLimit - used, nil
}

// OnlineQuotaResponse 组装 API 响应；allowed 由调用方结合 AI 开关给出。
func (s *OnlineQuotaService) OnlineQuotaResponse(ctx context.Context, uid uint64, allowed bool) (*response.OnlineQuota, error) {
	used, remaining, err := s.Status(ctx, uid)
	if err != nil {
		return nil, err
	}
	return &response.OnlineQuota{
		Total:     OnlineQuotaLimit,
		Used:      used,
		Remaining: remaining,
		Allowed:   allowed && remaining > 0,
	}, nil
}
