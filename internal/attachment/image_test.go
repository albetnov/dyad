package attachment

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func imagePreviewService(t *testing.T) (*Service, *fakeRepository, string) {
	t.Helper()
	dir := t.TempDir()
	repo := &fakeRepository{}
	return newTextService(t, dir, repo), repo, dir
}

func addImageAttachment(t *testing.T, service *Service, dir, name string, data []byte) Attachment {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: path,
		Caption:    "fixture",
	})
	if err != nil {
		t.Fatalf("Add(%s) error = %v", name, err)
	}
	return created
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func solid(width, height int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
		}
	}
	return img
}

func TestPreviewImagePassesPNGThrough(t *testing.T) {
	service, _, dir := imagePreviewService(t)
	data := encodePNG(t, solid(4, 3))
	created := addImageAttachment(t, service, dir, "shot.png", data)

	preview, err := service.PreviewImage(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("PreviewImage() error = %v", err)
	}
	if !bytes.Equal(preview.PNG, data) {
		t.Fatal("PNG bytes were re-encoded instead of passed through")
	}
	if preview.Width != 4 || preview.Height != 3 || preview.Size != int64(len(data)) {
		t.Fatalf("preview = %dx%d size %d", preview.Width, preview.Height, preview.Size)
	}
}

func TestPreviewImageConvertsJPEG(t *testing.T) {
	service, _, dir := imagePreviewService(t)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, solid(6, 4), &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	created := addImageAttachment(t, service, dir, "photo.jpg", buf.Bytes())

	preview, err := service.PreviewImage(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("PreviewImage() error = %v", err)
	}
	if !bytes.HasPrefix(preview.PNG, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatal("JPEG preview did not normalize to PNG")
	}
	config, err := png.DecodeConfig(bytes.NewReader(preview.PNG))
	if err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if config.Width != 6 || config.Height != 4 || preview.Width != 6 || preview.Height != 4 {
		t.Fatalf("preview = %dx%d, png = %dx%d", preview.Width, preview.Height, config.Width, config.Height)
	}
}

func TestPreviewImageUsesGIFFirstFrame(t *testing.T) {
	service, _, dir := imagePreviewService(t)
	palette := color.Palette{color.Black, color.White}
	first := image.NewPaletted(image.Rect(0, 0, 3, 2), palette)
	second := image.NewPaletted(image.Rect(0, 0, 3, 2), palette)
	for i := range first.Pix {
		first.Pix[i] = 1
	}
	gifData := new(bytes.Buffer)
	if err := gif.EncodeAll(gifData, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	created := addImageAttachment(t, service, dir, "loop.gif", gifData.Bytes())

	preview, err := service.PreviewImage(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("PreviewImage() error = %v", err)
	}
	if preview.Width != 3 || preview.Height != 2 {
		t.Fatalf("preview = %dx%d", preview.Width, preview.Height)
	}
}

func TestPreviewImageDecodesWebP(t *testing.T) {
	service, _, dir := imagePreviewService(t)
	data, err := base64.StdEncoding.DecodeString("UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoDAAIAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA=")
	if err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	created := addImageAttachment(t, service, dir, "shot.webp", data)

	preview, err := service.PreviewImage(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("PreviewImage() error = %v", err)
	}
	if preview.Width != 3 || preview.Height != 2 {
		t.Fatalf("preview = %dx%d", preview.Width, preview.Height)
	}
}

func TestPreviewImageScalesOversizedRaster(t *testing.T) {
	service, _, dir := imagePreviewService(t)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, solid(3000, 1500), &jpeg.Options{Quality: 60}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	created := addImageAttachment(t, service, dir, "wide.jpg", buf.Bytes())

	preview, err := service.PreviewImage(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("PreviewImage() error = %v", err)
	}
	if preview.Width != 3000 || preview.Height != 1500 {
		t.Fatalf("source dimensions = %dx%d, want 3000x1500", preview.Width, preview.Height)
	}
	config, err := png.DecodeConfig(bytes.NewReader(preview.PNG))
	if err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if config.Width*config.Height > imagePreviewPixels {
		t.Fatalf("preview raster kept %d pixels, above the %d cap", config.Width*config.Height, imagePreviewPixels)
	}
	if ratio := float64(config.Width) / float64(config.Height); ratio < 1.9 || ratio > 2.1 {
		t.Fatalf("preview raster aspect = %.2f, want 2", ratio)
	}
}

func TestPreviewImageRejectsUnsupportedAndBrokenInput(t *testing.T) {
	service, _, dir := imagePreviewService(t)
	oversized := encodePNG(t, solid(5000, 2))
	huge := bytes.Repeat([]byte{0}, MaxReadLimit+1)
	empty := []byte{}

	tests := []struct {
		name    string
		file    string
		data    []byte
		wantErr error
	}{
		{name: "text", file: "notes.txt", data: []byte("hello"), wantErr: ErrImagePreviewUnsupported},
		{name: "svg", file: "logo.svg", data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>"), wantErr: ErrImagePreviewUnsupported},
		{name: "malformed png", file: "broken.png", data: []byte("not a png"), wantErr: core.ErrInvalidInput},
		{name: "oversized dimensions", file: "wide.png", data: oversized, wantErr: ErrImagePreviewTooLarge},
		{name: "over the read cap", file: "huge.png", data: huge, wantErr: ErrImagePreviewTooLarge},
		{name: "empty", file: "blank.png", data: empty, wantErr: core.ErrInvalidInput},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			created := addImageAttachment(t, service, dir, test.file, test.data)
			if _, err := service.PreviewImage(context.Background(), created.ID); !errors.Is(err, test.wantErr) {
				t.Fatalf("PreviewImage() error = %v, want %v", err, test.wantErr)
			}
		})
	}

	if _, err := service.PreviewImage(context.Background(), 0); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("PreviewImage(no id) error = %v", err)
	}
	if _, err := service.PreviewImage(context.Background(), 999); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("PreviewImage(missing) error = %v", err)
	}
}

func TestImageMediaClassification(t *testing.T) {
	for _, mediaType := range []string{"image/png", "image/jpeg", "image/gif", "image/webp"} {
		if !IsImageMedia(mediaType) || !SupportsImagePreview(mediaType) {
			t.Fatalf("%s is not a supported preview", mediaType)
		}
	}
	if !IsImageMedia("image/svg+xml") || SupportsImagePreview("image/svg+xml") {
		t.Fatal("SVG should classify as image media without a raster preview")
	}
	if SupportsImagePreview("text/markdown") || IsImageMedia("application/pdf") {
		t.Fatal("non-image media classified as previewable")
	}
}
