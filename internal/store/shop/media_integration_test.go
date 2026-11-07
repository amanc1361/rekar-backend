package shop

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/pkg/storage"
)

func TestStorefrontMediaUploadReferenceProtectionAndDelete(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var userID, tenantID uuid.UUID
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	if err := db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,'media integration','x') RETURNING id`, phone).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('media test',$1,$2) RETURNING id`, "media"+uuid.NewString()[:8], userID).Scan(&tenantID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()
	files, err := storage.NewLocal(t.TempDir(), "https://cdn.example.test")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	svc.SetStorage(files)
	picture := image.NewRGBA(image.Rect(0, 0, 640, 480))
	for y := 0; y < 480; y++ {
		for x := 0; x < 640; x++ {
			picture.Set(x, y, color.RGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := png.Encode(&raw, picture); err != nil {
		t.Fatal(err)
	}
	item, err := svc.UploadMedia(ctx, tenantID, userID, "../banner.png", "بنر فروشگاه", int64(raw.Len()), bytes.NewReader(raw.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if item.OriginalName != "banner.png" || len(item.StorageKeys) != 3 || item.LargeURL == "" || item.Width != 640 || item.Height != 480 {
		t.Fatalf("unexpected media: %+v", item)
	}
	listed, err := svc.ListMedia(ctx, tenantID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("listed=%+v err=%v", listed, err)
	}
	updated, err := svc.UpdateMediaAlt(ctx, tenantID, item.ID, "تصویر معرفی")
	if err != nil || updated.AltText != "تصویر معرفی" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	pkg := PagePackage{SchemaVersion: 1, Slug: "media-page", Title: "رسانه", Blocks: []PageBlock{{ID: "hero", Kind: "image", Title: "تصویر معرفی", ImageURL: item.LargeURL}}}
	manifest, _ := json.Marshal(pkg)
	page, err := svc.SavePage(ctx, tenantID, userID, manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteMedia(ctx, tenantID, item.ID); err == nil {
		t.Fatal("media referenced by a draft page must not be deleted")
	}
	if err := svc.DeletePage(ctx, tenantID, page.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteMedia(ctx, tenantID, item.ID); err != nil {
		t.Fatal(err)
	}
	listed, err = svc.ListMedia(ctx, tenantID)
	if err != nil || len(listed) != 0 {
		t.Fatalf("media not deleted: %+v err=%v", listed, err)
	}
}
