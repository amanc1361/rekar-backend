// Package imageproc — بهینه‌سازی تصویر هنگام آپلود (pure Go، بدون cgo).
//
// از یک تصویر ورودی (JPEG/PNG/GIF/WebP) سه سایز استاندارد می‌سازد:
//   thumb  200px  — لیست‌ها، سبد خرید، فاکتور
//   card   600px  — کارت محصول در فروشگاه آنلاین
//   large  1600px — صفحه‌ی محصول / zoom
// خروجی JPEG کیفیت ۸۲ (سازگار همه‌جا) با حذف alpha روی پس‌زمینه‌ی سفید.
// تصویر ۵ مگابایتی گوشی → مجموع سه سایز حدود ۲۰۰-۳۰۰ کیلوبایت.
package imageproc

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/gif"
	_ "image/png"
	"io"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type Size struct {
	Name string
	Max  int // بلندترین ضلع
}

var DefaultSizes = []Size{
	{Name: "thumb", Max: 200},
	{Name: "card", Max: 600},
	{Name: "large", Max: 1600},
}

type Variant struct {
	Name   string
	Width  int
	Height int
	Data   []byte
	Type   string // image/jpeg
}

const (
	MaxInputBytes = 15 << 20 // ۱۵ مگابایت
	MaxPixels     = 40_000_000
	Quality       = 82
)

// Process — decode، (در صورت نیاز) حذف alpha، و تولید سایزها.
// اگر تصویر از سایزی کوچک‌تر باشد، بزرگ نمی‌شود (فقط re-encode).
func Process(r io.Reader, sizes []Size) ([]Variant, error) {
	if len(sizes) == 0 {
		sizes = DefaultSizes
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxInputBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	if len(data) > MaxInputBytes {
		return nil, fmt.Errorf("حجم تصویر بیش از ۱۵ مگابایت است")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("فایل تصویر معتبر نیست")
	}
	if cfg.Width*cfg.Height > MaxPixels {
		return nil, fmt.Errorf("ابعاد تصویر بیش از حد مجاز است")
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	// حذف alpha روی سفید (JPEG شفافیت ندارد)
	base := flattenToRGB(src)

	out := make([]Variant, 0, len(sizes))
	for _, s := range sizes {
		w, h := fit(base.Bounds().Dx(), base.Bounds().Dy(), s.Max)
		var dst *image.RGBA
		if w == base.Bounds().Dx() && h == base.Bounds().Dy() {
			dst = base
		} else {
			dst = image.NewRGBA(image.Rect(0, 0, w, h))
			xdraw.CatmullRom.Scale(dst, dst.Bounds(), base, base.Bounds(), xdraw.Over, nil)
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: Quality}); err != nil {
			return nil, fmt.Errorf("encode %s: %w", s.Name, err)
		}
		out = append(out, Variant{Name: s.Name, Width: w, Height: h, Data: buf.Bytes(), Type: "image/jpeg"})
	}
	return out, nil
}

func fit(w, h, max int) (int, int) {
	if w <= max && h <= max {
		return w, h
	}
	if w >= h {
		return max, int(float64(h) * float64(max) / float64(w))
	}
	return int(float64(w) * float64(max) / float64(h)), max
}

func flattenToRGB(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	return dst
}
