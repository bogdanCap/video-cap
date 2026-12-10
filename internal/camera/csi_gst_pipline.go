package camera

import (
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	//"strconv"
	"sync"
	"time"
	"log"
	"bufio"
)

type CSIGstConfig struct {
	outputDir     string
	recWidth      int
	recHeight     int
	fps           uint32
	bitrateKbps   int // e.g., 12000 for 12 Mbps high-quality 1080p
	previewWidth  int
	previewHeight int
	previewFPS    int // e.g., 15 or 20
	chunkSeconds  int
}

type CSIGstPipeline struct {
	gstCmd    *exec.Cmd
	stdout    io.ReadCloser
	outputDir string

	previewW  int
	previewH  int
	frameSize int
	bufPool   sync.Pool

	mu sync.Mutex
}

func NewCSIGstPipeline(config CSIGstConfig) (*CSIGstPipeline, error) {
	if err := os.MkdirAll(config.outputDir, 0755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	bitrate := config.bitrateKbps
	if bitrate <= 0 {
		bitrate = 12000 // 12 Mbps default -> crisp picamera2-grade quality
	}

	previewFPS := config.previewFPS
	if previewFPS <= 0 {
		previewFPS = 15
	}

	// Prefix each run with a startup timestamp so restarts never overwrite old segments
	runPrefix := time.Now().Format("20060102_150405")
	segmentLocation := filepath.Join(config.outputDir, fmt.Sprintf("video_%s_%%04d.mp4", runPrefix))
	maxSizeTimeNs := uint64(config.chunkSeconds) * 1_000_000_000

	/* this is for csi - option 2
	args := []string{
		"-e",
		"-q",
		"nvarguscamerasrc", "sensor-id=0", "!",
		fmt.Sprintf("video/x-raw(memory:NVMM),width=%d,height=%d,framerate=%d/1", config.RecWidth, config.RecHeight, config.FPS), "!",
		"tee", "name=t",

		// --- STREAM 1: Hardware-Encoded H.264 Recording ---
		"t.", "!",
		"queue", "max-size-buffers=4", "leaky=downstream", "!",
		"nvv4l2h264enc", fmt.Sprintf("bitrate=%d", bitrate*1000), fmt.Sprintf("iframeinterval=%d", config.FPS), "!",
		"h264parse", "!",
		"splitmuxsink",
		"location=" + segmentLocation,
		fmt.Sprintf("max-size-time=%d", maxSizeTimeNs),
		"muxer-factory=mp4mux",
		"muxer-properties=properties,fragment-duration=1000",

		// --- STREAM 2: Hardware-Scaled RGBA Preview for Fyne ---
		"t.", "!",
		"queue", "max-size-buffers=2", "leaky=downstream", "!",
		"nvvidconv", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,format=RGBA", config.PreviewWidth, config.PreviewHeight), "!",
		"videorate", "!",
		fmt.Sprintf("video/x-raw,framerate=%d/1", previewFPS), "!",
		"fdsink", "fd=1", "sync=false",
	}*/

	/* for usb
	// Ubuntu 20.04 PC Development (USB Webcam via v4l2src + tee)
		args = []string{
			"-e", "-q",
			"v4l2src", "device=/dev/video0", "!",
			fmt.Sprintf("video/x-raw,width=%d,height=%d,framerate=%d/1", config.RecWidth, config.RecHeight, config.FPS), "!",
			"tee", "name=t",

			"t.", "!", "queue", "max-size-buffers=4", "leaky=downstream", "!",
			"videoconvert", "!",
			"x264enc", "speed-preset=superfast", fmt.Sprintf("bitrate=%d", bitrate), fmt.Sprintf("key-int-max=%d", config.FPS), "!",
			"video/x-h264,profile=high", "!", "h264parse", "!",
			"splitmuxsink", "location=" + segmentLocation, fmt.Sprintf("max-size-time=%d", maxSizeTimeNs),
			"muxer-factory=mp4mux", "muxer-properties=properties,fragment-duration=1000",

			"t.", "!", "queue", "max-size-buffers=2", "leaky=downstream", "!",
			"videorate", "!", "videoscale", "!",
			fmt.Sprintf("video/x-raw,width=%d,height=%d,framerate=%d/1", config.PreviewWidth, config.PreviewHeight, previewFPS), "!",
			"videoconvert", "!", "video/x-raw,format=RGBA", "!",
			"fdsink", "fd=1", "sync=false",
		}
	*/


	//this is for csi camera
	// Build single GStreamer pipeline with hardware ISP dual-stream:
	// - Stream 1: Full-resolution recording -> splitmuxsink (MP4 chunks)
	// - Stream 2: Hardware-downscaled preview -> RGBA on stdout (fd=1)
	/*
	args := []string{
		"-e", // Crucial: forces EOS on SIGINT so the active MP4 file finalizes cleanly!
		"-q", // Quiet stdout so only raw RGBA frames go to pipe:1
		"libcamerasrc", "name=src",

		// --- STREAM 1: High-Quality Recording ---
		"src.", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,framerate=%d/1", config.recWidth, config.recHeight, config.fps), "!",
		"queue", "max-size-buffers=4", "leaky=downstream", "!",
		"x264enc",
		"speed-preset=superfast",
		"pass=qual",
		"quantizer=18", // Constant quality CRF 18 (sharp, matches picamera2)
		fmt.Sprintf("bitrate=%d", bitrate),
		fmt.Sprintf("key-int-max=%d", config.fps), // 1 keyframe/sec
		"!",
		"video/x-h264,profile=high", "!",
		"h264parse", "!",
		"splitmuxsink",
		"location=" + segmentLocation,
		fmt.Sprintf("max-size-time=%d", maxSizeTimeNs),
		"muxer-factory=mp4mux",
		"muxer-properties=properties,fragment-duration=1000", // Crash-safe fragmented MP4

		// --- STREAM 2: Hardware-Scaled Live Preview for Fyne ---
		"src.", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,framerate=%d/1", config.previewWidth, config.previewHeight, previewFPS), "!",
		"queue", "max-size-buffers=2", "leaky=downstream", "!", // Drops stale preview frames automatically!
		"videoconvert", "!",
		"video/x-raw,format=RGBA", "!",
		"fdsink", "fd=1", "sync=false",
	}*/

	/*
	args := []string{
		"-e",
		"-q",
		"libcamerasrc", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,framerate=%d/1", config.recWidth, config.recHeight, config.fps), "!",
		"tee", "name=t",

		// --- STREAM 1: High-Quality Recording ---
		"t.", "!",
		"queue", "max-size-buffers=4", "!",
		"videoconvert", "!",
		"video/x-raw,format=I420", "!",
		"x264enc",
		"speed-preset=superfast",
		fmt.Sprintf("bitrate=%d", bitrate),
		fmt.Sprintf("key-int-max=%d", config.fps),
		"!",
		"video/x-h264,profile=high", "!",
		"h264parse", "!",
		"splitmuxsink",
		"location=" + segmentLocation,
		fmt.Sprintf("max-size-time=%d", maxSizeTimeNs),
		"muxer-factory=mp4mux",
		"muxer-properties=properties,fragment-duration=1000",

		// --- STREAM 2: Low-Res Live Preview for Fyne ---
		"t.", "!",
		"queue", "max-size-buffers=2", "leaky=downstream", "!",
		"videorate", "!",
		fmt.Sprintf("video/x-raw,framerate=%d/1", previewFPS), "!",
		"videoscale", "!",
		"videoconvert", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,format=RGBA", config.previewWidth, config.previewHeight), "!",
		"fdsink", "fd=1", "sync=false",
	}*/

	args := []string{
		"-e",
		"-q",
		"libcamerasrc", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,framerate=%d/1", config.recWidth, config.recHeight, config.fps), "!",
		"tee", "name=t",

		// --- STREAM 1: High-Quality Recording ---
		"t.", "!",
		"queue", "max-size-buffers=30", "!",
		"videoconvert", "!",
		"video/x-raw,format=I420", "!",
		"x264enc",
		"tune=zerolatency",
		"speed-preset=ultrafast",
		fmt.Sprintf("bitrate=%d", bitrate),
		fmt.Sprintf("key-int-max=%d", config.fps),
		"!",
		"h264parse", "!",
		"splitmuxsink",
		"location=" + segmentLocation,
		fmt.Sprintf("max-size-time=%d", maxSizeTimeNs),

		// --- STREAM 2: Low-Res Live Preview for Fyne ---
		"t.", "!",
		"queue", "max-size-buffers=2", "leaky=downstream", "!",
		"videorate", "!",
		fmt.Sprintf("video/x-raw,framerate=%d/1", previewFPS), "!",
		"videoscale", "!",
		"videoconvert", "!",
		fmt.Sprintf("video/x-raw,width=%d,height=%d,format=RGBA", config.previewWidth, config.previewHeight), "!",
		"fdsink", "fd=1", "sync=false",
	}


	gstCmd := exec.Command("gst-launch-1.0", args...)
	gstCmd.Stderr = os.Stderr

	//THIS IS ONLY FOR DEBUG
	gstStderr, err := gstCmd.StderrPipe()

	if err != nil {
		return nil, fmt.Errorf("gstreamer stderr pipe: %w", err)
	}

	gstOut, err := gstCmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("gstreamer stdout pipe: %w", err)
	}

	if err := gstCmd.Start(); err != nil {
		_ = gstOut.Close()
		return nil, fmt.Errorf("start gst-launch-1.0: %w", err)
	}

	go func() {
		//THIS IS ONLY FOR DEBUG
		scanner := bufio.NewScanner(gstStderr)
		scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
		for scanner.Scan() {
			log.Printf("[gst] %s", scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			log.Printf("[gst] stderr read error: %v", err)
		}
	}()

	frameSize := config.previewWidth * config.previewHeight * 4

	return &CSIGstPipeline{
		gstCmd:    gstCmd,
		stdout:    gstOut,
		outputDir: config.outputDir,
		previewW:  config.previewWidth,
		previewH:  config.previewHeight,
		frameSize: frameSize,
		bufPool: sync.Pool{
			New: func() any {
				return make([]byte, frameSize)
			},
		},
	}, nil
}

// Read returns one ready-to-render RGBA preview frame for Fyne.
func (c *CSIGstPipeline) Read() (FrameProcessDTO, error) {
	/*
	buf := c.bufPool.Get().([]byte)

	if _, err := io.ReadFull(c.stdout, buf); err != nil {
		c.bufPool.Put(buf)
		return FrameProcessDTO{}, fmt.Errorf("read preview RGBA frame: %w", err)
	}

	img := &image.RGBA{
		Pix:    buf,
		Stride: c.previewW * 4,
		Rect:   image.Rect(0, 0, c.previewW, c.previewH),
	}

	return FrameProcessDTO{
		Image: img,
	}, nil*/

	if c.frameSize <= 0 {
		return FrameProcessDTO{}, fmt.Errorf("invalid preview size: %dx%d", c.previewW, c.previewH)
	}

	c.mu.Lock()
	stdout := c.stdout
	c.mu.Unlock()
	if stdout == nil {
		return FrameProcessDTO{}, io.EOF
	}

	buf := c.bufPool.Get().([]byte)
	if _, err := io.ReadFull(stdout, buf); err != nil {
		c.bufPool.Put(buf)
		return FrameProcessDTO{}, fmt.Errorf("read preview RGBA frame: %w", err)
	}

	return FrameProcessDTO{
		Image: &image.RGBA{
			Pix:    buf,
			Stride: c.previewW * 4,
			Rect:   image.Rect(0, 0, c.previewW, c.previewH),
		},
	}, nil
}

// ReleaseFrame returns the pixel slice back to the pool after Fyne renders it.
func (c *CSIGstPipeline) ReleaseFrame(img *image.RGBA) {
	if img != nil && len(img.Pix) == c.frameSize {
		c.bufPool.Put(img.Pix)
	}
}

func (c *CSIGstPipeline) Stop() error {
	c.mu.Lock()
	gst := c.gstCmd
	stdout := c.stdout
	c.gstCmd = nil
	c.stdout = nil
	c.mu.Unlock()

	// Drain stdout in background so GStreamer never blocks on pipe:1 during EOS flush
	if stdout != nil {
		go func() {
			_, _ = io.Copy(io.Discard, stdout)
			_ = stdout.Close()
		}()
	}

	// Send SIGINT: because of "-e", GStreamer sends EOS through splitmuxsink
	// and writes a valid MP4 trailer before exiting!
	if gst != nil && gst.Process != nil {
		_ = gst.Process.Signal(os.Interrupt)
		_ = gst.Wait()
	}

	// Clean up any tiny stub MP4 files (< 10 KB)
	entries, err := os.ReadDir(c.outputDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".mp4" {
				continue
			}
			info, err := entry.Info()
			if err == nil && info.Size() < 10*1024 {
				_ = os.Remove(filepath.Join(c.outputDir, entry.Name()))
			}
		}
	}

	return nil
}

func (c *CSIGstPipeline) Close() error {
	return c.Stop()
}
