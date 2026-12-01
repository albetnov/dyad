package attachment

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register the WebP decoder

	"github.com/albetnov/dyad/internal/core"
)

// imagePreviewSourcePixels is the largest source dimension a preview decodes.
// DecodeConfig runs first, so an oversized header is rejected before pixels
// are allocated.
const imagePreviewSourcePixels = 4096

// imagePreviewPixels caps the raster the terminal receives. A larger source is
// downscaled before PNG encoding; the terminal scales the cell grid itself.
const imagePreviewPixels = 4_000_000

// ImagePreview is a bounded, terminal-ready image read: PNG bytes plus the
// dimensions the reader labels. PNG sources pass through unchanged.
type ImagePreview struct {
	Attachment Attachment
	PNG        []byte
	Width      int
	Height     int
	Size       int64
}

// ErrImagePreviewUnsupported reports media that has no inline preview.
var ErrImagePreviewUnsupported = errors.New("attachment has no inline image preview")

// ErrImagePreviewTooLarge reports an image outside the decode or payload cap.
var ErrImagePreviewTooLarge = errors.New("image exceeds the preview limit")

// IsImageMedia reports whether a media type is a raster image. SVG is an image
// but has no raster preview, so callers that need bytes use SupportsImage.
func IsImageMedia(mediaType string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(mediaType)), "image/")
}

// SupportsImagePreview reports whether the reader can decode the media into a
// terminal image. SVG and unknown image types stay on the system-open path.
func SupportsImagePreview(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

// PreviewImage reads a raster attachment and returns terminal-ready PNG bytes.
// The read is bounded by MaxReadLimit; PNG passes through, while JPEG, GIF
// (first frame), and WebP are decoded, capped, and re-encoded.
func (s *Service) PreviewImage(ctx context.Context, id core.AttachmentID) (ImagePreview, error) {
	if !id.Valid() {
		return ImagePreview{}, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	item, err := s.Get(ctx, id)
	if err != nil {
		return ImagePreview{}, err
	}
	if !IsImageMedia(item.MediaType) || !SupportsImagePreview(item.MediaType) {
		return ImagePreview{}, fmt.Errorf("%w: attachment %s is %s", ErrImagePreviewUnsupported, id, item.MediaType)
	}

	content, err := s.Read(ctx, ReadInput{ID: id, Limit: MaxReadLimit})
	if err != nil {
		return ImagePreview{}, err
	}
	if content.Truncated {
		return ImagePreview{}, fmt.Errorf("%w: attachment %s is larger than %d bytes", ErrImagePreviewTooLarge, id, MaxReadLimit)
	}
	preview := ImagePreview{Attachment: content.Attachment, Size: content.Size}
	if len(content.Data) == 0 {
		return ImagePreview{}, fmt.Errorf("%w: attachment %s is empty", core.ErrInvalidInput, id)
	}

	config, format, err := image.DecodeConfig(bytes.NewReader(content.Data))
	if err != nil {
		return ImagePreview{}, fmt.Errorf("%w: decode attachment %s: %v", core.ErrInvalidInput, id, err)
	}
	if config.Width <= 0 || config.Height <= 0 ||
		config.Width > imagePreviewSourcePixels || config.Height > imagePreviewSourcePixels {
		return ImagePreview{}, fmt.Errorf("%w: attachment %s is %dx%d", ErrImagePreviewTooLarge, id, config.Width, config.Height)
	}

	if format == "png" {
		preview.PNG = content.Data
		preview.Width = config.Width
		preview.Height = config.Height
		return preview, nil
	}

	source, err := decodeImage(content.Data, format)
	if err != nil {
		return ImagePreview{}, fmt.Errorf("decode attachment %s: %w", id, err)
	}
	raster := scalePreview(source)
	pixels := raster.Pix
	if len(pixels) == 0 {
		return ImagePreview{}, fmt.Errorf("%w: attachment %s has no pixels", core.ErrInvalidInput, id)
	}

	for {
		var encoded bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := encoder.Encode(&encoded, raster); err != nil {
			return ImagePreview{}, fmt.Errorf("encode attachment %s: %w", id, err)
		}
		if encoded.Len() <= MaxReadLimit || raster.Bounds().Dx() <= 32 || raster.Bounds().Dy() <= 32 {
			if encoded.Len() > MaxReadLimit {
				return ImagePreview{}, fmt.Errorf("%w: attachment %s encodes to %d bytes", ErrImagePreviewTooLarge, id, encoded.Len())
			}
			preview.PNG = encoded.Bytes()
			preview.Width = config.Width
			preview.Height = config.Height
			return preview, nil
		}
		bounds := raster.Bounds()
		next := image.NewNRGBA(image.Rect(0, 0, max(1, bounds.Dx()*3/4), max(1, bounds.Dy()*3/4)))
		draw.ApproxBiLinear.Scale(next, next.Bounds(), raster, bounds, draw.Src, nil)
		raster = next
	}
}

// decodeImage handles the formats the terminal does not understand directly.
// GIF returns its first frame; animated playback is out of scope.
func decodeImage(data []byte, format string) (image.Image, error) {
	switch format {
	case "jpeg":
		return jpeg.Decode(bytes.NewReader(data))
	case "gif":
		return gif.Decode(bytes.NewReader(data))
	case "webp":
		found, _, err := image.Decode(bytes.NewReader(data))
		return found, err
	default:
		return nil, fmt.Errorf("%w: format %q", ErrImagePreviewUnsupported, format)
	}
}

// scalePreview fits a decoded image inside the preview pixel cap without
// changing its aspect ratio. Small images keep their pixels.
func scalePreview(source image.Image) *image.NRGBA {
	return scalePreviewWithLimit(source, imagePreviewPixels)
}

func scalePreviewWithLimit(source image.Image, pixelLimit int) *image.NRGBA {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width*height > pixelLimit {
		factor := math.Sqrt(float64(pixelLimit) / float64(width*height))
		width = max(1, int(math.Floor(float64(width)*factor)))
		height = max(1, int(math.Floor(float64(height)*factor)))
	}
	target := image.NewNRGBA(image.Rect(0, 0, width, height))
	if width == bounds.Dx() && height == bounds.Dy() {
		draw.Draw(target, target.Bounds(), source, bounds.Min, draw.Src)
		return target
	}
	draw.ApproxBiLinear.Scale(target, target.Bounds(), source, bounds, draw.Src, nil)
	return target
}
