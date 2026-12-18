package gui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestQRCodeEncoderAndMacOSVisionDecode(t *testing.T) {
	uris := []string{
		"momo://pair?host=192.168.1.42:42891&code=482913&fp=abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789",
		"momo://pair?host=10.0.0.5:42891&code=123456&fp=0123456789abcdef",
	}
	for _, uri := range uris {
		mat := encodeQRMatrix(uri)
		if len(mat) < 21 {
			t.Fatalf("encodeQRMatrix(%q) returned invalid matrix size %d", uri, len(mat))
		}
		if bmp := renderQRBitmap(uri, 220); bmp == nil {
			t.Fatalf("renderQRBitmap(%q) returned nil", uri)
		}
		// Verify top-left finder pattern 7x7 structure.
		for i := 0; i < 7; i++ {
			if !mat[0][i] || !mat[6][i] || !mat[i][0] || !mat[i][6] {
				t.Fatalf("finder border corrupted at %d for %q", i, uri)
			}
		}

		// On macOS, verify REAL CoreImage CIDetectorTypeQRCode decodes the EXACT URI!
		if runtime.GOOS == "darwin" {
			if _, err := exec.LookPath("swift"); err == nil {
				imgPath := filepath.Join(t.TempDir(), "qr.png")
				const quiet, scale = 4, 6
				n := len(mat)
				sz := (n + quiet*2) * scale
				img := image.NewRGBA(image.Rect(0, 0, sz, sz))
				for y := 0; y < sz; y++ {
					for x := 0; x < sz; x++ {
						img.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
					}
				}
				for my := 0; my < n; my++ {
					for mx := 0; mx < n; mx++ {
						if !mat[my][mx] {
							continue
						}
						for dy := 0; dy < scale; dy++ {
							for dx := 0; dx < scale; dx++ {
								img.SetRGBA((mx+quiet)*scale+dx, (my+quiet)*scale+dy, color.RGBA{0, 0, 0, 255})
							}
						}
					}
				}
				f, err := os.Create(imgPath)
				if err != nil {
					t.Fatal(err)
				}
				_ = png.Encode(f, img)
				f.Close()

				outPath := filepath.Join(t.TempDir(), "decoded.txt")
				swiftCode := `
import Foundation
import CoreImage
let url = URL(fileURLWithPath: CommandLine.arguments[1])
let outURL = URL(fileURLWithPath: CommandLine.arguments[2])
guard let ci = CIImage(contentsOf: url),
      let det = CIDetector(ofType: CIDetectorTypeQRCode, context: nil, options: [CIDetectorAccuracy: CIDetectorAccuracyHigh]) else {
    fputs("init failed\n", stderr); exit(2)
}
let msgs = det.features(in: ci).compactMap { ($0 as? CIQRCodeFeature)?.messageString }
try msgs.joined(separator: "\n").write(to: outURL, atomically: true, encoding: .utf8)
`
				out, err := exec.Command("swift", "-e", swiftCode, imgPath, outPath).CombinedOutput()
				if err != nil {
					t.Fatalf("macOS CoreImage QR decode failed: %v (%s)", err, string(out))
				}
				raw, err := os.ReadFile(outPath)
				if err != nil {
					t.Fatalf("read decoded QR output: %v", err)
				}
				got := strings.TrimSpace(string(raw))
				if got != uri {
					t.Fatalf("CoreImage decoded QR = %q, want %q", got, uri)
				}
			}
		}
	}
}
