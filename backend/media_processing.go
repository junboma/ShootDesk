package main

import (
	"context"
	"fmt"
	"image"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type mediaJob struct {
	key     string
	run     func(context.Context) error
	release func()
}
type mediaQueue struct {
	mu      sync.Mutex
	queue   chan mediaJob
	pending map[string]bool
	failed  map[string]time.Time
	cancel  context.CancelFunc
	done    chan struct{}
	closed  bool
}

// One worker and at most 32 waiting descriptors bound CPU, memory and NAS I/O.
// Jobs are demand driven: after a restart a fresh authorized request resubmits a cache miss.
func (q *mediaQueue) enqueue(key string, run func(context.Context) error, release func()) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		release()
		return "full"
	}
	if q.queue == nil {
		q.queue = make(chan mediaJob, 32)
		q.pending = map[string]bool{}
		q.failed = map[string]time.Time{}
		ctx, cancel := context.WithCancel(context.Background())
		q.cancel, q.done = cancel, make(chan struct{})
		go q.work(ctx)
	}
	for k, until := range q.failed {
		if time.Now().After(until) {
			delete(q.failed, k)
		}
	}
	if _, ok := q.failed[key]; ok {
		release()
		return "failed"
	}
	if q.pending[key] {
		release()
		return "processing"
	}
	select {
	case q.queue <- mediaJob{key, run, release}:
		q.pending[key] = true
		return "processing"
	default:
		release()
		return "full"
	}
}

func (q *mediaQueue) work(ctx context.Context) {
	defer close(q.done)
	for {
		select {
		case <-ctx.Done():
			for {
				select {
				case job := <-q.queue:
					job.release()
				default:
					return
				}
			}
		case job := <-q.queue:
			err := func() (err error) {
				defer job.release()
				defer func() {
					if recover() != nil {
						err = fmt.Errorf("media worker panic")
					}
				}()
				jobCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
				defer cancel()
				if err = jobCtx.Err(); err != nil {
					return err
				}
				return job.run(jobCtx)
			}()
			q.mu.Lock()
			delete(q.pending, job.key)
			if err != nil {
				// Bound negative-cache memory as well as queued jobs.
				if len(q.failed) >= 128 {
					for k := range q.failed {
						delete(q.failed, k)
						break
					}
				}
				q.failed[job.key] = time.Now().Add(time.Minute)
				log.Printf("媒体后台处理失败 [%s]: %v", job.key, err)
			}
			q.mu.Unlock()
		}
	}
}

func (q *mediaQueue) close() {
	q.mu.Lock()
	q.closed = true
	if q.cancel == nil {
		q.mu.Unlock()
		return
	}
	q.cancel()
	done := q.done
	q.mu.Unlock()
	<-done
}

func videoMIME(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	}
	return ""
}
func galleryMIME(name string) string {
	if v := videoMIME(name); v != "" {
		return v
	}
	return photoMIME(name)
}
func gallerySizeOK(name string, size int64) bool {
	if videoMIME(name) != "" {
		return size <= 20<<30
	}
	return size >= 0
}
func galleryContentOK(name string, head []byte) bool {
	if videoMIME(name) == "" {
		return http.DetectContentType(head) == photoMIME(name)
	}
	if strings.EqualFold(filepath.Ext(name), ".webm") {
		return len(head) >= 4 && string(head[:4]) == "\x1aE\xdf\xa3"
	}
	// ISO BMFF / QuickTime containers. FFmpeg performs full validation in the worker.
	return len(head) >= 12 && (string(head[4:8]) == "ftyp" || strings.EqualFold(filepath.Ext(name), ".mov") && (string(head[4:8]) == "moov" || string(head[4:8]) == "mdat" || string(head[4:8]) == "wide"))
}

// Check actual device access under the package account; group names alone do not
// prove permission (ACLs and supplementary render/video groups can both grant it).
func mediaVAAPIDevice() string {
	if runtime.GOOS != "linux" || os.Getenv("LUMOTIONFLOW_MEDIA_GPU") == "off" {
		return ""
	}
	devices, _ := filepath.Glob("/dev/dri/renderD*")
	for _, device := range devices {
		f, err := os.OpenFile(device, os.O_RDWR, 0)
		if err == nil {
			f.Close()
			return device
		}
	}
	return ""
}

func logMediaCapabilities() {
	_, ffmpegErr := exec.LookPath(env("LUMOTIONFLOW_FFMPEG", "ffmpeg"))
	groups := []string{}
	if runtime.GOOS == "linux" {
		if account, err := user.Current(); err == nil {
			ids, _ := account.GroupIds()
			for _, id := range ids {
				if group, err := user.LookupGroupId(id); err == nil && (group.Name == "video" || group.Name == "render") {
					groups = append(groups, group.Name)
				}
			}
		}
	}
	log.Printf("媒体后台服务: FFmpeg=%t VAAPI设备=%q video/render组=%v（以设备实际读写权限为准）", ffmpegErr == nil, mediaVAAPIDevice(), groups)
}

func (a *App) processVideo(ctx context.Context, source *os.File, key, view string) error {
	original, err := source.Stat()
	if err != nil {
		return err
	}
	ffmpeg, err := exec.LookPath(env("LUMOTIONFLOW_FFMPEG", "ffmpeg"))
	if err != nil {
		return fmt.Errorf("未安装可选 FFmpeg，仍可直接播放原视频")
	}
	dir := filepath.Join(filepath.Dir(a.Images.dir), "gallery-cache")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Linux /proc pins the already-authorized descriptor, including after rename.
	input := fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), source.Fd())
	if runtime.GOOS != "linux" {
		staged, e := os.CreateTemp(dir, ".media-source-*")
		if e != nil {
			return e
		}
		defer os.Remove(staged.Name())
		if _, e = source.Seek(0, 0); e == nil {
			_, e = io.Copy(staged, source)
		}
		closeErr := staged.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		input = staged.Name()
	}
	ext := ".jpg"
	if view == "preview" {
		ext = ".mp4"
	}
	out, err := os.CreateTemp(dir, ".media-output-*"+ext)
	if err != nil {
		return err
	}
	output := out.Name()
	out.Close()
	defer os.Remove(output)
	stream := mediaStream{}
	if view == "preview" {
		stream = inspectMediaStream(ctx, ffmpeg, input)
	}
	encode := func(backend mediaEncoder, hardwareDecode bool) error {
		args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-threads", "2", "-filter_threads", "1"}
		args = append(args, backend.initialization()...)
		if hardwareDecode {
			decode, _ := backend.decoding(stream)
			args = append(args, decode...)
		}
		args = append(args, "-protocol_whitelist", "file,pipe", "-i", input, "-map", "0:v:0", "-map_metadata", "-1", "-map_chapters", "-1")
		if view == "thumb" {
			args = append(args, "-vf", "scale=480:480:force_original_aspect_ratio=decrease", "-frames:v", "1", "-q:v", "4", "-update", "1")
		} else {
			filter := backend.softwareFilter()
			if hardwareDecode {
				_, filter = backend.decoding(stream)
			}
			args = append(args, "-map", "0:a:0?", "-vf", filter, "-c:v", backend.name)
			if backend.name == "libx264" {
				args = append(args, "-preset", "veryfast", "-pix_fmt", "yuv420p")
			}

			args = append(args, "-b:v", "1500k", "-maxrate", "2000k", "-bufsize", "4000k", "-c:a", "aac", "-b:a", "96k", "-movflags", "+faststart", "-fs", "268435456")
		}
		args = append(args, output)
		encodeCtx := ctx
		if backend.name != "libx264" {
			var cancel context.CancelFunc
			encodeCtx, cancel = context.WithTimeout(ctx, 3*time.Minute)
			defer cancel()
		}
		cmd := exec.CommandContext(encodeCtx, ffmpeg, args...)
		tail := &mediaErrorTail{}
		cmd.Stdout, cmd.Stderr = io.Discard, tail
		err := cmd.Run()
		if err != nil && ctx.Err() == nil && backend.name != "libx264" && !hardwareDecode {
			markMediaEncoderFailed(ffmpeg, backend)
		}
		log.Printf("媒体转码: encoder=%s hardware_decode=%t success=%t", backend.name, hardwareDecode, err == nil)
		if err != nil {
			log.Printf("媒体转码失败: encoder=%s detail=%q", backend.name, tail.data)
		}
		return err
	}
	backend := mediaEncoder{name: "libx264"}
	if view == "preview" {
		backend = selectMediaEncoder(ctx, ffmpeg)
	}
	err = mediaEncodeFallback(ctx, backend, stream, encode)
	if err != nil {
		return fmt.Errorf("FFmpeg 处理失败: %w", err)
	}
	info, err := os.Stat(output)
	if err != nil {
		return err
	}
	if info.Size() == 0 || view == "preview" && info.Size() >= 268000000 {
		return fmt.Errorf("预览超过缓存预算，请直接播放原视频")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if current, e := source.Stat(); e != nil || current.Size() != original.Size() || !current.ModTime().Equal(original.ModTime()) {
		return fmt.Errorf("媒体在处理期间已变更")
	}
	if err = os.Rename(output, filepath.Join(dir, key+"-"+view+ext)); err != nil {
		return err
	}
	pruneGalleryPreviews(dir)
	return nil
}

// JPEG encoding and input decoding remain software operations; VAAPI scales
// the image on the GPU. Any unsupported format, filter or device falls back to Go.
func (a *App) gpuImage(ctx context.Context, source *os.File, dir, key string, config image.Config) error {
	device := mediaVAAPIDevice()
	if device == "" {
		return fmt.Errorf("GPU unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ffmpeg, err := exec.LookPath(env("LUMOTIONFLOW_FFMPEG", "ffmpeg"))
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	orientation := jpegOrientation(source)
	rotate := map[int]string{2: "hflip,", 3: "hflip,vflip,", 4: "vflip,", 5: "transpose=clock,hflip,", 6: "transpose=clock,", 7: "transpose=clock,vflip,", 8: "transpose=cclock,"}[orientation]
	w, h := config.Width, config.Height
	if orientation >= 5 && orientation <= 8 {
		w, h = h, w
	}
	for _, variant := range galleryImageVariants() {
		x, y := w, h
		if x > variant.size || y > variant.size {
			if x >= y {
				y = max(1, y*variant.size/x)
				x = variant.size
			} else {
				x = max(1, x*variant.size/y)
				y = variant.size
			}
		}
		// NV12 requires even dimensions; tiny images use the Go fallback.
		x, y = x/2*2, y/2*2
		if x < 2 || y < 2 {
			return fmt.Errorf("small image")
		}
		temp, e := os.CreateTemp(dir, ".gpu-image-*.jpg")
		if e != nil {
			return e
		}
		output := temp.Name()
		temp.Close()
		e = func() error {
			defer os.Remove(output)
			if _, e := source.Seek(0, 0); e != nil {
				return e
			}
			filter := fmt.Sprintf("%sformat=nv12,hwupload,scale_vaapi=w=%d:h=%d:mode=hq,hwdownload,format=nv12", rotate, x, y)
			cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-threads", "2", "-filter_threads", "1", "-vaapi_device", device, "-noautorotate", "-i", "pipe:0", "-vf", filter, "-frames:v", "1", "-q:v", "2", "-map_metadata", "-1", "-update", "1", output)
			cmd.Stdin = source
			cmd.Stdout = io.Discard
			cmd.Stderr = io.Discard
			if e := cmd.Run(); e != nil {
				return e
			}
			data, e := os.ReadFile(output)
			if e != nil {
				return e
			}
			if len(data) == 0 {
				return fmt.Errorf("empty GPU output")
			}
			return writeAtomic(filepath.Join(dir, key+"-"+variant.name+".jpg"), data)
		}()
		if e != nil {
			return e
		}
	}
	return nil
}
