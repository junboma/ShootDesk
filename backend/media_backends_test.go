package main

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestMediaHardwareFallbackOrder(t *testing.T) {
	for _, name := range []string{"h264_vaapi", "h264_qsv", "h264_nvenc"} {
		calls := []string{}
		err := mediaEncodeFallback(context.Background(), mediaEncoder{name, "/dev/dri/renderD128"}, mediaStream{"hevc", 3840, 2160}, func(e mediaEncoder, decode bool) error {
			mode := e.name
			if decode {
				mode += "+decode"
			}
			calls = append(calls, mode)
			if e.name == "libx264" {
				return nil
			}
			return errors.New("unsupported source or device")
		})
		if err != nil {
			t.Fatal(err)
		}
		eq(t, calls, []string{name + "+decode", name, "libx264"})
	}
}

func TestMediaHardwareSuccessDoesNotRetryAndCancellationStops(t *testing.T) {
	count := 0
	err := mediaEncodeFallback(context.Background(), mediaEncoder{"h264_qsv", "render"}, mediaStream{"h264", 1920, 1080}, func(e mediaEncoder, decode bool) error {
		count++
		if !decode {
			t.Error("expected hardware decode")
		}
		return nil
	})
	if err != nil || count != 1 {
		t.Fatal(err, count)
	}
	ctx, cancel := context.WithCancel(context.Background())
	count = 0
	err = mediaEncodeFallback(ctx, mediaEncoder{"h264_qsv", "render"}, mediaStream{"h264", 1920, 1080}, func(e mediaEncoder, decode bool) error { count++; cancel(); return ctx.Err() })
	if !errors.Is(err, context.Canceled) || count != 1 {
		t.Fatal(err, count)
	}
}

func TestMediaGPUFiltersUseBoundedEvenNumbers(t *testing.T) {
	for _, name := range []string{"h264_vaapi", "h264_qsv", "h264_nvenc"} {
		e := mediaEncoder{name, "render"}
		decode, filter := e.decoding(mediaStream{"hevc", 3840, 2160})
		if len(decode) == 0 || !strings.Contains(filter, "w=1280:h=720") {
			t.Fatal(name, decode, filter)
		}
		if strings.Contains(filter, "min(") || strings.Contains(filter, "'") {
			t.Fatal("unsafe filter expression", filter)
		}
		decode, filter = e.decoding(mediaStream{"unsupported", 1920, 1080})
		if len(decode) != 0 || filter != "" {
			t.Fatal("unsupported codec must use software decode")
		}
	}
}

func TestMediaGPUDisabledSkipsHardwareProbe(t *testing.T) {
	t.Setenv("LUMOTIONFLOW_MEDIA_GPU", "off")
	eq(t, selectMediaEncoder(context.Background(), "missing-ffmpeg").name, "libx264")
}
