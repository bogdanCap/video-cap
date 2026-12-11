package camera

import (
    "fmt"
)

type CameraType int

const (
	USBType CameraType = iota + 1 // 1
	CSIType                       // 2
	CSIDualType                   // 3 (in this case csi camera record and preview pipline going on rpicam-vid level)
	GStreamType                   // 4 (using dual pipline for recording and preview using GStream package)
)

// 3. Implement fmt.Stringer for readable string output
func (i CameraType) String() string {
	switch i {
	case USBType:
		return "usb"
	case CSIType:
		return "sci"
	case CSIDualType:
		return "csi-dual"
	case GStreamType:
		return "gstream"	
	default:
		return "unknown"
	}
}

func (t CameraType) IsValid() bool {
	return t == USBType || t == CSIType || t == CSIDualType || t == GStreamType
}

// ParseInterfaceType safely converts an int from config into InterfaceType
func CameraTypeFromInt(v int) (CameraType, error) {
	cameraType := CameraType(v)

	if !cameraType.IsValid() {
		return 0, fmt.Errorf("unknown interface type: %d", v)
	}

	return cameraType, nil
}
