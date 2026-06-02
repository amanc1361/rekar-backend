package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/notification/domain"
)

// ── Notification ────────────────────────────────────────────────

type NotificationResponse struct {
	ID          uuid.UUID       `json:"id"`
	UserID      *uuid.UUID      `json:"user_id"`
	Category    string          `json:"category"`
	Type        string          `json:"type"`
	Severity    string          `json:"severity"`
	Title       string          `json:"title"`
	Message     string          `json:"message"`
	RelatedType string          `json:"related_type"`
	RelatedID   *uuid.UUID      `json:"related_id"`
	ActionURL   string          `json:"action_url"`
	ActionLabel string          `json:"action_label"`
	Metadata    json.RawMessage `json:"metadata"`
	IsRead      bool            `json:"is_read"`
	ReadAt      *time.Time      `json:"read_at"`
	CreatedAt   time.Time       `json:"created_at"`
}

func ToNotificationResponse(n *domain.Notification) *NotificationResponse {
	return &NotificationResponse{
		ID: n.ID, UserID: n.UserID,
		Category: string(n.Category), Type: n.Type,
		Severity: string(n.Severity),
		Title:    n.Title, Message: n.Message,
		RelatedType: n.RelatedType, RelatedID: n.RelatedID,
		ActionURL: n.ActionURL, ActionLabel: n.ActionLabel,
		Metadata: n.Metadata,
		IsRead:   n.IsRead, ReadAt: n.ReadAt,
		CreatedAt: n.CreatedAt,
	}
}

type UnreadCountResponse struct {
	Count int `json:"count"`
}

// ── Alert Rule ──────────────────────────────────────────────────

type AlertRuleResponse struct {
	ID          uuid.UUID       `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	RuleType    string          `json:"rule_type"`
	Params      json.RawMessage `json:"params"`
	Schedule    string          `json:"schedule"`
	LastRunAt   *time.Time      `json:"last_run_at"`
	NextRunAt   *time.Time      `json:"next_run_at"`
	IsActive    bool            `json:"is_active"`
	Severity    string          `json:"severity"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func ToAlertRuleResponse(r *domain.AlertRule) *AlertRuleResponse {
	return &AlertRuleResponse{
		ID: r.ID, Name: r.Name, Description: r.Description,
		RuleType: string(r.RuleType), Params: r.Params,
		Schedule:  string(r.Schedule),
		LastRunAt: r.LastRunAt, NextRunAt: r.NextRunAt,
		IsActive: r.IsActive, Severity: string(r.Severity),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// ── Requests ────────────────────────────────────────────────────

type CreateRuleRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	RuleType    string          `json:"rule_type"`
	Params      json.RawMessage `json:"params"`
	Schedule    string          `json:"schedule"`
	IsActive    bool            `json:"is_active"`
	Severity    string          `json:"severity"`
}

func (r *CreateRuleRequest) ToDomain(tenantID, userID uuid.UUID) *domain.CreateAlertRuleInput {
	return &domain.CreateAlertRuleInput{
		TenantID: tenantID,
		Name:     r.Name, Description: r.Description,
		RuleType:  domain.RuleType(r.RuleType),
		Params:    r.Params,
		Schedule:  domain.Schedule(r.Schedule),
		IsActive:  r.IsActive,
		Severity:  domain.Severity(r.Severity),
		CreatedBy: userID,
	}
}

type UpdateRuleRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Params      json.RawMessage `json:"params"`
	Schedule    string          `json:"schedule"`
	IsActive    bool            `json:"is_active"`
	Severity    string          `json:"severity"`
}

func (r *UpdateRuleRequest) ToDomain() *domain.UpdateAlertRuleInput {
	return &domain.UpdateAlertRuleInput{
		Name: r.Name, Description: r.Description,
		Params:   r.Params,
		Schedule: domain.Schedule(r.Schedule),
		IsActive: r.IsActive,
		Severity: domain.Severity(r.Severity),
	}
}

type EngineRunResponse struct {
	RulesEvaluated       int      `json:"rules_evaluated"`
	NotificationsCreated int      `json:"notifications_created"`
	Errors               []string `json:"errors"`
}
