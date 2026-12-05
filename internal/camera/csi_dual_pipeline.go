package camera

import (
	"fmt"
	"image"
	//"time"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
)

type CSIDualConfig struct {
	outputDir string
	recWidth,
	recHeight int
	fps uint32
	previewWidth,
	previewHeight int
	chunkSeconds int
}

type CSIDualPipeline struct {
	rpicamCmd *exec.Cmd
	ffmpegCmd *exec.Cmd
	stdout    io.ReadCloser

	previewW  int
	previewH  int
	frameSize int

	mu sync.Mutex
}

func NewCSIDualPipeline(
	config CSIDualConfig,
) (*CSIDualPipeline, error) {
	/* this only need for v1
	if config.recWidth%64 != 0 || config.recHeight%16 != 0 {
		return nil, fmt.Errorf("recWidth must be divisible by 64 and recHeight by 16 for zero-padding YUV420")
	}*/

	if err := os.MkdirAll(config.outputDir, 0755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	// 1. rpicam-vid outputs raw YUV420 to stdout
	/*v1
	rpicamCmd := exec.Command(
		"rpicam-vid",
		"-t", "0",
		"-n",
		"--flush",
		"--codec", "yuv420",
		"--width", strconv.Itoa(config.recWidth),
		"--height", strconv.Itoa(config.recHeight),
		"--framerate", strconv.FormatUint(uint64(config.fps), 10),
		"-o", "-",
	)*/

	/*v2 workng option with batter quality then v1
	rpicamCmd := exec.Command(
		"rpicam-vid",
		"-t", "0",
		"-n",
		"--flush",
		"--codec", "libav",
		"--libav-format", "mpegts",
		"--libav-video-codec", "libx264",
		"--libav-video-codec-opts", "preset=ultrafast;tune=zerolatency;crf=20", //18 = higher quality / larger files, 20 = great quality, 23 = smaller files
		"--width", strconv.Itoa(config.recWidth),
		"--height", strconv.Itoa(config.recHeight),
		"--framerate", strconv.FormatUint(uint64(config.fps), 10),
		"--intra", "2", // Keyframe every 6 frames -> 5 smooth preview FPS without decoding all 30fps
		"-o", "-",
	)*/

	/* v3 works not good
	rpicamCmd := exec.Command(
		"rpicam-vid",
		"-t", "0",
		"-n",
		"--flush",
		"--codec", "libav",
		"--libav-format", "mpegts",
		"--libav-video-codec", "libx264",
		"--libav-video-codec-opts", "preset=veryfast;profile=high;crf=19",
		"--width", strconv.Itoa(config.recWidth),
		"--height", strconv.Itoa(config.recHeight),
		"--framerate", strconv.FormatUint(uint64(config.fps), 10),
		"--intra", strconv.FormatUint(uint64(config.fps), 10), // 1 keyframe/sec = high detail!
		"-o", "-",
	)*/
	/*
	rpicamCmd := exec.Command(
		"rpicam-vid",
		"-t", "0",
		"-n",
		"--flush",
		"--codec", "h264",
		"--inline", // Inserts SPS/PPS headers at every keyframe for clean segmentation
		"--profile", "high",
		"--level", "4.2",
		"--bitrate", "10000000", // 10 Mbps (same default as picamera2 H264Encoder high quality)
		"--width", strconv.Itoa(config.recWidth),
		"--height", strconv.Itoa(config.recHeight),
		"--framerate", strconv.FormatUint(uint64(config.fps), 10),
		"--intra", strconv.FormatUint(uint64(config.fps), 10), // 1 keyframe/sec (high sharpness!)
		"-o", "-",
	)*/
	rpicamCmd := exec.Command(
		"rpicam-vid",
		"-t", "0",
		"-n",
		"--flush",
		"--codec", "libav",
		"--libav-format", "mpegts",
		"--libav-video-codec", "libx264",
		"--libav-video-codec-opts", "preset=veryfast;profile=high;crf=20",
		"--width", strconv.Itoa(config.recWidth),
		"--height", strconv.Itoa(config.recHeight),
		"--framerate", strconv.FormatUint(uint64(config.fps), 10),
		"--intra", strconv.FormatUint(uint64(config.fps), 10), // 1 keyframe/sec = high quality & clean segments
		"-o", "-",
	)

	rpicamOut, err := rpicamCmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("rpicam stdout pipe: %w", err)
	}
	rpicamCmd.Stderr = os.Stderr

	// 2. FFmpeg reads rpicam-vid's stdout directly and splits into:
	//    Output 1: 1-minute MP4 segments on disk
	//    Output 2: Lightweight RGBA frames on pipe:1 for FynePreview

	/*
	*/
	/*
	timestamp := time.Now().Format(
		"20060102_150405",
	)

	segmentPattern := filepath.Join(
		config.outputDir,
		fmt.Sprintf(
			"video_%s.mp4",
			timestamp,
		),
	)*/
	//segmentPattern := filepath.Join(config.outputDir, "video_%Y%m%d_%H%M%S.mp4")
	segmentPattern := filepath.Join(config.outputDir, "video_%Y%m%d_%H%M%S.mp4")

	/* v1
	ffmpegCmd := exec.Command(
		"ffmpeg",
		"-y",

		// --- INPUT: Raw YUV420 stream from rpicam-vid (pipe:0 / stdin) ---
		"-f", "rawvideo",
		"-pix_fmt", "yuv420p",
		"-s", fmt.Sprintf("%dx%d", config.recWidth, config.recHeight),
		"-r", strconv.FormatUint(uint64(config.fps), 10),
		"-i", "pipe:0",

		// --- OUTPUT 1: 1-minute crash-safe MP4 segments on disk ---
		"-c:v", "libx264",
		"-preset", "ultrafast",
		"-tune", "zerolatency",
		"-g", strconv.FormatUint(uint64(config.fps), 10), // Keyframe every 1 second
		"-pix_fmt", "yuv420p",
		"-f", "segment",
		"-segment_time", strconv.Itoa(config.chunkSeconds), // 60 for 1-minute chunks
		"-segment_format", "mp4",
		//"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		"-segment_format_options", "movflags=+faststart",
		"-strftime", "1",
		"-reset_timestamps", "1",
		segmentPattern,

		// --- OUTPUT 2: Lightweight RGBA preview stream to Go (pipe:1 / stdout) ---
		"-vf", fmt.Sprintf("scale=%d:%d,fps=20", config.previewWidth, config.previewHeight),
		"-f", "rawvideo",
		"-pix_fmt", "rgba",
		"pipe:1",
	)*/

	/* v2 working with batter quality than v1
	ffmpegCmd := exec.Command(
		"ffmpeg",
		"-y",
		"-skip_frame", "nokey", // Skips non-keyframes ONLY for Output 2 decoder; Output 1 gets all 30fps!
		"-f", "mpegts",
		"-i", "pipe:0",

		// OUTPUT 1: Identical quality & smoothness to test.mp4, split into segments
		"-map", "0:v:0",
		"-c:v", "copy",
		"-f", "segment",
		"-segment_time", strconv.Itoa(config.chunkSeconds),
		"-segment_format", "mp4",
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		"-strftime", "1",
		"-reset_timestamps", "1",
		segmentPattern,

		// OUTPUT 2: Lightweight RGBA frames for Fyne preview
		"-map", "0:v:0",
		"-vf", fmt.Sprintf("scale=%d:%d:flags=fast_bilinear", config.previewWidth, config.previewHeight),
		"-f", "rawvideo",
		"-pix_fmt", "rgba",
		"pipe:1",
	)*/
	
	// 2. FFmpeg: Copies full quality to MP4 segments + smooth 15fps preview without nokey choppiness
	/*v3 - works not good
	ffmpegCmd := exec.Command(
		"ffmpeg",
		"-y",
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-f", "mpegts",
		"-i", "pipe:0",

		// OUTPUT 1: Full 30fps picamera2-grade MP4 segments
		"-map", "0:v:0",
		"-c:v", "copy",
		"-f", "segment",
		"-segment_time", strconv.Itoa(config.chunkSeconds),
		"-segment_format", "mp4",
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		"-strftime", "1",
		"-reset_timestamps", "1",
		segmentPattern,

		// OUTPUT 2: Smooth 15 FPS RGBA preview for Fyne
		"-map", "0:v:0",
		"-vf", fmt.Sprintf("fps=15,scale=%d:%d:flags=fast_bilinear", config.previewWidth, config.previewHeight),
		"-f", "rawvideo",
		"-pix_fmt", "rgba",
		"pipe:1",
	)*/

	/*
	ffmpegCmd := exec.Command(
		"ffmpeg",
		"-y",
		"-use_wallclock_as_timestamps", "1", // Gives raw H264 exact timestamps -> smooth MP4 playback!
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-threads", "2", // Limit preview decoder to 2 CPU cores so encoder never starves
		"-f", "h264",
		"-i", "pipe:0",

		// OUTPUT 1: Zero-CPU stream copy to 1-minute MP4 segments (100% native quality!)
		"-map", "0:v:0",
		"-c:v", "copy",
		"-f", "segment",
		"-segment_time", strconv.Itoa(config.chunkSeconds),
		"-segment_format", "mp4",
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		"-strftime", "1",
		"-reset_timestamps", "1",
		segmentPattern,

		// OUTPUT 2: Smooth 15 FPS 320x240 RGBA preview for Fyne
		"-map", "0:v:0",
		"-vf", fmt.Sprintf("fps=15,scale=%d:%d:flags=fast_bilinear", config.previewWidth, config.previewHeight),
		"-f", "rawvideo",
		"-pix_fmt", "rgba",
		"pipe:1",
	)*/
	ffmpegCmd := exec.Command(
		"ffmpeg",
		"-y",
		"-fflags", "nobuffer",
		"-flags", "low_delay",
		"-threads", "2", // Keeps preview decoder from starving recording!
		"-f", "mpegts",
		"-i", "pipe:0",

		// OUTPUT 1: Smooth, non-freezing MP4 segments with real timestamps
		"-map", "0:v:0",
		"-c:v", "copy",
		"-f", "segment",
		"-segment_time", strconv.Itoa(config.chunkSeconds),
		"-segment_format", "mp4",
		"-segment_format_options", "movflags=+frag_keyframe+empty_moov+default_base_moof",
		"-strftime", "1",
		"-reset_timestamps", "1",
		segmentPattern,

		// OUTPUT 2: Fast 15 FPS RGBA preview for Fyne
		"-map", "0:v:0",
		"-vf", fmt.Sprintf("fps=15,scale=%d:%d:flags=fast_bilinear", config.previewWidth, config.previewHeight),
		"-f", "rawvideo",
		"-pix_fmt", "rgba",
		"pipe:1",
	)

	// Wire rpicam-vid stdout -> FFmpeg stdin directly in OS kernel
	ffmpegCmd.Stdin = rpicamOut
	ffmpegCmd.Stderr = os.Stderr

	ffmpegOut, err := ffmpegCmd.StdoutPipe()
	if err != nil {
		_ = rpicamOut.Close()
		return nil, fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}

	if err := rpicamCmd.Start(); err != nil {
		_ = rpicamOut.Close()
		_ = ffmpegOut.Close()
		return nil, fmt.Errorf("start rpicam-vid: %w", err)
	}

	if err := ffmpegCmd.Start(); err != nil {
		_ = rpicamCmd.Process.Kill()
		_ = rpicamOut.Close()
		_ = ffmpegOut.Close()
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}

	// Close parent's copy of rpicamOut now that ffmpegCmd has inherited it
	_ = rpicamOut.Close()

	return &CSIDualPipeline{
		rpicamCmd: rpicamCmd,
		ffmpegCmd: ffmpegCmd,
		//this need for preview
		stdout:    ffmpegOut,
		previewW:  config.previewWidth,
		previewH:  config.previewHeight,
		frameSize: config.previewWidth * config.previewHeight * 4, // 4 bytes per pixel (RGBA)
	}, nil
}

// Read returns one ready-to-render RGBA preview frame.
func (c *CSIDualPipeline) Read() (FrameProcessDTO, error) {
	buf := make([]byte, c.frameSize)

	if _, err := io.ReadFull(c.stdout, buf); err != nil {
		return FrameProcessDTO{}, fmt.Errorf("read preview RGBA frame: %w", err)
	}

	// Zero-copy wrap directly into *image.RGBA!
	img := &image.RGBA{
		Pix:    buf,
		Stride: c.previewW * 4,
		Rect:   image.Rect(0, 0, c.previewW, c.previewH),
	}

	return FrameProcessDTO{
		Image: img,
	}, nil
}

func (c *CSIDualPipeline) Stop() error {
	/*
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.rpicamCmd != nil && c.rpicamCmd.Process != nil {
		_ = c.rpicamCmd.Process.Kill()
	}
	if c.ffmpegCmd != nil && c.ffmpegCmd.Process != nil {
		_ = c.ffmpegCmd.Process.Kill()
	}
	return nil*/
	

	/*
	c.mu.Lock()
	defer c.mu.Unlock()

	// 1. Stop rpicam-vid cleanly so it flushes remaining frames and closes the pipe (EOF)
	if c.rpicamCmd != nil && c.rpicamCmd.Process != nil {
		_ = c.rpicamCmd.Process.Signal(os.Interrupt)
		_ = c.rpicamCmd.Wait()
		c.rpicamCmd = nil
	}

	// 2. Wait for FFmpeg to receive EOF, flush the remaining frames, and finalize the MP4
	if c.ffmpegCmd != nil {
		_ = c.ffmpegCmd.Wait()
		c.ffmpegCmd = nil
	}

	if c.stdout != nil {
		_ = c.stdout.Close()
		c.stdout = nil
	}

	return nil
	*/

	c.mu.Lock()
	rpicam := c.rpicamCmd
	ffmpeg := c.ffmpegCmd
	stdout := c.stdout
	c.rpicamCmd = nil
	c.ffmpegCmd = nil
	c.stdout = nil
	c.mu.Unlock()

	// 1. Drain any remaining preview bytes from ffmpeg's stdout in the background
	// so FFmpeg never blocks on a full stdout pipe while shutting down.
	if stdout != nil {
		go func() {
			_, _ = io.Copy(io.Discard, stdout)
			_ = stdout.Close()
		}()
	}

	// 2. Stop rpicam-vid immediately. Because rpicam-vid only outputs raw YUV420,
	// killing it immediately closes its stdout pipe and sends a clean EOF to FFmpeg's stdin!
	if rpicam != nil && rpicam.Process != nil {
		//for v1
		//_ = rpicam.Process.Kill()
		//v2
		_ = rpicam.Process.Signal(os.Interrupt)
		_ = rpicam.Wait()
	}

	// 3. Now that FFmpeg received EOF on stdin and its stdout is draining,
	// FFmpeg flushes the last frames, writes the MP4 trailer, and exits in ~100ms.
	if ffmpeg != nil {
		_ = ffmpeg.Wait()
	}

	//TODO check this - this delete empty video
	// At the very end of Stop(), right after ffmpeg.Wait():
	entries, err := os.ReadDir("recordings")
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".mp4" {
				continue
			}
			info, err := entry.Info()
			// Any MP4 under 10 KB has zero playable video frames (empty stub)
			if err == nil && info.Size() < 10*1024 {
				_ = os.Remove(filepath.Join("recordings", entry.Name()))
			}
		}
	}

	return nil
}

func (c *CSIDualPipeline) Close() error {
	_ = c.Stop()

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.stdout != nil {
		_ = c.stdout.Close()
	}
	if c.rpicamCmd != nil {
		_ = c.rpicamCmd.Wait()
	}
	if c.ffmpegCmd != nil {
		_ = c.ffmpegCmd.Wait()
	}
	return nil
}
