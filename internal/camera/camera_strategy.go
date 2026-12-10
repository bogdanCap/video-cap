package camera

import (
    "fmt"
)

type CameraConfig struct {
    Type        CameraType
    DevicePath  string
    Width       int
    Height      int
    FPS         uint32

    //this is only for csi_dual
    PreviewWidth,
	PreviewHeight int
	ChunkSeconds int
}

type CameraStrategy struct{}

func NewCameraStrategy() *CameraStrategy {
    return &CameraStrategy{}
}

func (f *CameraStrategy) Create(
    config CameraConfig,
) (Camera, error) {

    switch config.Type {

    case CSIType:
        return NewCSICamera(
            config.Width,
            config.Height,
            config.FPS,
        )
    case CSIDualType:
        /*
        return NewCSIDualPipeline(
            CSIDualConfig{
                outputDir: "recordings",
                recWidth: config.Width,
                recHeight: config.Height,
                fps: config.FPS,
                previewWidth: config.PreviewWidth,
                previewHeight: config.PreviewHeight,
                chunkSeconds: config.ChunkSeconds,
            },
        )*/
        //GStream
        return NewCSIGstPipeline(
            /*
            
        Scenario	         fps	bitrateKbps	speed-preset	Approx. size / min
        Static / indoor      30	   6000	       superfast	     ~45 MB
        General handheld      30	9000	    superfast	~68 MB
        Fast motion / foliage   30	12000    	veryfast	~90 MB
        Low light / high FPS 60	14000	       ultrafast	~105 MB

            */
            CSIGstConfig{
                outputDir: "recordings",
                recWidth: config.Width,
                recHeight: config.Height,
                fps: config.FPS,
                bitrateKbps: 9000,
                previewWidth: config.PreviewWidth,
                previewHeight: config.PreviewHeight,
                previewFPS: 25,
                chunkSeconds: config.ChunkSeconds,
            },
        )
    case USBType:
		if config.DevicePath == "" {
            return nil, fmt.Errorf("USB camera device path is required")
        }

        return NewV4LCamera(
            config.DevicePath,
            config.Width,
            config.Height,
            config.FPS,
        )

    default:
        return nil, fmt.Errorf(
            "unsupported camera type: %s",
            config.Type,
        )
    }
}
