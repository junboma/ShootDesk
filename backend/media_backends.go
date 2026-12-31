package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mediaEncoder struct{ name, device string }

type mediaErrorTail struct{ data []byte }

func (w *mediaErrorTail) Write(p []byte) (int, error) {
	n := len(p)
	w.data = append(w.data, p...)
	if len(w.data) > 4096 {
		w.data = append([]byte(nil), w.data[len(w.data)-4096:]...)
	}
	return n, nil
}

type mediaStream struct {
	Codec  string `json:"codec_name"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

var encoderProbes = struct {
	sync.Mutex
	key     string
	encoder mediaEncoder
	expires time.Time
}{}

func (e mediaEncoder) initialization() []string {
	if e.name == "h264_vaapi" {
		return []string{"-vaapi_device", e.device}
	}
	if e.name == "h264_qsv" {
		return []string{"-qsv_device", e.device}
	}
	return nil
}
func (e mediaEncoder) softwareFilter() string {
	filter := "scale=1280:720:force_original_aspect_ratio=decrease:force_divisible_by=2,setsar=1"
	if e.name == "h264_vaapi" {
		filter += ",format=nv12,hwupload"
	}
	return filter
}
func (e mediaEncoder) decoding(stream mediaStream) ([]string, string) {
	if stream.Width < 2 || stream.Height < 2 {
		return nil, ""
	}
	codec := map[string]string{"h264": "h264", "hevc": "hevc", "vp9": "vp9", "av1": "av1"}[stream.Codec]
	if codec == "" {
		return nil, ""
	}
	w, h := stream.Width, stream.Height
	if w > 1280 || h > 720 {
		if int64(w)*720 > int64(h)*1280 {
			h = int(int64(h) * 1280 / int64(w))
			w = 1280
		} else {
			w = int(int64(w) * 720 / int64(h))
			h = 720
		}
	}
	w, h = max(2, w/2*2), max(2, h/2*2)
	switch e.name {
	case "h264_vaapi":
		return []string{"-hwaccel", "vaapi", "-hwaccel_output_format", "vaapi"}, fmt.Sprintf("scale_vaapi=w=%d:h=%d:format=nv12", w, h)
	case "h264_qsv":
		return []string{"-hwaccel", "qsv", "-hwaccel_output_format", "qsv", "-c:v", codec + "_qsv"}, fmt.Sprintf("scale_qsv=w=%d:h=%d:format=nv12", w, h)
	case "h264_nvenc":
		return []string{"-hwaccel", "cuda", "-hwaccel_output_format", "cuda", "-c:v", codec + "_cuvid"}, fmt.Sprintf("scale_cuda=w=%d:h=%d:format=yuv420p", w, h)
	}
	return nil, ""
}

func selectMediaEncoder(ctx context.Context, ffmpeg string) mediaEncoder {
	choice := strings.ToLower(os.Getenv("LUMOTIONFLOW_MEDIA_ENCODER"))
	cpu := mediaEncoder{name: "libx264"}
	if os.Getenv("LUMOTIONFLOW_MEDIA_GPU") == "off" || choice == "cpu" || choice == "libx264" {
		return cpu
	}
	device := mediaVAAPIDevice()
	stat, _ := os.Stat(ffmpeg)
	stamp := ""
	if stat != nil {
		stamp = strconv.FormatInt(stat.ModTime().UnixNano(), 10)
	}
	key := ffmpeg + "|" + stamp + "|" + choice + "|" + device
	encoderProbes.Lock()
	defer encoderProbes.Unlock()
	if encoderProbes.key == key && time.Now().Before(encoderProbes.expires) {
		return encoderProbes.encoder
	}
	candidates := []mediaEncoder{{name: "h264_nvenc"}}
	if device != "" {
		candidates = append(candidates, mediaEncoder{"h264_qsv", device}, mediaEncoder{"h264_vaapi", device})
	}
	selected := cpu
	for _, candidate := range candidates {
		if choice != "" && choice != "auto" && choice != candidate.name {
			continue
		}
		if ctx.Err() != nil {
			return cpu
		}
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		args := append([]string{"-nostdin", "-hide_banner", "-loglevel", "error"}, candidate.initialization()...)
		args = append(args, "-f", "lavfi", "-i", "color=black:size=128x72:rate=1", "-frames:v", "1")
		if candidate.name == "h264_vaapi" {
			args = append(args, "-vf", "format=nv12,hwupload")
		}
		args = append(args, "-c:v", candidate.name, "-f", "null", "-")
		cmd := exec.CommandContext(probeCtx, ffmpeg, args...)
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		err := cmd.Run()
		cancel()
		if err == nil {
			selected = candidate
			break
		}
	}
	if ctx.Err() == nil {
		encoderProbes.key = key
		encoderProbes.encoder = selected
		encoderProbes.expires = time.Now().Add(5 * time.Minute)
	}
	return selected
}

func markMediaEncoderFailed(ffmpeg string, e mediaEncoder) {
	encoderProbes.Lock()
	defer encoderProbes.Unlock()
	if encoderProbes.encoder == e && strings.HasPrefix(encoderProbes.key, ffmpeg+"|") {
		encoderProbes.encoder = mediaEncoder{name: "libx264"}
		encoderProbes.expires = time.Now().Add(time.Minute)
	}
}

func inspectMediaStream(ctx context.Context, ffmpeg, input string) mediaStream {
	name := "ffprobe"
	if strings.HasSuffix(strings.ToLower(ffmpeg), ".exe") {
		name += ".exe"
	}
	probe := os.Getenv("LUMOTIONFLOW_FFPROBE")
	if probe == "" {
		probe = filepath.Join(filepath.Dir(ffmpeg), name)
		if _, err := os.Stat(probe); err != nil {
			probe = name
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, probe, "-v", "error", "-protocol_whitelist", "file,pipe", "-select_streams", "v:0", "-show_entries", "stream=codec_name,width,height", "-of", "json", input)
	raw, err := cmd.Output()
	if err != nil {
		return mediaStream{}
	}
	var result struct {
		Streams []mediaStream `json:"streams"`
	}
	if json.Unmarshal(raw, &result) != nil || len(result.Streams) == 0 {
		return mediaStream{}
	}
	return result.Streams[0]
}

func mediaEncodeFallback(ctx context.Context, e mediaEncoder, stream mediaStream, run func(mediaEncoder, bool) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if e.name == "libx264" {
		return run(e, false)
	}
	if decode, _ := e.decoding(stream); len(decode) > 0 {
		if err := run(e, true); err == nil {
			return nil
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := run(e, false); err == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return run(mediaEncoder{name: "libx264"}, false)
}
