package main

import (
	"bytes"
	"cmp"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"slices"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/aztec"
	"github.com/makiuchi-d/gozxing/datamatrix"
	multiqrcode "github.com/makiuchi-d/gozxing/multi/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func decodeImageBytes(raw []byte) (image.Image, error) {
	if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
		return img, nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	return img, err
}

// downsampleGray2x halves an oversized image (e.g. 5K/6K Retina fullscreen
// snapshots) into grayscale so pure-Go 2D scanning stays well under ~20ms
// while keeping normalized [0..1] bounding boxes invariant.
func downsampleGray2x(src image.Image) *image.Gray {
	b := src.Bounds()
	w := max(1, b.Dx()/2)
	h := max(1, b.Dy()/2)
	dst := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		sy := b.Min.Y + y*2
		for x := range w {
			sx := b.Min.X + x*2
			r0, g0, b0, _ := src.At(sx, sy).RGBA()
			r1, g1, b1, _ := src.At(min(sx+1, b.Max.X-1), sy).RGBA()
			r2, g2, b2, _ := src.At(sx, min(sy+1, b.Max.Y-1)).RGBA()
			r3, g3, b3, _ := src.At(min(sx+1, b.Max.X-1), min(sy+1, b.Max.Y-1)).RGBA()
			r := (r0 + r1 + r2 + r3) >> 10
			g := (g0 + g1 + g2 + g3) >> 10
			bl := (b0 + b1 + b2 + b3) >> 10
			luma := (299*r + 587*g + 114*bl + 500) / 1000
			if luma > 255 {
				luma = 255
			}
			dst.SetGray(x, y, color.Gray{Y: uint8(luma)})
		}
	}
	return dst
}

func gozxingSymbology(f gozxing.BarcodeFormat) string {
	switch f {
	case gozxing.BarcodeFormat_AZTEC:
		return core.SymbologyAztec
	case gozxing.BarcodeFormat_DATA_MATRIX:
		return core.SymbologyDataMatrix
	default:
		return core.SymbologyQR
	}
}

func gozxingResultBounds(res *gozxing.Result, imgW, imgH int) core.BarcodeRect {
	if res == nil || imgW <= 0 || imgH <= 0 {
		return core.BarcodeRect{}
	}
	rawPts := res.GetResultPoints()
	if len(rawPts) == 0 {
		return core.BarcodeRect{}
	}
	type finitePt struct{ x, y float64 }
	pts := make([]finitePt, 0, len(rawPts))
	for _, pt := range rawPts {
		if pt == nil {
			continue
		}
		x, y := pt.GetX(), pt.GetY()
		if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
			continue
		}
		pts = append(pts, finitePt{x: x, y: y})
	}
	if len(pts) == 0 {
		return core.BarcodeRect{}
	}
	wF, hF := float64(imgW), float64(imgH)
	if res.GetBarcodeFormat() == gozxing.BarcodeFormat_QR_CODE && len(pts) >= 3 && len(rawPts) >= 3 && rawPts[0] != nil && rawPts[1] != nil && rawPts[2] != nil {
		// ZXing QR result points are finder-pattern centers:
		// pts[0] = bottomLeft, pts[1] = topLeft, pts[2] = topRight,
		// optional pts[3] = alignment pattern (3 modules inside BR center).
		blX, blY := pts[0].x, pts[0].y
		tlX, tlY := pts[1].x, pts[1].y
		trX, trY := pts[2].x, pts[2].y
		brX := trX - tlX + blX
		brY := trY - tlY + blY

		span1 := math.Hypot(trX-tlX, trY-tlY)
		span2 := math.Hypot(blX-tlX, blY-tlY)
		avgSpan := (span1 + span2) / 2
		// Finder pattern outer edge is 3.5 modules beyond its center.
		margin := 0.16 * avgSpan
		if len(pts) == 3 {
			// Version 1 (21x21) has no alignment pattern; center span = 14 modules.
			margin = 0.25 * avgSpan
		} else if len(pts) >= 4 {
			ax, ay := pts[3].x, pts[3].y
			d := math.Hypot(brX-ax, brY-ay)
			if d > 1 {
				est := 3.5 * d / (3.0 * math.Sqrt2)
				margin = min(max(est, 0.03*avgSpan), 0.26*avgSpan)
			}
		}
		minX := min(min(blX, tlX), min(trX, brX)) - margin
		maxX := max(max(blX, tlX), max(trX, brX)) + margin
		minY := min(min(blY, tlY), min(trY, brY)) - margin
		maxY := max(max(blY, tlY), max(trY, brY)) + margin
		return core.NormalizeBarcodeRect(core.BarcodeRect{
			X:      minX / wF,
			Y:      minY / hF,
			Width:  (maxX - minX) / wF,
			Height: (maxY - minY) / hF,
		})
	}

	minX, minY := pts[0].x, pts[0].y
	maxX, maxY := minX, minY
	for _, pt := range pts[1:] {
		if pt.x < minX {
			minX = pt.x
		} else if pt.x > maxX {
			maxX = pt.x
		}
		if pt.y < minY {
			minY = pt.y
		} else if pt.y > maxY {
			maxY = pt.y
		}
	}
	pad := max(4.0, 0.06*max(maxX-minX, maxY-minY))
	return core.NormalizeBarcodeRect(core.BarcodeRect{
		X:      (minX - pad) / wF,
		Y:      (minY - pad) / hF,
		Width:  (maxX - minX + 2*pad) / wF,
		Height: (maxY - minY + 2*pad) / hF,
	})
}

func barcodeIoU(a, b core.BarcodeRect) float64 {
	x0 := max(a.X, b.X)
	y0 := max(a.Y, b.Y)
	x1 := min(a.X+a.Width, b.X+b.Width)
	y1 := min(a.Y+a.Height, b.Y+b.Height)
	if x1 <= x0 || y1 <= y0 {
		return 0
	}
	inter := (x1 - x0) * (y1 - y0)
	union := a.Width*a.Height + b.Width*b.Height - inter
	if union <= 0 {
		return 0
	}
	return inter / union
}

func dedupeAndSortBarcodes(codes []core.Barcode) []core.Barcode {
	if len(codes) == 0 {
		return nil
	}
	out := make([]core.Barcode, 0, len(codes))
	for _, c := range codes {
		if strings.TrimSpace(c.Payload) == "" {
			continue
		}
		dup := false
		for i, prev := range out {
			if prev.Payload == c.Payload && (barcodeIoU(prev.Bounds, c.Bounds) > 0.25 || prev.Bounds.Width == 0 || c.Bounds.Width == 0) {
				// Keep the detection with a non-empty bounding box.
				if prev.Bounds.Width*prev.Bounds.Height < c.Bounds.Width*c.Bounds.Height {
					out[i] = c
				}
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b core.Barcode) int {
		// Group visually aligned rows within 6% height tolerance, then left-to-right.
		if math.Abs(a.Bounds.Y-b.Bounds.Y) > 0.06 {
			return cmp.Compare(a.Bounds.Y, b.Bounds.Y)
		}
		if c := cmp.Compare(a.Bounds.X, b.Bounds.X); c != 0 {
			return c
		}
		return cmp.Compare(a.Payload, b.Payload)
	})
	return out
}

// decodeBarcodesPureGo decodes 2D matrix codes (QR primary, plus Aztec and
// Data Matrix) offline in pure Go (zero cgo) on all platforms, supporting
// multiple codes per image and dark-mode inverted white-on-black QR codes.
func decodeBarcodesPureGo(pngBytes []byte) (codes []core.Barcode, err error) {
	defer func() {
		if recover() != nil {
			codes, err = nil, nil
		}
	}()
	if len(pngBytes) == 0 {
		return nil, nil
	}
	img, err := decodeImageBytes(pngBytes)
	if err != nil {
		return nil, nil
	}
	b := img.Bounds()
	if b.Dx() < 16 || b.Dy() < 16 {
		return nil, nil
	}
	work := img
	if max(b.Dx(), b.Dy()) > 2200 {
		work = downsampleGray2x(img)
	}
	wb := work.Bounds()
	imgW, imgH := wb.Dx(), wb.Dy()

	src := gozxing.NewLuminanceSourceFromImage(work)
	hints := map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER: true,
	}

	var found []core.Barcode
	collect := func(res *gozxing.Result) {
		if res == nil {
			return
		}
		payload := strings.TrimSpace(res.GetText())
		if payload == "" {
			return
		}
		rect := gozxingResultBounds(res, imgW, imgH)
		found = append(found, core.ClassifyBarcode(gozxingSymbology(res.GetBarcodeFormat()), payload, rect))
	}

	scanSource := func(lum gozxing.LuminanceSource) {
		bmp, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(lum))
		if err != nil {
			return
		}
		multiReader := multiqrcode.NewQRCodeMultiReader()
		if results, err := multiReader.DecodeMultiple(bmp, hints); err == nil && len(results) > 0 {
			for _, r := range results {
				collect(r)
			}
			return
		}
		qrReader := qrcode.NewQRCodeReader()
		if r, err := qrReader.Decode(bmp, hints); err == nil && r != nil {
			collect(r)
			return
		}
		// Fallback to GlobalHistogramBinarizer for high-contrast flat UI captures.
		if bmp2, err := gozxing.NewBinaryBitmap(gozxing.NewGlobalHistgramBinarizer(lum)); err == nil {
			if results, err := multiReader.DecodeMultiple(bmp2, hints); err == nil && len(results) > 0 {
				for _, r := range results {
					collect(r)
				}
				return
			}
			if r, err := qrReader.Decode(bmp2, hints); err == nil && r != nil {
				collect(r)
			}
		}
	}

	scanSource(src)
	if len(found) == 0 {
		scanSource(gozxing.NewInvertedLuminanceSource(src))
	}

	// Also check Aztec & Data Matrix on crops and downsampled 4K displays (<= 2200px).
	if len(found) == 0 && max(imgW, imgH) <= 2200 {
		for _, lum := range []gozxing.LuminanceSource{src, gozxing.NewInvertedLuminanceSource(src)} {
			bmp, err := gozxing.NewBinaryBitmap(gozxing.NewHybridBinarizer(lum))
			if err != nil {
				continue
			}
			if r, err := aztec.NewAztecReader().Decode(bmp, hints); err == nil && r != nil {
				collect(r)
				break
			}
			if r, err := datamatrix.NewDataMatrixReader().Decode(bmp, hints); err == nil && r != nil {
				collect(r)
				break
			}
		}
	}

	return dedupeAndSortBarcodes(found), nil
}
