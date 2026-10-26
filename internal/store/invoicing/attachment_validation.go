package invoicing

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/upload"
	_ "golang.org/x/image/webp"
)

// Images are decoded by the browser only after bounded server-side validation.
const maxAttachmentPixels = 16_000_000
const maxOfficeExpandedBytes = 20 << 20

func validateAttachment(name string, data []byte) (string, error) {
	invalid := func() (string, error) {
		return "", apperror.New("INVALID_FILE_CONTENT", "محتوای فایل معتبر یا سازگار با پسوند آن نیست", 400)
	}
	if name == "" || utf8.RuneCountInString(name) > 255 || strings.TrimSpace(name) != name || strings.ContainsAny(name, "/\\:") || strings.ContainsFunc(name, unicode.IsControl) {
		return "", apperror.New("INVALID_FILE_NAME", "نام فایل نامعتبر است", 400)
	}
	ext := strings.ToLower(path.Ext(name))
	if ext == ".doc" || ext == ".xls" {
		return "", apperror.New("INVALID_FILE_TYPE", "فایل‌های قدیمی DOC و XLS مجاز نیستند؛ از PDF، DOCX یا XLSX استفاده کنید", 400)
	}
	contentType, err := upload.Validate(name, data)
	if err != nil {
		return "", err
	}
	switch ext {
	case ".jpg", ".jpeg", ".png", ".webp":
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return invalid()
		}
		if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width) > maxAttachmentPixels/int64(cfg.Height) {
			return "", apperror.New("IMAGE_TOO_LARGE", "ابعاد تصویر بیش از ۱۶ میلیون پیکسل است", 400)
		}
		if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
			return invalid()
		}
	case ".pdf":
		// Signature and a complete trailer; preview uses PDF.js canvas, never PDF scripts.
		tail := data
		if len(tail) > 4096 {
			tail = tail[len(tail)-4096:]
		}
		if !bytes.HasPrefix(data, []byte("%PDF-")) || !bytes.Contains(tail, []byte("%%EOF")) {
			return invalid()
		}
	case ".docx", ".xlsx":
		if err := validateOfficePackage(data, ext); err != nil {
			return invalid()
		}
	default:
		return "", apperror.New("INVALID_FILE_TYPE", "نوع فایل مجاز نیست", 400)
	}
	return contentType, nil
}

func validateOfficePackage(data []byte, ext string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if len(zr.File) > 1024 {
		return fmt.Errorf("too many archive entries")
	}
	main, wantType := "word/document.xml", "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	if ext == ".xlsx" {
		main, wantType = "xl/workbook.xml", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"
	}
	seen := map[string]bool{}
	var total uint64
	validManifest := false
	for _, f := range zr.File {
		lower := strings.ToLower(f.Name)
		if seen[f.Name] || strings.HasPrefix(f.Name, "/") || path.Clean(f.Name) != strings.TrimSuffix(f.Name, "/") || strings.ContainsAny(f.Name, "\\:") || strings.HasPrefix(f.Name, "../") || f.Flags&1 != 0 {
			return fmt.Errorf("invalid archive entry")
		}
		seen[f.Name] = true
		if strings.Contains(lower, "vbaproject") || strings.Contains(lower, "/embeddings/") || strings.Contains(lower, "macroenabled") {
			return fmt.Errorf("active embedded content")
		}
		if f.UncompressedSize64 > maxOfficeExpandedBytes-total {
			return fmt.Errorf("expanded archive too large")
		}
		total += f.UncompressedSize64
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if f.Name == "[Content_Types].xml" {
			b, readErr := io.ReadAll(io.LimitReader(rc, 128<<10))
			rc.Close()
			if readErr != nil || len(b) >= 128<<10 {
				return fmt.Errorf("invalid manifest")
			}
			var manifest struct {
				Overrides []struct {
					PartName    string `xml:"PartName,attr"`
					ContentType string `xml:"ContentType,attr"`
				} `xml:"Override"`
			}
			if err := xml.Unmarshal(b, &manifest); err != nil {
				return err
			}
			for _, o := range manifest.Overrides {
				if strings.Contains(strings.ToLower(o.ContentType), "macroenabled") || strings.Contains(strings.ToLower(o.ContentType), "vbaproject") {
					return fmt.Errorf("macro content")
				}
				if o.PartName == "/"+main && o.ContentType == wantType {
					validManifest = true
				}
			}
		} else {
			_, err = io.Copy(io.Discard, io.LimitReader(rc, int64(f.UncompressedSize64)+1))
			rc.Close()
			if err != nil {
				return err
			}
		}
	}
	if !validManifest || !seen[main] {
		return fmt.Errorf("wrong office package")
	}
	return nil
}
