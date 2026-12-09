package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

func main() {
	srcPath := flag.String("src", "", "optional source PNG/JPG image to convert into multi-res ICO")
	outPath := flag.String("out", filepath.Join("assets", "goledgerly.ico"), "output .ico path")
	logoOut := flag.String("logo-png", "", "optional 256x256 PNG output path")
	flag.Parse()

	if *srcPath == "" {
		fmt.Fprintln(os.Stderr, "usage: genicon -src <image.jpg|png> -out <goledgerly.ico> [-logo-png <logo.png>]")
		os.Exit(1)
	}

	f, err := os.Open(*srcPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open source image: %v\n", err)
		os.Exit(1)
	}
	srcImg, _, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		fmt.Fprintf(os.Stderr, "decode source image: %v\n", err)
		os.Exit(1)
	}

	// Crop tightly to the emerald squircle and apply a clean rounded-square alpha mask.
	cropped := cropEmeraldSquircle(srcImg)

	sizes := []int{16, 32, 48, 256}
	pngFrames := make([][]byte, 0, len(sizes))

	for _, sz := range sizes {
		resized := resizeBilinear(cropped, sz, sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, resized); err != nil {
			fmt.Fprintf(os.Stderr, "encode %dx%d png: %v\n", sz, sz, err)
			os.Exit(1)
		}
		pngFrames = append(pngFrames, buf.Bytes())

		if sz == 256 && *logoOut != "" {
			if err := os.MkdirAll(filepath.Dir(*logoOut), 0o755); err != nil {
				fmt.Fprintf(os.Stderr, "mkdir logo-png: %v\n", err)
				os.Exit(1)
			}
			if err := os.WriteFile(*logoOut, buf.Bytes(), 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "write logo-png: %v\n", err)
				os.Exit(1)
			}
		}
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}

	var ico bytes.Buffer
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		dim := uint8(sz)
		if sz >= 256 {
			dim = 0
		}
		frameLen := uint32(len(pngFrames[i]))
		ico.WriteByte(dim)
		ico.WriteByte(dim)
		ico.WriteByte(0)
		ico.WriteByte(0)
		_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
		_ = binary.Write(&ico, binary.LittleEndian, uint16(32))
		_ = binary.Write(&ico, binary.LittleEndian, frameLen)
		_ = binary.Write(&ico, binary.LittleEndian, offset)
		offset += frameLen
	}
	for _, frame := range pngFrames {
		ico.Write(frame)
	}

	if err := os.WriteFile(*outPath, ico.Bytes(), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write ico: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Generated %s (%d bytes, resolutions: 16, 32, 48, 256)\n", *outPath, ico.Len())
}

func isEmeraldSquirclePixel(c color.NRGBA) bool {
	// Match the deep emerald squircle body while ignoring white/gray drop-shadow margins.
	return int(c.G) > int(c.R)+20 && int(c.G) > int(c.B)+5 && c.G > 50
}

func cropEmeraldSquircle(src image.Image) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			nrgba.Set(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)))
		}
	}

	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if isEmeraldSquirclePixel(nrgba.NRGBAAt(x, y)) {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX <= minX || maxY <= minY {
		return nrgba
	}

	// Inset by 2px to trim any 1-2px anti-aliased white border around the squircle.
	if maxX-minX > 10 && maxY-minY > 10 {
		minX += 2
		minY += 2
		maxX -= 2
		maxY -= 2
	}

	cw, ch := maxX-minX+1, maxY-minY+1
	side := cw
	if ch > side {
		side = ch
	}
	out := image.NewNRGBA(image.Rect(0, 0, side, side))
	radius := float64(side) * 0.21
	for y := 0; y < side; y++ {
		sy := minY + (y*ch)/side
		for x := 0; x < side; x++ {
			sx := minX + (x*cw)/side
			if insideRoundedRect(float64(x)+0.5, float64(y)+0.5, float64(side), radius) {
				out.SetNRGBA(x, y, nrgba.NRGBAAt(sx, sy))
			}
		}
	}
	return out
}

func insideRoundedRect(px, py, side, r float64) bool {
	if px < 0 || px > side || py < 0 || py > side {
		return false
	}
	var cx, cy float64
	if px < r {
		cx = r
	} else if px > side-r {
		cx = side - r
	} else {
		return true
	}
	if py < r {
		cy = r
	} else if py > side-r {
		cy = side - r
	} else {
		return true
	}
	dx := px - cx
	dy := py - cy
	return dx*dx+dy*dy <= r*r
}

func resizeBilinear(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	// Box-average super-sampling when downscaling for crisp small icons (16x16, 32x32).
	scaleX := float64(sw) / float64(dstW)
	scaleY := float64(sh) / float64(dstH)

	for dy := 0; dy < dstH; dy++ {
		y0 := int(math.Floor(float64(dy) * scaleY))
		y1 := int(math.Ceil(float64(dy+1) * scaleY))
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > sh {
			y1 = sh
		}
		for dx := 0; dx < dstW; dx++ {
			x0 := int(math.Floor(float64(dx) * scaleX))
			x1 := int(math.Ceil(float64(dx+1) * scaleX))
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > sw {
				x1 = sw
			}

			var sumR, sumG, sumB, sumA float64
			var count float64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					c := src.NRGBAAt(sx, sy)
					a := float64(c.A) / 255.0
					sumR += float64(c.R) * a
					sumG += float64(c.G) * a
					sumB += float64(c.B) * a
					sumA += float64(c.A)
					count++
				}
			}
			if count == 0 || sumA == 0 {
				continue
			}
			avgA := sumA / count
			alphaNorm := avgA / 255.0
			r := clampByte(sumR / count / alphaNorm)
			g := clampByte(sumG / count / alphaNorm)
			b := clampByte(sumB / count / alphaNorm)
			dst.SetNRGBA(dx, dy, color.NRGBA{R: r, G: g, B: b, A: clampByte(avgA)})
		}
	}
	return dst
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
