package gui

import (
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"
)

// qrVersionSpec holds ISO/IEC 18004 Error Correction Level L table entries for
// QR Versions 1 through 12 (up to 367 raw UTF-8 bytes, covering all Momo MyGo
// pairing URIs with generous margin).
type qrVersionSpec struct {
	version    int
	dataBytes  int
	ecPerBlock int
	g1Blocks   int
	g1Data     int
	g2Blocks   int
	g2Data     int
	align      []int
}

var qrSpecsL = []qrVersionSpec{
	{1, 19, 7, 1, 19, 0, 0, nil},
	{2, 34, 10, 1, 34, 0, 0, []int{6, 18}},
	{3, 55, 15, 1, 55, 0, 0, []int{6, 22}},
	{4, 80, 20, 1, 80, 0, 0, []int{6, 26}},
	{5, 108, 26, 1, 108, 0, 0, []int{6, 30}},
	{6, 136, 18, 2, 68, 0, 0, []int{6, 34}},
	{7, 156, 20, 2, 78, 0, 0, []int{6, 22, 38}},
	{8, 194, 24, 2, 97, 0, 0, []int{6, 24, 42}},
	{9, 232, 30, 2, 116, 0, 0, []int{6, 26, 46}},
	{10, 274, 18, 2, 68, 2, 69, []int{6, 28, 50}},
	{11, 324, 20, 4, 81, 0, 0, []int{6, 30, 54}},
	{12, 370, 24, 2, 92, 2, 93, []int{6, 32, 58}},
}

// encodeQRMatrix encodes text as a standard ISO/IEC 18004 Byte-mode EC-L QR
// boolean matrix (true = dark module). Returns nil when text is empty or too
// long (> 367 bytes).
func encodeQRMatrix(text string) [][]bool {
	raw := []byte(text)
	if len(raw) == 0 {
		return nil
	}
	var spec *qrVersionSpec
	for i := range qrSpecsL {
		headerBits := 4 + 8
		if qrSpecsL[i].version >= 10 {
			headerBits = 4 + 16
		}
		if (headerBits+len(raw)*8+7)/8 <= qrSpecsL[i].dataBytes {
			spec = &qrSpecsL[i]
			break
		}
	}
	if spec == nil {
		return nil
	}

	// Build Byte-mode bit stream: mode 0100, length (8 or 16 bits), payload, terminator, padding.
	var bits []byte
	pushBits := func(val, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, byte((val>>i)&1))
		}
	}
	pushBits(0b0100, 4)
	if spec.version >= 10 {
		pushBits(len(raw), 16)
	} else {
		pushBits(len(raw), 8)
	}
	for _, b := range raw {
		pushBits(int(b), 8)
	}
	maxBits := spec.dataBytes * 8
	for i := 0; i < 4 && len(bits) < maxBits; i++ {
		bits = append(bits, 0)
	}
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}
	data := make([]byte, 0, spec.dataBytes)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := 0; j < 8; j++ {
			b = (b << 1) | bits[i+j]
		}
		data = append(data, b)
	}
	padBytes := []byte{0xEC, 0x11}
	for pi := 0; len(data) < spec.dataBytes; pi++ {
		data = append(data, padBytes[pi%2])
	}

	// Split into RS blocks, compute EC codewords, and interleave.
	var dataBlocks [][]byte
	var ecBlocks [][]byte
	off := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := data[off : off+spec.g1Data]
		off += spec.g1Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, qrRSCompute(blk, spec.ecPerBlock))
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := data[off : off+spec.g2Data]
		off += spec.g2Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, qrRSCompute(blk, spec.ecPerBlock))
	}
	maxDataLen := spec.g1Data
	if spec.g2Data > maxDataLen {
		maxDataLen = spec.g2Data
	}
	var codewords []byte
	for i := 0; i < maxDataLen; i++ {
		for _, blk := range dataBlocks {
			if i < len(blk) {
				codewords = append(codewords, blk[i])
			}
		}
	}
	for i := 0; i < spec.ecPerBlock; i++ {
		for _, ec := range ecBlocks {
			codewords = append(codewords, ec[i])
		}
	}

	size := spec.version*4 + 17
	grid := make([][]bool, size)
	fixed := make([][]bool, size)
	for y := 0; y < size; y++ {
		grid[y] = make([]bool, size)
		fixed[y] = make([]bool, size)
	}

	setFunc := func(x, y int, dark bool) {
		if x >= 0 && y >= 0 && x < size && y < size {
			grid[y][x] = dark
			fixed[y][x] = true
		}
	}

	// Place 3 finder patterns + separators.
	placeFinder := func(ox, oy int) {
		for dy := -1; dy <= 7; dy++ {
			for dx := -1; dx <= 7; dx++ {
				x, y := ox+dx, oy+dy
				if x < 0 || y < 0 || x >= size || y >= size {
					continue
				}
				inOuter := dx >= 0 && dx <= 6 && dy >= 0 && dy <= 6
				border := dx == 0 || dx == 6 || dy == 0 || dy == 6
				center := dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4
				setFunc(x, y, inOuter && (border || center))
			}
		}
	}
	placeFinder(0, 0)
	placeFinder(size-7, 0)
	placeFinder(0, size-7)

	// Alignment patterns.
	for _, ay := range spec.align {
		for _, ax := range spec.align {
			if fixed[ay][ax] {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					dark := dx == -2 || dx == 2 || dy == -2 || dy == 2 || (dx == 0 && dy == 0)
					setFunc(ax+dx, ay+dy, dark)
				}
			}
		}
	}

	// Timing patterns.
	for i := 8; i < size-8; i++ {
		if !fixed[6][i] {
			setFunc(i, 6, i%2 == 0)
		}
		if !fixed[i][6] {
			setFunc(6, i, i%2 == 0)
		}
	}

	// Dark module & reserve format info areas.
	setFunc(8, size-8, true)
	for i := 0; i < 9; i++ {
		if i != 6 {
			fixed[8][i] = true
			fixed[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		fixed[8][size-1-i] = true
		fixed[size-1-i][8] = true
	}

	// Reserve & place version info for Version >= 7 (18-bit BCH).
	if spec.version >= 7 {
		vBits := qrVersionBits(spec.version)
		for i := 0; i < 18; i++ {
			dark := ((vBits >> i) & 1) != 0
			r := i / 3
			c := size - 11 + (i % 3)
			setFunc(c, r, dark)
			setFunc(r, c, dark)
		}
	}

	// Place interleaved data + EC bits in standard upward/downward zigzag.
	bitIdx := 0
	totalBits := len(codewords) * 8
	up := true
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for step := 0; step < size; step++ {
			y := step
			if up {
				y = size - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				x := right - dx
				if fixed[y][x] {
					continue
				}
				dark := false
				if bitIdx < totalBits {
					dark = ((codewords[bitIdx/8] >> (7 - (bitIdx % 8))) & 1) != 0
				}
				grid[y][x] = dark
				bitIdx++
			}
		}
		up = !up
	}

	// Evaluate all 8 masks and pick the lowest penalty score.
	bestMask := 0
	bestPenalty := 1 << 30
	var bestGrid [][]bool
	for m := 0; m < 8; m++ {
		cand := qrApplyMask(grid, fixed, m)
		qrPlaceFormatBits(cand, 0b01, m) // EC level L = 01
		pen := qrPenalty(cand)
		if pen < bestPenalty {
			bestPenalty = pen
			bestMask = m
			bestGrid = cand
		}
	}
	_ = bestMask
	return bestGrid
}

// renderQRBitmap encodes text as a crisp QR code ui.Bitmap with a 4-module
// quiet zone, returning nil if text cannot be encoded.
func renderQRBitmap(text string, targetPx int) *ui.Bitmap {
	mat := encodeQRMatrix(text)
	if len(mat) == 0 {
		return nil
	}
	const quiet = 4
	n := len(mat)
	totalMod := n + quiet*2
	scale := targetPx / totalMod
	if scale < 3 {
		scale = 3
	}
	imgSize := totalMod * scale
	rgba := image.NewRGBA(image.Rect(0, 0, imgSize, imgSize))
	white := color.RGBA{255, 255, 255, 255}
	black := color.RGBA{18, 18, 22, 255}
	for y := 0; y < imgSize; y++ {
		for x := 0; x < imgSize; x++ {
			rgba.SetRGBA(x, y, white)
		}
	}
	for my := 0; my < n; my++ {
		for mx := 0; mx < n; mx++ {
			if !mat[my][mx] {
				continue
			}
			x0 := (mx + quiet) * scale
			y0 := (my + quiet) * scale
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					rgba.SetRGBA(x0+dx, y0+dy, black)
				}
			}
		}
	}
	return ui.NewBitmap(rgba)
}

func qrApplyMask(src, fixed [][]bool, mask int) [][]bool {
	n := len(src)
	out := make([][]bool, n)
	for y := 0; y < n; y++ {
		out[y] = make([]bool, n)
		for x := 0; x < n; x++ {
			v := src[y][x]
			if !fixed[y][x] && qrMaskBit(mask, x, y) {
				v = !v
			}
			out[y][x] = v
		}
	}
	return out
}

func qrMaskBit(mask, x, y int) bool {
	switch mask {
	case 0:
		return (x+y)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (x+y)%3 == 0
	case 4:
		return (y/2+x/3)%2 == 0
	case 5:
		return (x*y)%2+(x*y)%3 == 0
	case 6:
		return ((x*y)%2+(x*y)%3)%2 == 0
	default:
		return ((x+y)%2+(x*y)%3)%2 == 0
	}
}

func qrPlaceFormatBits(g [][]bool, ecBits, mask int) {
	data := (ecBits << 3) | mask
	rem := data
	for i := 0; i < 10; i++ {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412
	n := len(g)
	// First copy around top-left finder (MSB=bit 14 at (0,8) .. LSB=bit 0 at (8,0)).
	for i := 0; i <= 5; i++ {
		g[8][i] = ((bits >> (14 - i)) & 1) != 0
	}
	g[8][7] = ((bits >> 8) & 1) != 0
	g[8][8] = ((bits >> 7) & 1) != 0
	g[7][8] = ((bits >> 6) & 1) != 0
	for i := 0; i <= 5; i++ {
		g[5-i][8] = ((bits >> (5 - i)) & 1) != 0
	}
	// Second copy split across bottom-left (bits 14..8) and top-right (bits 7..0).
	for i := 0; i < 7; i++ {
		g[n-1-i][8] = ((bits >> (14 - i)) & 1) != 0
	}
	for i := 0; i < 8; i++ {
		g[8][n-8+i] = ((bits >> (7 - i)) & 1) != 0
	}
}

func qrVersionBits(ver int) int {
	rem := ver
	for i := 0; i < 12; i++ {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	return (ver << 12) | rem
}

func qrPenalty(g [][]bool) int {
	n := len(g)
	pen := 0
	// Rule 1: adjacent modules in row/col of same color.
	for y := 0; y < n; y++ {
		run := 1
		for x := 1; x < n; x++ {
			if g[y][x] == g[y][x-1] {
				run++
				if run == 5 {
					pen += 3
				} else if run > 5 {
					pen++
				}
			} else {
				run = 1
			}
		}
	}
	for x := 0; x < n; x++ {
		run := 1
		for y := 1; y < n; y++ {
			if g[y][x] == g[y-1][x] {
				run++
				if run == 5 {
					pen += 3
				} else if run > 5 {
					pen++
				}
			} else {
				run = 1
			}
		}
	}
	// Rule 2: 2x2 blocks of same color.
	for y := 0; y < n-1; y++ {
		for x := 0; x < n-1; x++ {
			c := g[y][x]
			if c == g[y][x+1] && c == g[y+1][x] && c == g[y+1][x+1] {
				pen += 3
			}
		}
	}
	return pen
}

// GF(256) arithmetic with primitive polynomial 0x11D for QR Reed-Solomon.
func qrGFMul(a, b byte) byte {
	var p byte
	for i := 0; i < 8; i++ {
		if b&1 != 0 {
			p ^= a
		}
		hi := a & 0x80
		a <<= 1
		if hi != 0 {
			a ^= 0x1D
		}
		b >>= 1
	}
	return p
}

func qrRSCompute(data []byte, degree int) []byte {
	// Generator polynomial: prod_{i=0..degree-1} (x - alpha^i).
	gen := make([]byte, degree)
	gen[degree-1] = 1
	root := byte(1)
	for i := 0; i < degree; i++ {
		for j := 0; j < degree; j++ {
			gen[j] = qrGFMul(gen[j], root)
			if j+1 < degree {
				gen[j] ^= gen[j+1]
			}
		}
		root = qrGFMul(root, 2)
	}
	rem := make([]byte, degree)
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[degree-1] = 0
		for j := 0; j < degree; j++ {
			rem[j] ^= qrGFMul(gen[j], factor)
		}
	}
	return rem
}
