package shop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const customerSessionTTL = 30 * 24 * time.Hour

type CustomerAddress struct {
	Province   string `json:"province"`
	City       string `json:"city"`
	Address    string `json:"address"`
	PostalCode string `json:"postal_code"`
}

type CustomerProfile struct {
	Mobile       string            `json:"mobile"`
	CustomerName string            `json:"customer_name"`
	Email        string            `json:"email"`
	Addresses    []CustomerAddress `json:"addresses"`
}

func customerSessionHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (s *Service) CreateCustomerSession(ctx context.Context, subdomain, mobile, code string) (string, time.Time, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return "", time.Time{}, err
	}
	mobile = normMobile(mobile)
	if !mobileRe.MatchString(mobile) {
		return "", time.Time{}, rule("ORDER_MOBILE", "شماره‌ی موبایل معتبر نیست")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", time.Time{}, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx)
	if err := s.consumeOTP(ctx, tx, tenantID, mobile, code); err != nil {
		return "", time.Time{}, err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", time.Time{}, apperror.ErrInternal.Wrap(err)
	}
	secret := "rcs_" + hex.EncodeToString(random)
	expires := time.Now().Add(customerSessionTTL)
	if _, err := tx.Exec(ctx, `INSERT INTO storefront_customer_sessions (tenant_id,mobile,token_hash,expires_at) VALUES ($1,$2,$3,$4)`, tenantID, mobile, customerSessionHash(secret), expires); err != nil {
		return "", time.Time{}, apperror.ErrInternal.Wrap(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", time.Time{}, apperror.ErrInternal.Wrap(err)
	}
	return secret, expires, nil
}

func (s *Service) customerSession(ctx context.Context, subdomain, secret string) (string, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return "", err
	}
	if len(secret) < 20 {
		return "", apperror.New("CUSTOMER_UNAUTHORIZED", "نشست مشتری معتبر نیست", 401)
	}
	var mobile string
	err = s.db.QueryRow(ctx, `UPDATE storefront_customer_sessions SET last_used_at=NOW() WHERE tenant_id=$1 AND token_hash=$2 AND revoked_at IS NULL AND expires_at>NOW() RETURNING mobile`, tenantID, customerSessionHash(secret)).Scan(&mobile)
	if err == pgx.ErrNoRows {
		return "", apperror.New("CUSTOMER_UNAUTHORIZED", "نشست مشتری معتبر نیست یا منقضی شده است", 401)
	}
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return mobile, nil
}

func (s *Service) RevokeCustomerSession(ctx context.Context, subdomain, secret string) error {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `UPDATE storefront_customer_sessions SET revoked_at=COALESCE(revoked_at,NOW()) WHERE tenant_id=$1 AND token_hash=$2`, tenantID, customerSessionHash(secret))
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (s *Service) CustomerOrders(ctx context.Context, subdomain, secret string) ([]*Order, error) {
	mobile, err := s.customerSession(ctx, subdomain, secret)
	if err != nil {
		return nil, err
	}
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT `+orderCols+` FROM shop_orders WHERE tenant_id=$1 AND mobile=$2 ORDER BY created_at DESC LIMIT 100`, tenantID, mobile)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	orders := make([]*Order, 0)
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		orders = append(orders, order)
	}
	return orders, rows.Err()
}

func (s *Service) CustomerProfile(ctx context.Context, subdomain, secret string) (*CustomerProfile, error) {
	mobile, err := s.customerSession(ctx, subdomain, secret)
	if err != nil {
		return nil, err
	}
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT customer_name,email,province,city,address,postal_code FROM shop_orders WHERE tenant_id=$1 AND mobile=$2 ORDER BY created_at DESC LIMIT 20`, tenantID, mobile)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	profile := &CustomerProfile{Mobile: mobile, Addresses: []CustomerAddress{}}
	seen := map[string]bool{}
	for rows.Next() {
		var name, email string
		var address CustomerAddress
		if err := rows.Scan(&name, &email, &address.Province, &address.City, &address.Address, &address.PostalCode); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if profile.CustomerName == "" {
			profile.CustomerName, profile.Email = name, email
		}
		key := address.Province + "\x00" + address.City + "\x00" + address.Address + "\x00" + address.PostalCode
		if address.Address != "" && !seen[key] {
			seen[key] = true
			profile.Addresses = append(profile.Addresses, address)
		}
	}
	return profile, rows.Err()
}
