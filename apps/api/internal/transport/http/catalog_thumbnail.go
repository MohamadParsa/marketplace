package httptransport

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"time"

	"github.com/cherriva/marketplace/apps/api/internal/adapters/localcache"
	"golang.org/x/image/draw"
	"golang.org/x/sync/singleflight"
)

type thumbnailCache struct {
	store *localcache.Store
	work  singleflight.Group
	slots chan struct{}
}

func newThumbnailCache() thumbnailCache {
	return thumbnailCache{store: localcache.New(16<<20, 512), slots: make(chan struct{}, 2)}
}

func (c *thumbnailCache) get(key string, original []byte, size int) []byte {
	ctx := context.Background()
	value, _, _ := c.work.Do(key, func() (any, error) {
		if cached, err := c.store.Get(ctx, key); err == nil {
			return cached, nil
		}
		c.slots <- struct{}{}
		defer func() { <-c.slots }()
		data := cardThumbnail(original, size)
		_ = c.store.Set(ctx, key, data, 30*time.Minute)
		return data, nil
	})
	return value.([]byte)
}

func cardThumbnail(data []byte, size int) []byte {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 {
		return data
	}
	longest := max(cfg.Width, cfg.Height)
	if longest <= size && len(data) <= 80<<10 {
		return data
	}
	scale := max(size, longest)
	width, height := max(1, cfg.Width*size/scale), max(1, cfg.Height*size/scale)
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	target := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(target, target.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(target, target.Bounds(), source, source.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, target, &jpeg.Options{Quality: 83}); err != nil || longest <= size && len(data) <= out.Len() {
		return data
	}
	return out.Bytes()
}
