package test

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/video"
)

func videoFixture(name string) string { return filepath.Join("testdata", "video", name) }

func decodeSheet(t *testing.T, data []byte) image.Image {
	t.Helper()
	sheet, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func TestVideoStoryboardFormats(t *testing.T) {
	for _, item := range []struct {
		name, codec, audio string
		portrait           bool
	}{
		{"h264.mp4", "H.264", "AAC", false},
		{"rotated.mp4", "H.264", "AAC", true},
		{"hevc.mov", "HEVC", "AAC", false},
		{"vp8.webm", "VP8", "Opus", false},
		{"vp9.webm", "VP9", "Opus", false},
		{"av1.mp4", "AV1", "AAC", false},
	} {
		t.Run(item.name, func(t *testing.T) {
			t.Parallel()
			info, err := video.Probe(videoFixture(item.name))
			if err != nil {
				t.Fatal(err)
			}
			if info.Codec != item.codec || info.Audio != item.audio || (info.Height > info.Width) != item.portrait {
				t.Fatalf("info = %+v", info)
			}
			board, err := video.Build(context.Background(), videoFixture(item.name), 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			frames := 18
			if item.portrait {
				frames = 16
			}
			if (board.Info.Duration-12*time.Second).Abs() > 200*time.Millisecond || len(board.Frames) != frames {
				t.Fatalf("duration %s, %d frames", board.Info.Duration, len(board.Frames))
			}
			sound, scenes := false, 0
			for _, frame := range board.Frames {
				if frame.Reason == video.ReasonSound && (frame.At-4*time.Second).Abs() <= 300*time.Millisecond {
					sound = true
				}
				if frame.Reason == video.ReasonScene && (frame.At == 3*time.Second || frame.At == 6*time.Second) {
					scenes++
				}
			}
			if !sound || scenes != 2 {
				t.Fatalf("sound %t, scenes %d: %+v", sound, scenes, board.Frames)
			}
			for i := 1; i < len(board.Frames); i++ {
				if board.Frames[i].At <= board.Frames[i-1].At {
					t.Fatalf("frames out of order: %+v", board.Frames)
				}
			}
			first := decodeSheet(t, board.Sheets[0])
			r, g, b, _ := first.At(150, 200).RGBA()
			if r>>8 < 200 || g>>8 > 70 || b>>8 > 70 {
				t.Fatalf("first frame is not red: %d %d %d", r>>8, g>>8, b>>8)
			}
		})
	}
}

func TestVideoRange(t *testing.T) {
	board, err := video.Build(context.Background(), videoFixture("h264.mp4"), 3*time.Second, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range board.Frames {
		if frame.At < 3*time.Second || frame.At > 5*time.Second {
			t.Fatalf("frame outside the range: %s", frame.At)
		}
	}
	r, _, b, _ := decodeSheet(t, board.Sheets[0]).At(150, 200).RGBA()
	if b>>8 < 200 || r>>8 > 70 {
		t.Fatalf("range does not start on blue: %d %d", r>>8, b>>8)
	}
	if _, err := video.Build(context.Background(), videoFixture("h264.mp4"), time.Minute, 0); err == nil {
		t.Fatal("a range after the end was accepted")
	}
}

func TestVideoUnsupported(t *testing.T) {
	if _, err := video.Probe(videoFixture("mpeg4.mp4")); err == nil || !strings.Contains(err.Error(), "H.264") {
		t.Fatalf("error = %v", err)
	}
	if _, err := video.Probe("../icon.png"); err == nil {
		t.Fatal("a picture was read as a video")
	}
}

func TestVideoDamagedFilesDoNotCrash(t *testing.T) {
	for _, name := range []string{"h264.mp4", "hevc.mov", "vp8.webm", "vp9.webm", "av1.mp4"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			original, err := os.ReadFile(videoFixture(name))
			if err != nil {
				t.Fatal(err)
			}
			random := rand.New(rand.NewSource(1))
			path := filepath.Join(t.TempDir(), name)
			for round := range 12 {
				data := bytes.Clone(original)
				for range 1 << (round % 8) {
					data[64+random.Intn(len(data)-64)] ^= byte(1 + random.Intn(255))
				}
				if round%4 == 3 {
					data = data[:64+random.Intn(len(data)-64)]
				}
				if err := os.WriteFile(path, data, 0o600); err != nil {
					t.Fatal(err)
				}
				_, _ = video.Probe(path)
				_, _ = video.Build(context.Background(), path, 0, 0)
			}
		})
	}
}

func TestVideoSheetsCache(t *testing.T) {
	data, err := os.ReadFile(videoFixture("h264.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "clip.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	first, err := video.CachedSheets(context.Background(), path)
	if err != nil || len(first.Files) != 2 {
		t.Fatalf("sheets %+v, error %v", first, err)
	}
	before, _ := os.Stat(first.Files[0])
	again, err := video.CachedSheets(context.Background(), path)
	if err != nil || again.Description != first.Description {
		t.Fatalf("second read %+v, error %v", again, err)
	}
	after, err := os.Stat(first.Files[0])
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("the sheets were built twice")
	}
	if err := video.RemoveSheets(path); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
}
