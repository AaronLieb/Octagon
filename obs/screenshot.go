package obs

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg" // OBS screenshots
	"strings"

	"github.com/andreykaipov/goobs/api/requests/sources"
)

// Screenshot takes a picture of what a source shows, scaled to width with its
// shape kept, as a JPEG: much cheaper for OBS to make than a PNG.
func Screenshot(source string, width int) (image.Image, error) {
	c, err := Client()
	if err != nil {
		return nil, err
	}
	resp, err := c.Sources.GetSourceScreenshot(sources.NewGetSourceScreenshotParams().
		WithSourceName(source).
		WithImageFormat("jpg").
		WithImageWidth(float64(width)).
		WithImageCompressionQuality(90))
	if err != nil {
		return nil, fmt.Errorf("screenshot %q: %w", source, err)
	}
	return decodeDataURL(resp.ImageData)
}

// decodeDataURL decodes an image sent as data:image/...;base64,...
func decodeDataURL(s string) (image.Image, error) {
	_, data, ok := strings.Cut(s, ",")
	if !ok {
		return nil, fmt.Errorf("screenshot isn't a data URL")
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, fmt.Errorf("decode screenshot: %w", err)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode screenshot: %w", err)
	}
	return img, nil
}
