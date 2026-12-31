package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type galleryPreviewCache struct {
	once      sync.Once
	slot      chan struct{}
	jobs      mediaQueue
	videoJobs mediaQueue
}

type galleryImageVariant struct {
	name          string
	size, quality int
}

func galleryImageVariants() [2]galleryImageVariant {
	return [2]galleryImageVariant{{"thumb", 1600, 90}, {"preview", 2560, 92}}
}

// Conservative admission estimate, not a hard RSS limit: decoders and the Go
// runtime need additional memory. One decoder runs at a time.
func galleryPreviewPixelLimit() int64 {
	budget := int64(512)
	raw := os.Getenv("LUMOTIONFLOW_PREVIEW_MEMORY_MB")
	if configured, err := strconv.ParseInt(raw, 10, 64); err == nil && configured >= 64 && configured <= 2048 {
		budget = configured
	}
	return min(int64(100_000_000), budget*1024*1024/16)
}

func (a *App) previewImage(ctx context.Context, source *os.File, sourcePath string, info os.FileInfo, head []byte, view string) (*os.File, string, error) {
	key := mediaCacheKey(sourcePath, info, head)
	if a.Images.dir == "" {
		return nil, "", fmt.Errorf("missing private image directory")
	}
	dir := filepath.Join(filepath.Dir(a.Images.dir), "gallery-cache")
	cacheFile := filepath.Join(dir, key+"-"+view+".jpg")
	etag := `"` + key + "-" + view + `"`
	if cached, e := os.Open(cacheFile); e == nil {
		return cached, etag, nil
	}
	a.Preview.once.Do(func() { a.Preview.slot = make(chan struct{}, 1) })
	select {
	case a.Preview.slot <- struct{}{}:
		defer func() { <-a.Preview.slot }()
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	if cached, e := os.Open(cacheFile); e == nil {
		return cached, etag, nil
	}
	if _, e := source.Seek(0, 0); e != nil {
		return nil, "", e
	}
	config, format, e := image.DecodeConfig(source)
	if e != nil {
		return nil, "", e
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width) > galleryPreviewPixelLimit()/int64(config.Height) {
		return nil, "", fmt.Errorf("图片像素超过当前预览内存预算，暂不支持在线预览")
	}
	if format == "jpeg" && a.gpuImage(ctx, source, dir, key, config) == nil {
		pruneGalleryPreviews(dir)
		cached, err := os.Open(cacheFile)
		return cached, etag, err
	}
	if e = ctx.Err(); e != nil {
		return nil, "", e
	}
	if _, e = source.Seek(0, 0); e != nil {
		return nil, "", e
	}
	decoded, _, e := image.Decode(source)
	if e != nil {
		return nil, "", e
	}
	if e = ctx.Err(); e != nil {
		return nil, "", e
	}
	if current, err := source.Stat(); err != nil || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
		return nil, "", fmt.Errorf("媒体在处理期间已变更")
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return nil, "", e
	}
	orientation := jpegOrientation(source)
	for _, variant := range galleryImageVariants() {
		scaled := resizeGalleryImage(decoded, variant.size, orientation)
		var encoded bytes.Buffer
		if e = jpeg.Encode(&encoded, scaled, &jpeg.Options{Quality: variant.quality}); e != nil {
			return nil, "", e
		}
		if e = writeAtomic(filepath.Join(dir, key+"-"+variant.name+".jpg"), encoded.Bytes()); e != nil {
			return nil, "", e
		}
	}
	pruneGalleryPreviews(dir)
	cached, e := os.Open(cacheFile)
	return cached, etag, e
}
func resizeGalleryImage(source image.Image, limit, orientation int) image.Image {
	b := source.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > limit || h > limit {
		if w >= h {
			h = max(1, h*limit/w)
			w = limit
		} else {
			w = max(1, w*limit/h)
			h = limit
		}
	}
	scaled := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(scaled, scaled.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(scaled, scaled.Bounds(), source, b.Min, draw.Over)
	} else {
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), source, b, draw.Over, nil)
	}
	if orientation < 2 || orientation > 8 {
		return scaled
	}
	ow, oh := w, h
	if orientation >= 5 {
		ow, oh = h, w
	}
	out := image.NewRGBA(image.Rect(0, 0, ow, oh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := x, y
			switch orientation {
			case 2:
				dx = w - 1 - x
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dy = h - 1 - y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			out.SetRGBA(dx, dy, scaled.RGBAAt(x, y))
		}
	}
	return out
}

// Read only bounded JPEG metadata; do not retain EXIF (location and camera metadata) in previews.
func jpegOrientation(source io.ReadSeeker) int {
	if _, e := source.Seek(0, 0); e != nil {
		return 1
	}
	head := make([]byte, 2)
	if _, e := io.ReadFull(source, head); e != nil || head[0] != 0xff || head[1] != 0xd8 {
		return 1
	}
	for count := 0; count < 128; count++ {
		if _, e := io.ReadFull(source, head); e != nil || head[0] != 0xff {
			return 1
		}
		marker := head[1]
		if marker == 0xda || marker == 0xd9 {
			return 1
		}
		if marker == 0xff {
			if _, e := source.Seek(-1, io.SeekCurrent); e != nil {
				return 1
			}
			continue
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if _, e := io.ReadFull(source, head); e != nil {
			return 1
		}
		length := int(binary.BigEndian.Uint16(head)) - 2
		if length < 0 {
			return 1
		}
		data := make([]byte, length)
		if _, e := io.ReadFull(source, data); e != nil {
			return 1
		}
		if marker != 0xe1 || !bytes.HasPrefix(data, []byte("Exif\x00\x00")) {
			continue
		}
		tiff := data[6:]
		if len(tiff) < 8 {
			return 1
		}
		var order binary.ByteOrder = binary.LittleEndian
		if string(tiff[:2]) == "MM" {
			order = binary.BigEndian
		} else if string(tiff[:2]) != "II" {
			return 1
		}
		if order.Uint16(tiff[2:]) != 42 {
			return 1
		}
		offset := uint64(order.Uint32(tiff[4:]))
		if offset+2 > uint64(len(tiff)) {
			return 1
		}
		entries := int(order.Uint16(tiff[offset:]))
		for i := 0; i < entries; i++ {
			start := offset + 2 + uint64(i)*12
			if start+12 > uint64(len(tiff)) {
				break
			}
			entry := tiff[start : start+12]
			if order.Uint16(entry) == 0x112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
				return int(order.Uint16(entry[8:]))
			}
		}
		return 1
	}
	return 1
}
func pruneGalleryPreviews(dir string) {
	entries, e := os.ReadDir(dir)
	if e != nil {
		return
	}
	type cachedFile struct {
		name     string
		size     int64
		modified time.Time
	}
	files := []cachedFile{}
	var total int64
	for _, entry := range entries {
		if entry.IsDir() || !(strings.HasSuffix(entry.Name(), "-thumb.jpg") || strings.HasSuffix(entry.Name(), "-preview.jpg") || strings.HasSuffix(entry.Name(), "-preview.mp4")) {
			continue
		}
		info, e := entry.Info()
		if e != nil {
			continue
		}
		files = append(files, cachedFile{entry.Name(), info.Size(), info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modified.Before(files[j].modified) })
	for _, file := range files {
		if total <= 1<<30 && len(files) <= 512 {
			break
		}
		if os.Remove(filepath.Join(dir, file.name)) == nil {
			total -= file.size
			files = files[1:]
		}
	}
}
func mediaCacheKey(path string, info os.FileInfo, head []byte) string {
	profile := "gallery-v2"
	if photoMIME(path) != "" {
		variants := galleryImageVariants()
		profile = fmt.Sprintf("gallery-photo-v3-catmullrom-hq-%d-%d-%d-%d", variants[0].size, variants[0].quality, variants[1].size, variants[1].quality)
	}
	identity := fmt.Sprintf("%s\x00%s\x00%d\x00%d\x00%x", profile, path, info.Size(), info.ModTime().UnixNano(), sha256.Sum256(head))
	return fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
}

func (a *App) serveGalleryPreview(w http.ResponseWriter, r *http.Request, source *os.File, path string, info os.FileInfo, head []byte, view string) {
	if a.Images.dir == "" {
		fail(503, "媒体缓存目录未配置")
	}
	key := mediaCacheKey(path, info, head)
	ext := ".jpg"
	if videoMIME(path) != "" && view == "preview" {
		ext = ".mp4"
	}
	cacheFile := filepath.Join(filepath.Dir(a.Images.dir), "gallery-cache", key+"-"+view+ext)
	cached, e := os.Open(cacheFile)
	if e != nil {
		// Keep a scoped descriptor alive for the worker; never reopen an untrusted absolute path.
		jobSource, err := duplicateGalleryFile(source)
		if err != nil {
			fail(404, "媒体不可读")
		}
		queue := &a.Preview.jobs
		if videoMIME(path) != "" {
			queue = &a.Preview.videoJobs
		}
		state := queue.enqueue(key+"-"+view, func(ctx context.Context) error {
			actual, err := jobSource.Stat()
			if err != nil {
				return err
			}
			buf := make([]byte, 512)
			n, _ := jobSource.ReadAt(buf, 0)
			if mediaCacheKey(path, actual, buf[:n]) != key {
				return fmt.Errorf("媒体已变更，请刷新")
			}
			if videoMIME(path) != "" {
				return a.processVideo(ctx, jobSource, key, view)
			}
			out, _, err := a.previewImage(ctx, jobSource, path, info, head, view)
			if out != nil {
				out.Close()
			}
			return err
		}, func() { jobSource.Close() })
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Retry-After", "2")
		if state == "failed" {
			fail(422, "媒体处理失败，可查看原文件或稍后重试")
		}
		if state == "full" {
			fail(503, "媒体处理队列繁忙，请稍后重试")
		}
		send(w, http.StatusAccepted, M{"status": "processing"})
		return
	}
	etag := `"` + key + "-" + view + `"`
	defer cached.Close()
	stat, e := cached.Stat()
	must(e)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("ETag", etag)
	if ext == ".mp4" {
		w.Header().Set("Content-Type", "video/mp4")
	} else {
		w.Header().Set("Content-Type", "image/jpeg")
	}
	w.Header().Set("Content-Disposition", "inline")
	http.ServeContent(w, r, stat.Name(), info.ModTime(), cached)
}
