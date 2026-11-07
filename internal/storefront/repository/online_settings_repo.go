package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
)

type storefrontSettingsRepo struct {
	db *pgxpool.Pool
}

func NewStorefrontSettingsRepo(db *pgxpool.Pool) domain.StorefrontSettingsRepository {
	return &storefrontSettingsRepo{db: db}
}

// ─── ستون‌ها ──────────────────────────────────────────────────────

const settingsCols = `
	tenant_id, is_enabled,
	COALESCE(display_name, ''), COALESCE(tagline, ''), COALESCE(description, ''),
	COALESCE(logo_url, ''), COALESCE(cover_url, ''), COALESCE(theme_color, '#15803d'), COALESCE(template_key, 'classic'),
	COALESCE(contact_phone, ''), COALESCE(contact_email, ''), COALESCE(address, ''),
	COALESCE(instagram_handle, ''), COALESCE(telegram_handle, ''),
	currency_label, min_order_amount, allow_guest_checkout,
	COALESCE(delivery_note, ''),
	cash_on_delivery, online_payment,
	COALESCE(meta_title, ''), COALESCE(meta_description, ''),
	COALESCE(navigation_items, '[]'::jsonb), COALESCE(footer_text, ''), show_contact_in_footer, seo_indexable,
	updated_at, updated_by`

func scanSettings(row pgx.Row) (*domain.StorefrontSettings, error) {
	s := &domain.StorefrontSettings{}
	var navigationJSON []byte
	err := row.Scan(
		&s.TenantID, &s.IsEnabled,
		&s.DisplayName, &s.Tagline, &s.Description,
		&s.LogoURL, &s.CoverURL, &s.ThemeColor, &s.TemplateKey,
		&s.ContactPhone, &s.ContactEmail, &s.Address,
		&s.InstagramHandle, &s.TelegramHandle,
		&s.CurrencyLabel, &s.MinOrderAmount, &s.AllowGuestCheckout,
		&s.DeliveryNote,
		&s.CashOnDelivery, &s.OnlinePayment,
		&s.MetaTitle, &s.MetaDescription,
		&navigationJSON, &s.FooterText, &s.ShowContactInFooter, &s.SEOIndexable,
		&s.UpdatedAt, &s.UpdatedBy,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(navigationJSON, &s.NavigationItems); err != nil {
		return nil, err
	}
	return s, nil
}

// ─── GetByTenant ──────────────────────────────────────────────────

func (r *storefrontSettingsRepo) GetByTenant(
	ctx context.Context, tenantID uuid.UUID,
) (*domain.StorefrontSettings, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+settingsCols+` FROM storefront_settings WHERE tenant_id = $1`,
		tenantID,
	)
	s, err := scanSettings(row)
	if errors.Is(err, pgx.ErrNoRows) {
		// اگر نبود، یک default برمی‌گردانیم — برای راحتی API
		return &domain.StorefrontSettings{
			TenantID:            tenantID,
			IsEnabled:           false,
			ThemeColor:          "#15803d",
			TemplateKey:         domain.DefaultStorefrontTemplateKey,
			CurrencyLabel:       "تومان",
			AllowGuestCheckout:  true,
			CashOnDelivery:      true,
			ShowContactInFooter: true,
			SEOIndexable:        true,
		}, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

// ─── GetBySubdomain ───────────────────────────────────────────────
//
// public endpoint از این استفاده می‌کند — اول tenant را با subdomain
// resolve می‌کند، سپس settings آن را بارگذاری می‌کند.
func (r *storefrontSettingsRepo) GetBySubdomain(
	ctx context.Context, subdomain string,
) (*domain.StorefrontSettings, uuid.UUID, error) {
	var tenantID uuid.UUID
	err := r.db.QueryRow(ctx,
		`SELECT id FROM tenants WHERE subdomain = $1 AND is_active = TRUE`,
		subdomain,
	).Scan(&tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, uuid.Nil, apperror.New("STOREFRONT_NOT_FOUND",
			"فروشگاهی با این آدرس یافت نشد", 404)
	}
	if err != nil {
		return nil, uuid.Nil, apperror.ErrInternal.Wrap(err)
	}

	s, err := r.GetByTenant(ctx, tenantID)
	if err != nil {
		return nil, uuid.Nil, err
	}
	if !s.IsEnabled {
		return nil, uuid.Nil, apperror.New("STOREFRONT_DISABLED",
			"این فروشگاه در حال حاضر بسته است", 403)
	}
	return s, tenantID, nil
}

// ─── Upsert ───────────────────────────────────────────────────────

func (r *storefrontSettingsRepo) Upsert(
	ctx context.Context, s *domain.StorefrontSettings,
) error {
	if s.TemplateKey == "" {
		s.TemplateKey = domain.DefaultStorefrontTemplateKey
	}
	navigationJSON, err := json.Marshal(s.NavigationItems)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO storefront_settings (
			tenant_id, is_enabled,
			display_name, tagline, description,
			logo_url, cover_url, theme_color, template_key,
			contact_phone, contact_email, address,
			instagram_handle, telegram_handle,
			currency_label, min_order_amount, allow_guest_checkout,
			delivery_note,
			cash_on_delivery, online_payment,
			meta_title, meta_description,
			navigation_items, footer_text, show_contact_in_footer, seo_indexable,
			updated_by
		) VALUES (
			$1, $2,
			NULLIF($3, ''), NULLIF($4, ''), NULLIF($5, ''),
			NULLIF($6, ''), NULLIF($7, ''), $8, $9,
			NULLIF($10, ''), NULLIF($11, ''), NULLIF($12, ''),
			NULLIF($13, ''), NULLIF($14, ''),
			$15, $16, $17,
			NULLIF($18, ''),
			$19, $20,
			NULLIF($21, ''), NULLIF($22, ''),
			$23, NULLIF($24, ''), $25, $26,
			$27
		)
		ON CONFLICT (tenant_id) DO UPDATE SET
			is_enabled = EXCLUDED.is_enabled,
			display_name = EXCLUDED.display_name,
			tagline = EXCLUDED.tagline,
			description = EXCLUDED.description,
			logo_url = EXCLUDED.logo_url,
			cover_url = EXCLUDED.cover_url,
			theme_color = EXCLUDED.theme_color,
			template_key = EXCLUDED.template_key,
			contact_phone = EXCLUDED.contact_phone,
			contact_email = EXCLUDED.contact_email,
			address = EXCLUDED.address,
			instagram_handle = EXCLUDED.instagram_handle,
			telegram_handle = EXCLUDED.telegram_handle,
			currency_label = EXCLUDED.currency_label,
			min_order_amount = EXCLUDED.min_order_amount,
			allow_guest_checkout = EXCLUDED.allow_guest_checkout,
			delivery_note = EXCLUDED.delivery_note,
			cash_on_delivery = EXCLUDED.cash_on_delivery,
			online_payment = EXCLUDED.online_payment,
			meta_title = EXCLUDED.meta_title,
			meta_description = EXCLUDED.meta_description,
			navigation_items = EXCLUDED.navigation_items,
			footer_text = EXCLUDED.footer_text,
			show_contact_in_footer = EXCLUDED.show_contact_in_footer,
			seo_indexable = EXCLUDED.seo_indexable,
			updated_at = NOW(),
			updated_by = EXCLUDED.updated_by`,
		s.TenantID, s.IsEnabled,
		s.DisplayName, s.Tagline, s.Description,
		s.LogoURL, s.CoverURL, s.ThemeColor, s.TemplateKey,
		s.ContactPhone, s.ContactEmail, s.Address,
		s.InstagramHandle, s.TelegramHandle,
		s.CurrencyLabel, s.MinOrderAmount, s.AllowGuestCheckout,
		s.DeliveryNote,
		s.CashOnDelivery, s.OnlinePayment,
		s.MetaTitle, s.MetaDescription,
		navigationJSON, s.FooterText, s.ShowContactInFooter, s.SEOIndexable,
		s.UpdatedBy,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}
