package shop

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/google/uuid"
)

func archiveJPEG(t *testing.T) []byte {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 8; x++ {
			picture.Set(x, y, color.RGBA{R: 20, G: 90, B: 160, A: 255})
		}
	}
	var output bytes.Buffer
	if err := jpeg.Encode(&output, picture, nil); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func validArchiveBytes(t *testing.T, extra bool, badHash bool) []byte {
	t.Helper()
	id := uuid.New()
	asset := archiveJPEG(t)
	media := ArchiveMedia{SourceID: id, OriginalName: "hero.jpg", AltText: "تصویر", Width: 8, Height: 6, SizeBytes: int64(len(asset)), Variants: map[string]ArchiveVariant{}}
	for _, variant := range archiveVariantNames {
		assetPath := "media/" + id.String() + "/" + variant + ".jpg"
		hash := sha256Hex(asset)
		if badHash && variant == "large" {
			hash = "0000000000000000000000000000000000000000000000000000000000000000"
		}
		media.Variants[variant] = ArchiveVariant{Path: assetPath, SHA256: hash, SourceURL: "https://cdn.example.test/" + variant + ".jpg"}
	}
	manifest, _ := json.Marshal(StorefrontArchiveManifest{SchemaVersion: 1, Kind: storefrontArchiveKind, Media: []ArchiveMedia{media}})
	bundle := validStorefrontBundle()
	bundle.Pages[0].Blocks = []PageBlock{{ID: "hero", Kind: "image", ImageURL: archiveToken(id, "large")}}
	bundleRaw, _ := json.Marshal(bundle)
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	write := func(name string, data []byte) {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	write("archive.json", manifest)
	write("bundle.json", bundleRaw)
	for _, variant := range archiveVariantNames {
		write(media.Variants[variant].Path, asset)
	}
	if extra {
		write("unexpected.txt", []byte("no"))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestParseStorefrontArchiveValidatesHashesAndExtraFiles(t *testing.T) {
	parsed, err := parseStorefrontArchive(validArchiveBytes(t, false, false))
	if err != nil || len(parsed.Manifest.Media) != 1 || len(parsed.Files) != 5 {
		t.Fatalf("parsed=%+v err=%v", parsed, err)
	}
	if _, err := parseStorefrontArchive(validArchiveBytes(t, false, true)); err == nil {
		t.Fatal("invalid media hash must be rejected")
	}
	if _, err := parseStorefrontArchive(validArchiveBytes(t, true, false)); err == nil {
		t.Fatal("unknown archive file must be rejected")
	}
}

func TestDestinationMediaIDIsTenantScopedAndStable(t *testing.T) {
	source, tenantA, tenantB := uuid.New(), uuid.New(), uuid.New()
	if destinationMediaID(tenantA, source) != destinationMediaID(tenantA, source) {
		t.Fatal("destination media id must be stable")
	}
	if destinationMediaID(tenantA, source) == destinationMediaID(tenantB, source) {
		t.Fatal("destination media id must be tenant scoped")
	}
}
