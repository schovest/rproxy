package brand

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

func TestIconPNGIsDecodableTile(t *testing.T) {
	if len(IconPNG) == 0 {
		t.Fatal("embedded icon is empty")
	}
	img, err := png.Decode(bytes.NewReader(IconPNG))
	if err != nil {
		t.Fatalf("decode embedded icon: %v", err)
	}
	if got := img.Bounds().Dx(); got != 256 {
		t.Errorf("icon width = %d, want 256", got)
	}
	if got := img.Bounds().Dy(); got != 256 {
		t.Errorf("icon height = %d, want 256", got)
	}

	// The tile is opaque in the middle and transparent at the corners.
	_, _, _, alpha := img.At(128, 128).RGBA()
	if alpha != 0xffff {
		t.Errorf("center pixel alpha = %d, want opaque", alpha)
	}
	_, _, _, alpha = img.At(0, 0).RGBA()
	if alpha != 0 {
		t.Errorf("corner pixel alpha = %d, want transparent", alpha)
	}
}

func TestEmbeddedIconMatchesGeneratedAsset(t *testing.T) {
	src, err := os.ReadFile("../../assets/logo/rproxy-256.png")
	if os.IsNotExist(err) {
		t.Skip("assets/logo/rproxy-256.png not present")
	}
	if err != nil {
		t.Fatalf("read source icon: %v", err)
	}
	if !bytes.Equal(src, IconPNG) {
		t.Error("internal/brand/icon.png is stale; run scripts/gen-icons.sh")
	}
}
