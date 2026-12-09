package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

var (
	emerald = color.NRGBA{R: 4, G: 120, B: 87, A: 255}     // #047857
	white   = color.NRGBA{R: 255, G: 255, B: 255, A: 255} // #FFFFFF
	mint    = color.NRGBA{R: 209, G: 250, B: 229, A: 255} // #D1FAE5
)

func main() {
	outPath := flag.String("out", filepath.Join("assets", "goledgerly.ico"), "output .ico path")
	flag.Parse()

	sizes := []int{16, 32, 48, 256}
	pngFrames := make([][]byte, 0, len(sizes))

	for _, sz := range sizes {
		img := renderIcon(sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			fmt.Fprintf(os.Stderr, "encode %dx%d png: %v\n", sz, sz, err)
			os.Exit(1)
		}
		pngFrames = append(pngFrames, buf.Bytes())
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir: %v\n", err)
		os.Exit(1)
	}

	var ico bytes.Buffer
	// ICONDIR header: reserved=0, type=1 (ICO), count=len(sizes)
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))
	_ = binary.Write(&ico, binary.LittleEndian, uint16(len(sizes)))

	offset := uint32(6 + 16*len(sizes))
	for i, sz := range sizes {
		dim := uint8(sz)
		if sz >= 256 {
			dim = 0 // 0 means 256 in ICO format
		}
		frameLen := uint32(len(pngFrames[i]))
		ico.WriteByte(dim)                                           // bWidth
		ico.WriteByte(dim)                                           // bHeight
		ico.WriteByte(0)                                             // bColorCount
		ico.WriteByte(0)                                             // bReserved
		_ = binary.Write(&ico, binary.LittleEndian, uint16(1))       // wPlanes
		_ = binary.Write(&ico, binary.LittleEndian, uint16(32))      // wBitCount
		_ = binary.Write(&ico, binary.LittleEndian, frameLen)        // dwBytesInRes
		_ = binary.Write(&ico, binary.LittleEndian, offset)          // dwImageOffset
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

func renderIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	f := float64(size)
	radius := f * 0.18

	// 1. Rounded square emerald background (#047857)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if insideRoundedRect(float64(x)+0.5, float64(y)+0.5, 0, 0, f, f, radius) {
				img.SetNRGBA(x, y, emerald)
			}
		}
	}

	// 2. White ledger document frame
	padX := f * 0.22
	padY := f * 0.16
	docW := f - 2*padX
	docH := f - 2*padY
	stroke := maxF(1.5, f*0.075)
	fillRoundedRect(img, padX, padY, docW, docH, f*0.06, white)

	// Cut out inner emerald ledger area so the document looks like a crisp framed ledger
	inPad := stroke
	fillRoundedRect(img, padX+inPad, padY+inPad, docW-2*inPad, docH-2*inPad, f*0.03, emerald)

	// 3. Geometric Rupee (₹) + ledger bar in white inside the document
	lx := padX + docW*0.24
	rx := padX + docW*0.76
	topY := padY + docH*0.26
	midY := padY + docH*0.42
	barH := maxF(1.2, f*0.065)

	// Top bar of ₹
	fillRect(img, lx, topY, rx-lx, barH, white)
	// Middle bar of ₹
	fillRect(img, lx, midY, rx-lx, barH, white)
	// Vertical stem + curve/diagonal of ₹
	cx := lx + (rx-lx)*0.36
	fillRect(img, cx, topY, barH, midY-topY+barH, white)
	// Right curve arc of ₹
	arcX := lx + (rx-lx)*0.52
	fillRect(img, arcX, topY, barH, midY-topY+barH, white)
	// Diagonal leg of ₹ down-right
	legTop := midY + barH*0.8
	legBot := padY + docH*0.78
	steps := int(legBot-legTop)*2 + 4
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		px := lx + (rx-lx)*0.15 + t*((rx-lx)*0.55)
		py := legTop + t*(legBot-legTop)
		fillRect(img, px, py, barH*1.1, barH*1.1, white)
	}

	// Subtle ledger footer line
	fillRect(img, lx, padY+docH*0.83, rx-lx, maxF(1.0, barH*0.65), mint)
	return img
}

func insideRoundedRect(px, py, x, y, w, h, r float64) bool {
	if px < x || px > x+w || py < y || py > y+h {
		return false
	}
	cx := px
	cy := py
	if px < x+r {
		cx = x + r
	} else if px > x+w-r {
		cx = x + w - r
	} else {
		return true
	}
	if py < y+r {
		cy = y + r
	} else if py > y+h-r {
		cy = y + h - r
	} else {
		return true
	}
	dx := px - cx
	dy := py - cy
	return dx*dx+dy*dy <= r*r
}

func fillRoundedRect(img *image.NRGBA, x, y, w, h, r float64, c color.NRGBA) {
	b := img.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			if insideRoundedRect(float64(px)+0.5, float64(py)+0.5, x, y, w, h, r) {
				img.SetNRGBA(px, py, c)
			}
		}
	}
}

func fillRect(img *image.NRGBA, x, y, w, h float64, c color.NRGBA) {
	b := img.Bounds()
	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			fx := float64(px) + 0.5
			fy := float64(py) + 0.5
			if fx >= x && fx <= x+w && fy >= y && fy <= y+h {
				img.SetNRGBA(px, py, c)
			}
		}
	}
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
