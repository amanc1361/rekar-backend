package invoicing

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"strings"
	"testing"
)

func pdfFixture() []byte { return []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n%%EOF\n") }
func pngFixture(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func officeFixture(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, data := range entries {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestAttachmentContentValidation(t *testing.T) {
	docx := map[string]string{"[Content_Types].xml": `<Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`, "word/document.xml": "<document/>"}
	xlsx := map[string]string{"[Content_Types].xml": `<Types><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`, "xl/workbook.xml": "<workbook/>"}
	for _, tc := range []struct {
		name  string
		data  []byte
		valid bool
	}{
		{"invoice.PDF", pdfFixture(), true}, {"تصویر.png", pngFixture(t), true}, {"invoice.docx", officeFixture(t, docx), true}, {"invoice.xlsx", officeFixture(t, xlsx), true},
		{"invoice.pdf", []byte("<html><script>alert(1)</script></html>"), false}, {"invoice.pdf", []byte("%PDF-1.4 broken"), false},
		{"invoice.png", []byte("\x89PNG\r\n\x1a\ninvalid"), false}, {"invoice.exe", pdfFixture(), false}, {"invoice.svg", []byte("<svg/>"), false},
		{"invoice.doc", []byte{0xd0, 0xcf, 0x11, 0xe0}, false}, {"invoice.xls", []byte("binary"), false},
		{"a\r\n.png", pngFixture(t), false}, {"a:.pdf", pdfFixture(), false}, {"../invoice.pdf", pdfFixture(), false},
		{"invoice.docx", officeFixture(t, map[string]string{"payload.exe": "payload"}), false}, {"invoice.xlsx", officeFixture(t, docx), false},
		{"invoice.docx", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := validateAttachment(tc.name, tc.data)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
	docx["word/vbaProject.bin"] = "macro"
	if _, err := validateAttachment("macro.docx", officeFixture(t, docx)); err == nil {
		t.Fatal("macro accepted")
	}
	delete(docx, "word/vbaProject.bin")
	docx["../escape"] = "payload"
	if _, err := validateAttachment("traversal.docx", officeFixture(t, docx)); err == nil {
		t.Fatal("archive traversal accepted")
	}
}
func TestAttachmentRejectsImageAndZipBombs(t *testing.T) {
	data := append([]byte(nil), pngFixture(t)...)
	binary.BigEndian.PutUint32(data[16:20], 100000)
	binary.BigEndian.PutUint32(data[20:24], 100000)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if _, err := validateAttachment("large.png", data); err == nil {
		t.Fatal("huge dimensions accepted")
	}
	data = officeFixture(t, map[string]string{"bomb.xml": strings.Repeat("0", maxOfficeExpandedBytes+1)})
	if _, err := validateAttachment("bomb.docx", data); err == nil {
		t.Fatal("zip bomb accepted")
	}
}
