package ui

import (
	"context"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"

	"github.com/bogdanCap/video-cap/internal/camera"
	"github.com/bogdanCap/video-cap/internal/preview"
	"github.com/bogdanCap/video-cap/internal/recording"
	"github.com/bogdanCap/video-cap/internal/worker"
	"github.com/bogdanCap/video-cap/internal/service"
)

type WindowService struct {
	Window fyne.Window
}

func NewUIService(
	cancelCtx context.Context,
	cancelCtxFunc context.CancelFunc, 
	recorder recording.Recorder, 
	cam camera.Camera,
	virtualCameraWorker *worker.VirtualCameraWorker,
	frameProcessingWorker *worker.FrameProcessingWorker,
	cameraWorker worker.CameraWorker,
	videoPreview *preview.FynePreview,
	cameraType camera.CameraType,
) *WindowService {
	myApp := app.New()

	myWindow := myApp.NewWindow(
		"Recorder",
	)

	videoControlService := service.NewVideoControlService(
		cancelCtx,
		cancelCtxFunc,
		recorder,
        cam,
        cameraWorker,
        frameProcessingWorker,
		virtualCameraWorker,
		//callback to close fyne window
		func() {
			myWindow.Close()
		},
		cameraType,
	)

    content := container.NewBorder(
        nil,
        videoControlService.Buttons(),
        nil,
        nil,
        videoPreview.Widget(),
    )

    myWindow.SetContent(content)

    myWindow.Resize(
        fyne.NewSize(800, 480),
		//fyne.NewSize(320, 240),
    )

    return &WindowService{
        Window: myWindow,
    }
}

func (s *WindowService) Start() {
	s.Window.ShowAndRun()
}

func (s *WindowService) Close() {
	s.Window.Close()
}
