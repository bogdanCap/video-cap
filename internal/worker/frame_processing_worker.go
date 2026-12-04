package worker

import (
	"context"
	"log"
	"time"
	"sync"
	"errors" 
	"image"
	//"bytes"
	//"image/jpeg"

	"github.com/bogdanCap/video-cap/internal/preview"
	"github.com/bogdanCap/video-cap/internal/recording"
	"github.com/bogdanCap/video-cap/internal/motiontracker"
	"github.com/bogdanCap/video-cap/internal/camera"
)

const previewTimeout = 100 * time.Millisecond
const recordingTimeout = 40 * time.Millisecond


type FrameProcessingWorker struct {
	preview  *preview.FynePreview
	recorder recording.Recorder
	faceMotion *motiontracker.MotionTracker

	previewChan   chan image.Image/*[]byte*/
	recordingChan chan []byte
	faceMotionChan chan image.Image/*[]byte*///chan detection.Face
	virtualCameraChan chan []byte

	wg sync.WaitGroup
	//protect from - two goroutines could write to the same FFmpeg stdin at the same time.
	recordingMu sync.Mutex
}

func NewFrameProcessingWorker(
	videoPreview *preview.FynePreview,
	recorder recording.Recorder,
	faceMotion *motiontracker.MotionTracker,
) *FrameProcessingWorker {
	return &FrameProcessingWorker{
		preview:  videoPreview,
		recorder: recorder,
		faceMotion: faceMotion,

		// Small buffer because preview can drop frames.
		previewChan: make(chan image.Image/*[]byte*/, 1),

		// Larger buffer because recording must not drop frames.
		recordingChan: make(chan []byte, 30),

		faceMotionChan: make(chan image.Image/*[]byte*/, 1),

		virtualCameraChan: make(chan []byte, 1),
	}
}

// VirtualCameraFrames exposes a receive-only channel to the virtual camera worker.
func (w *FrameProcessingWorker) GetVirtualCameraFrame() <-chan []byte {
	return w.virtualCameraChan
}

func (w *FrameProcessingWorker) ConsumeJob(
	ctx context.Context, 
	motionTrackingResultChan chan<- motiontracker.MotionResult,
	isMoveDetectChan <-chan bool,
	moveAnableDetectChan <-chan bool,
) {
	workersList := []func(){
	    func() {
		    w.previewWorker(ctx)
	    },
		//TEST without comment for CSI
	    func() {
		    w.recordingWorker(ctx, isMoveDetectChan, moveAnableDetectChan)
	    },
	    func() {
		    w.motionTrackerWorker(ctx, motionTrackingResultChan)
		},
	}

	for _, worker := range workersList {
		//run goroutins with wg.Add and wg.Done
		w.wg.Go(func() {
			worker()
		})
	}
}

func (w *FrameProcessingWorker) Wait() {
	w.wg.Wait()
}

func (w *FrameProcessingWorker) ProduceJob(
	ctx context.Context,
	frameChan <-chan camera.FrameProcessDTO/*[]byte*/,
	//frame []byte,
	//faceFrame detection.Face,
) {
	for {
		select {
		case <-ctx.Done():
			log.Println("produce frame stopped")

			return

		case frame, ok := <-frameChan:
			if !ok {
				return
			}

			/*
			var outBuf bytes.Buffer
			completFrameByteErr := jpeg.Encode(
				&outBuf, 
				frame, 
				&jpeg.Options{Quality: 75},
			)

			if completFrameByteErr != nil {
				log.Println("camera frame flip convert to byte: ", completFrameByteErr)
				
				return
			}
			frameByte := outBuf.Bytes()*/

			

			select {
			case w.previewChan <- frame.Image:
			default:
				// 1. Preview: always keep only the newest frame, never block
				select {
				case <-w.previewChan: // Drain old frame
				default:
				}
				select {
				case w.previewChan <- frame.Image: // Push newest frame
				default:
				}
			}
			//w.previewChan <- frame.Image // Always keep the latest frame ready

			if len(frame.JPEGBytes) > 0 {
				//this need only for csi camera
				select {
				case w.recordingChan <- frame.JPEGBytes:
				//case <-ctx.Done():
				//	return
				default:
					//TODO in this case video can slow down and if it happend need not to drop frame and delete default logic and return case
					// Drop frame if recording is busy.
				}
			}
			

			select {
			case w.faceMotionChan <- frame.Image://frame.JPEGBytes:
			//case <-ctx.Done():
			//	return
			default:
   				select {
				case <-w.faceMotionChan: // Drain old frame
				default:
				}
				select {
				case w.faceMotionChan <- frame.Image: // Push newest frame
				default:
				}
			}

			// Virtual camera has its own channel.
			// Don't block the main pipeline if FFmpeg is slow or disabled.
			
			//TEST without comment for CSI
			select {
			case w.virtualCameraChan <- frame.JPEGBytes:
			default:
				select {
				case <-w.virtualCameraChan: // Drain old frame
				default:
				}
				select {
				case w.virtualCameraChan <- frame.JPEGBytes: // Push newest frame
				default:
				}
			}
		}
	}
}

func (w *FrameProcessingWorker) previewWorker(
	cancelCtx context.Context,
) {
	for {
		select {
		case <-cancelCtx.Done():
			log.Println("preview worker stopped")
			return

		case frame, ok := <-w.previewChan:
			if !ok {
				return
			}
			////preview logic withut goroutines
            if err := w.preview.ShowFrame(frame); err != nil {
                log.Println("preview:", err)
            }
			////
			
			//LOGIC for preview Timeout 
			/*
			done := make(chan error, 1)

			// Run ShowFrame in another goroutine - this needed for timeout - if ShowFrame freez - code continue to work.
			go func() {
				done <- w.preview.ShowFrame(frame)
			}()

			//timer := time.NewTimer(previewTimeout)

			//TODO check this logic id ShowFrame works slower than 100ml what happend
			timeoutCtx, cancel := context.WithTimeout(cancelCtx, previewTimeout)
			defer cancel() // Automatically cleans up no matter which case matches

			select {
			case err := <-done:
				if err != nil { log.Println("preview:", err) }
			case <-timeoutCtx.Done():
				if errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) {
					log.Println("preview timeout - skip current job")
				} else {
					log.Println("preview worker stopped")
					// Note: you'll need standard control flow variables if you intend 
					// to 'return' or 'break' the outer loop from here.
				}
			}*/

			/*
			select {
			case err := <-done:
				timer.Stop()

				if err != nil {
					log.Println("preview:", err)
				}

			case <-timer.C:
				log.Println("preview timeout - skip current job")

				// Do not wait for ShowFrame().
				// Continue the for loop and receive the next frame.

			case <-ctx.Done():
				timer.Stop()

				log.Println("preview worker stopped")
				return
			}*/
		}
	}
}

func (w *FrameProcessingWorker) recordingWorker(
	cancelCtx context.Context,
	chanIsMoveDetect <-chan bool,
	chanMoveAnableDetect <-chan bool,
) {
	var (
		isMoveDetected bool
		moveDetectAnabled bool
	)

	for {
		select {
		case isMoveDetected = <-chanIsMoveDetect:
			//startRecord = isMoveDetected
			//log.Println("motion detection:", isMoveDetected)
		case moveDetectAnabled = <-chanMoveAnableDetect:
			//startRecord = isMoveDetected
			//log.Println("motion enabled:", chanMoveAnableDetect)
		case <-cancelCtx.Done():
			//stop button (cancel) logic
			// Process all frames that are already
			// waiting in recordingChan.
			for {
				select {
				case frame, ok := <-w.recordingChan:
					if !ok {
						log.Println("recording worker stopped")
						return
					}

					//in case when using CSIDualPipeline this goroutines do not need and frame is empty - recording going directly with rpicam-vid
					//if len(frame) == 0 {
					//	continue // Skips processing below and moves to the next frame
					//}

					//if move detection is enabled - we need this to stop record if move end
					//TODO this is stop button and i think this logic do not need here
					if moveDetectAnabled {
						if !isMoveDetected {
							//log.Println("stop record", chanMoveAnableDetect)
							continue
						}
					}

					if err := w.writeFrame(frame); err != nil {
						log.Println("recording:", err)
					}

				default:
					log.Println("recording worker stopped")
					return
				}
			}
		case frame, ok := <-w.recordingChan:
			if !ok {
				return
			}

			// Don't record if there is no movement.
			//if move detection is enabled - we need this to stop record if move end
			if moveDetectAnabled {
				if !isMoveDetected {
					//log.Println("stop record", chanMoveAnableDetect)
					continue
				}
			}
			

			
			if err := w.recorder.WriteFrame(frame); err != nil {
                log.Println("recording:", err)
                return
            }


			//logic with timeout
			/*
			done := make(chan error, 1)

			//TODO in future i think batter not to use goroutines here (Your timeout protects the recording worker, but not the underlying FFmpeg operation.)
			// Run WriteFrame in another goroutine, this needed for timeout - if ShowFrame freez - code continue to work.
			go func() {
				done <- w.writeFrame(frame)
			}()

			//timer := time.NewTimer(recordingTimeout)
			timeoutCtx, cancel := context.WithTimeout(cancelCtx, recordingTimeout)

			select {
			case err := <-done:
				if err != nil { 
					log.Println("recording:", err)
				}
			case <-timeoutCtx.Done():
				if errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) {
					log.Println("recording timeout - skip current job")

					//TODO for Future need to add Abort() methid into w.Abort()
    				continue
				} else {
					log.Println("recording worker stopped")
					// Note: you'll need standard control flow variables if you intend 
					// to 'return' or 'break' the outer loop from here.
				}
			}

			cancel() // Automatically cleans up no matter which case matches
			*/
			

			/*
			select {
			case err := <-done:
				//frame save and its ok
				timer.Stop()

				if err != nil {
					log.Println("recording:", err)
				}

			case <-timer.C:
				log.Println("recording timeout - skip current job")

				// Do not wait for WriteFrame().
				// Continue the for loop and receive the next frame.

			case <-cancelCtx.Done():
				//Context cancellation -> main.go -> cancel()
				timer.Stop()
				return
			}*/
		}
	}
}

func (w *FrameProcessingWorker) motionTrackerWorker(
	cancelCtx context.Context,
	chanFaceMotionResultChan chan<- motiontracker.MotionResult,
) {
	for {
		select {
		case <-cancelCtx.Done():
			log.Println("face motion worker stopped")
			return

		case frame, ok := <-w.faceMotionChan:
			if !ok {
				return
			}

			type trackingResponseDTO struct {
				isMoving bool
				//face     detection.Face
				err      error
			}
			chanTrackingResponseDTO := make(chan trackingResponseDTO, 1)

			//done := make(chan bool, 1)

			// Run ShowFrame in another goroutine - this needed for timeout - if ShowFrame freez - code continue to work.
			//TODO for this logic need to test without goroutines - this used for timeout - but need to use timer instead
			/*
			timer := time.NewTimer(1 * time.Second)
			defer timer.Stop()

			for {
				// Reset the timer at the start of every iteration
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(1 * time.Second)

				select {
				case <-cancelCtx.Done():
					isMoving, err := w.faceMotion.TrackMovement(frame)

					//log.Println("face is move:  ", isMoving)

					if err != nil {
					//	continue
						log.Println("error to track face motion:  ", err)
					}

					chanTrackingResponseDTO <- trackingResponseDTO{
						isMoving: isMoving,
						//face:     matchedFace,
						err:      err,
					}

					timeoutCtx, cancel := context.WithTimeout(cancelCtx, previewTimeout)
					defer cancel() // Automatically cleans up no matter which case matches

					select {
					case trackMove := <-chanTrackingResponseDTO:
						if trackMove.err != nil { 
							//log.Println("recording:", err)
							log.Println("preview:", trackMove.err)
							continue
						}

						// ✅ FIXED: Pure non-blocking send. No read operations on send-only channel.
						select {
						case chanFaceMotionResultChan <- motiontracker.MotionResult{
							IsMoving: trackMove.isMoving,
							//Face:     out.face,
						}:
							//log.Println("event caught before send event to side button")
						
						default:
							// If the "Face detect" button loop hasn't started yet or is full,
							// it hits this default case and drops the frame gracefully so the 
							// main camera/recording loop never freezes.

							log.Println("chanFaceMotionResultChan is full or UI loop is inactive - frame dropped")
						}
					case <-timeoutCtx.Done():
						if errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) {
							log.Println("preview timeout - skip current job")
						} else {
							//log.Println("recording worker stopped")
							log.Println("preview worker stopped")
							return
							// Note: you'll need standard control flow variables if you intend 
							// to 'return' or 'break' the outer loop from here.
						}
					}

				case frame, ok := <-w.faceMotionChan:
					fmt.Println("Processed:", msg)
				case <-timer.C:
					fmt.Println("Iteration took > 1s waiting for data, dropping iteration...")
					continue // Moves to the next iteration
				}
			}
			*/
			go func() {
				isMoving, err := w.faceMotion.TrackMovement(frame)

				//log.Println("face is move:  ", isMoving)

				if err != nil {
				//	continue
					log.Println("error to track face motion:  ", err)
				}

				chanTrackingResponseDTO <- trackingResponseDTO{
					isMoving: isMoving,
					//face:     matchedFace,
					err:      err,
				}
				
			}()

			//timer := time.NewTimer(previewTimeout)

			timeoutCtx, cancel := context.WithTimeout(cancelCtx, previewTimeout)
			defer cancel() // Automatically cleans up no matter which case matches

			select {
			case trackMove := <-chanTrackingResponseDTO:
				if trackMove.err != nil { 
					//log.Println("recording:", err)
					log.Println("preview:", trackMove.err)
					continue
				}

				// ✅ FIXED: Pure non-blocking send. No read operations on send-only channel.
				select {
				case chanFaceMotionResultChan <- motiontracker.MotionResult{
					IsMoving: trackMove.isMoving,
					//Face:     out.face,
				}:
					//log.Println("event caught before send event to side button")
				
				default:
					// If the "Face detect" button loop hasn't started yet or is full,
					// it hits this default case and drops the frame gracefully so the 
					// main camera/recording loop never freezes.

					log.Println("chanFaceMotionResultChan is full or UI loop is inactive - frame dropped")
				}
			case <-timeoutCtx.Done():
				if errors.Is(timeoutCtx.Err(), context.DeadlineExceeded) {
					log.Println("preview timeout - skip current job")
				} else {
					//log.Println("recording worker stopped")
					log.Println("preview worker stopped")
					return
					// Note: you'll need standard control flow variables if you intend 
					// to 'return' or 'break' the outer loop from here.
				}
			}

			/*
			select {
			case out := <-done:
				timer.Stop()

				if out.err != nil {
					log.Println("preview:", out.err)
					continue
				}
				
				// ✅ FIXED: Pure non-blocking send. No read operations on send-only channel.
				select {
				case chanFaceMotionResultChan <- motiontracker.MotionResult{
					IsMoving: out.isMoving,
					//Face:     out.face,
				}:
					//log.Println("event caught before send event to side button")
				
				default:
					// If the "Face detect" button loop hasn't started yet or is full,
					// it hits this default case and drops the frame gracefully so the 
					// main camera/recording loop never freezes.

					log.Println("chanFaceMotionResultChan is full or UI loop is inactive - frame dropped")
				}
			case <-timer.C:
				log.Println("preview timeout - skip current job")

				// Do not wait for ShowFrame().
				// Continue the for loop and receive the next frame.

			case <-ctx.Done():
				timer.Stop()

				log.Println("preview worker stopped")
				return
			}*/
		}
	}
}

func (w *FrameProcessingWorker) writeFrame(frame []byte) error {
	// Protect FFmpeg stdin from concurrent WriteFrame calls.
	// protect from - two goroutines could write to the same FFmpeg stdin at the same time.
	w.recordingMu.Lock()
	defer w.recordingMu.Unlock()

	//if !w.recorder.IsRunning() {
	//	return nil
	//}

	return w.recorder.WriteFrame(frame)
}
