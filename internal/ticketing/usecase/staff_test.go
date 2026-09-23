package usecase

import (
	"testing"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

func TestIsStaffFor(t *testing.T) {
	agent := uuid.New()
	manager := uuid.New()
	requester := uuid.New()
	admin := uuid.New()

	internal := &domain.Ticket{Scope: domain.ScopeInternal, RequesterID: requester, AssigneeID: &agent}
	platform := &domain.Ticket{Scope: domain.ScopePlatform, RequesterID: requester}

	cases := []struct {
		name   string
		ticket *domain.Ticket
		actor  Actor
		want   bool
	}{
		{"کارشناس مسئولِ تیکت داخلی", internal, Actor{UserID: agent, Kind: domain.ActorUser}, true},
		{"مدیر شرکت در تیکت داخلی", internal, Actor{UserID: manager, Kind: domain.ActorUser, ManageAll: true}, true},
		{"درخواست‌دهنده کارشناس نیست", internal, Actor{UserID: requester, Kind: domain.ActorUser}, false},
		{"ادمین سامانه در تیکت پلتفرمی", platform, Actor{UserID: admin, AdminID: &admin, Kind: domain.ActorPlatformAdmin}, true},
		// مهم: مدیر شرکت نباید یادداشت داخلی پشتیبانی ریکار را ببیند
		{"مدیر شرکت در تیکت پلتفرمی کارشناس نیست", platform, Actor{UserID: manager, Kind: domain.ActorUser, ManageAll: true}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isStaffFor(c.ticket, c.actor); got != c.want {
				t.Errorf("isStaffFor = %v، انتظار %v", got, c.want)
			}
		})
	}
}
