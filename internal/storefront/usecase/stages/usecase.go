// Package stages — مراحل کار قابل‌تعریف + تغییر مرحله + پیامک به مشتری.
package stages

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/saas-accounting/backend/pkg/sms"
)

// ShopNameResolver — نام فروشگاه برای قالب پیامک ({shop})
type ShopNameResolver interface {
	ShopName(ctx context.Context, tenantID uuid.UUID) string
}

type UseCase struct {
	stages domain.OrderStageRepository
	sms    sms.Sender       // nil-safe
	shop   ShopNameResolver // nil-safe
}

func NewUseCase(stages domain.OrderStageRepository, sender sms.Sender, shop ShopNameResolver) *UseCase {
	return &UseCase{stages: stages, sms: sender, shop: shop}
}

func (uc *UseCase) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.OrderStage, error) {
	return uc.stages.List(ctx, tenantID, activeOnly)
}

func (uc *UseCase) Replace(ctx context.Context, tenantID uuid.UUID, in []domain.OrderStageInput) ([]*domain.OrderStage, error) {
	seen := map[string]bool{}
	for i := range in {
		in[i].Name = strings.TrimSpace(in[i].Name)
		if in[i].Name == "" {
			continue
		}
		if seen[in[i].Name] {
			return nil, apperror.New("INVALID_INPUT", "نام مرحله تکراری است: "+in[i].Name, 400)
		}
		seen[in[i].Name] = true
		switch in[i].Color {
		case "gray", "blue", "amber", "green", "red", "purple", "":
		default:
			in[i].Color = "gray"
		}
	}
	return uc.stages.Replace(ctx, tenantID, in)
}

// Presets — قالب‌های آماده برای شروع سریع
func Presets() map[string][]domain.OrderStageInput {
	return map[string][]domain.OrderStageInput{
		"print": {
			{Name: "دریافت سفارش", Color: "gray", NotifySMS: true, SMSText: "سفارش {order} شما ثبت شد. {shop}"},
			{Name: "طراحی", Color: "blue"},
			{Name: "چاپ", Color: "amber"},
			{Name: "لمینت / برش", Color: "purple"},
			{Name: "آماده‌ی تحویل", Color: "green", IsFinal: true, NotifySMS: true, SMSText: "{name} عزیز، سفارش {order} شما آماده است. {shop}"},
		},
		"service": {
			{Name: "پذیرش", Color: "gray", NotifySMS: true, SMSText: "سفارش {order} شما پذیرش شد. {shop}"},
			{Name: "در حال انجام", Color: "blue"},
			{Name: "آماده", Color: "green", IsFinal: true, NotifySMS: true, SMSText: "{name} عزیز، کار شما ({order}) آماده است. {shop}"},
		},
		"manufacturing": {
			{Name: "برنامه‌ریزی", Color: "gray"},
			{Name: "تولید", Color: "blue"},
			{Name: "کنترل کیفیت", Color: "amber"},
			{Name: "آماده‌ی تحویل", Color: "green", IsFinal: true, NotifySMS: true, SMSText: "سفارش {order} شما آماده‌ی تحویل است. {shop}"},
		},
	}
}

type ChangeInput struct {
	TenantID uuid.UUID
	RefType  domain.StageRefType
	RefID    uuid.UUID
	StageID  *uuid.UUID // nil = برداشتن مرحله
	Note     string
	UserID   *uuid.UUID
	SendSMS  *bool // nil = طبق تنظیم مرحله؛ true/false = override
}

type ChangeResult struct {
	Stage   *domain.OrderStage
	SMSSent bool
	SMSErr  string
}

// Change — تغییر مرحله + تاریخچه + پیامک (اگر مرحله notify_sms دارد)
func (uc *UseCase) Change(ctx context.Context, in ChangeInput) (*ChangeResult, error) {
	res := &ChangeResult{}
	var stage *domain.OrderStage
	if in.StageID != nil {
		s, err := uc.stages.GetByID(ctx, in.TenantID, *in.StageID)
		if err != nil {
			return nil, err
		}
		stage = s
		res.Stage = s
	}
	if err := uc.stages.SetRefStage(ctx, in.TenantID, in.RefType, in.RefID, in.StageID); err != nil {
		return nil, err
	}

	// پیامک
	shouldSMS := stage != nil && stage.NotifySMS
	if in.SendSMS != nil {
		shouldSMS = *in.SendSMS && stage != nil
	}
	if shouldSMS && uc.sms != nil {
		phone, number, name, err := uc.stages.RefContact(ctx, in.TenantID, in.RefType, in.RefID)
		if err == nil && strings.TrimSpace(phone) != "" {
			shopName := ""
			if uc.shop != nil {
				shopName = uc.shop.ShopName(ctx, in.TenantID)
			}
			text := renderSMS(stage.SMSText, stage.Name, number, name, shopName)
			if err := uc.sms.SendText(ctx, phone, text); err != nil {
				res.SMSErr = err.Error()
				slog.Warn("stage sms failed", slog.String("phone", phone), slog.String("err", err.Error()))
			} else {
				res.SMSSent = true
			}
		}
	}

	stageName := ""
	if stage != nil {
		stageName = stage.Name
	}
	_ = uc.stages.AddHistory(ctx, &domain.StageHistoryEntry{
		TenantID: in.TenantID, RefType: in.RefType, RefID: in.RefID,
		StageID: in.StageID, StageName: stageName, Note: strings.TrimSpace(in.Note),
		SMSSent: res.SMSSent, ChangedBy: in.UserID,
	})
	return res, nil
}

func (uc *UseCase) History(ctx context.Context, tenantID uuid.UUID, ref domain.StageRefType, refID uuid.UUID) ([]*domain.StageHistoryEntry, error) {
	return uc.stages.History(ctx, tenantID, ref, refID)
}

func (uc *UseCase) Board(ctx context.Context, tenantID uuid.UUID) ([]*domain.OrderStage, map[uuid.UUID]int, error) {
	stages, err := uc.stages.List(ctx, tenantID, true)
	if err != nil {
		return nil, nil, err
	}
	counts, err := uc.stages.CountByStage(ctx, tenantID)
	if err != nil {
		return nil, nil, err
	}
	return stages, counts, nil
}

func renderSMS(tpl, stage, number, name, shop string) string {
	if strings.TrimSpace(tpl) == "" {
		tpl = "سفارش {order} شما وارد مرحله‌ی «{stage}» شد. {shop}"
	}
	r := strings.NewReplacer("{order}", number, "{stage}", stage, "{name}", name, "{shop}", shop)
	out := strings.TrimSpace(r.Replace(tpl))
	// حداکثر طول معقول پیامک فارسی
	if rs := []rune(out); len(rs) > 300 {
		out = string(rs[:300])
	}
	return out
}
