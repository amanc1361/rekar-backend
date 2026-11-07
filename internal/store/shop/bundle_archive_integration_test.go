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

func TestBundleArchiveMovesReferencedMediaAndIsIdempotent(t *testing.T) {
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
	phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
	var userID, sourceTenant, targetTenant uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO users(phone,full_name,password_hash) VALUES($1,'archive integration','x') RETURNING id`, phone).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('archive source',$1,$2) RETURNING id`, "archivesrc"+uuid.NewString()[:8], userID).Scan(&sourceTenant); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('archive target',$1,$2) RETURNING id`, "archivedst"+uuid.NewString()[:8], userID).Scan(&targetTenant); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, sourceTenant, targetTenant)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	}()
	files, err := storage.NewLocal(t.TempDir(), "https://cdn.example.test")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	svc.SetStorage(files)
	picture := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 64; x++ {
			picture.Set(x, y, color.RGBA{R: 30, G: 120, B: 210, A: 255})
		}
	}
	var original bytes.Buffer
	if err := png.Encode(&original, picture); err != nil {
		t.Fatal(err)
	}
	media, err := svc.UploadMedia(ctx, sourceTenant, userID, "hero.png", "تصویر اصلی", int64(original.Len()), bytes.NewReader(original.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	page := PagePackage{SchemaVersion: 1, Slug: "archive-page", Title: "صفحه بسته", Blocks: []PageBlock{{ID: "hero", Kind: "image", Title: "تصویر", ImageURL: media.LargeURL}}}
	pageRaw, _ := json.Marshal(page)
	if _, err := svc.SavePage(ctx, sourceTenant, userID, pageRaw); err != nil {
		t.Fatal(err)
	}
	archive, err := svc.ExportBundleArchive(ctx, sourceTenant)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := svc.PreviewBundleArchive(ctx, targetTenant, archive)
	if err != nil || !preview.SafeToImport || preview.MediaCreates != 1 || preview.Creates != 1 {
		t.Fatalf("preview=%+v err=%v", preview, err)
	}
	result, err := svc.ImportBundleArchive(ctx, targetTenant, userID, archive)
	if err != nil || result.Media != 1 || result.Pages != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	importedMedia, err := svc.ListMedia(ctx, targetTenant)
	if err != nil || len(importedMedia) != 1 || importedMedia[0].LargeURL == media.LargeURL {
		t.Fatalf("imported media=%+v err=%v", importedMedia, err)
	}
	pages, err := svc.ListPages(ctx, targetTenant)
	if err != nil || len(pages) != 1 || pages[0].Package.Blocks[0].ImageURL != importedMedia[0].LargeURL || pages[0].IsPublished {
		t.Fatalf("imported pages=%+v err=%v", pages, err)
	}
	preview, err = svc.PreviewBundleArchive(ctx, targetTenant, archive)
	if err != nil || !preview.SafeToImport || preview.MediaUnchanged != 1 || preview.Unchanged != 1 {
		t.Fatalf("repeat preview=%+v err=%v", preview, err)
	}
	result, err = svc.ImportBundleArchive(ctx, targetTenant, userID, archive)
	if err != nil || result.Media != 0 || result.Pages != 0 {
		t.Fatalf("repeat import must be no-op result=%+v err=%v", result, err)
	}
}
