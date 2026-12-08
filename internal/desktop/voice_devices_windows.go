package desktop

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

type waveInCaps struct {
	manufacturer, product uint16
	version               uint32
	name                  [32]uint16
	formats               uint32
	channels, reserved    uint16
}

func voiceInputSupported() bool { return true }

func listVoiceInputs() ([]voiceInput, error) {
	count, _, _ := winmm.NewProc("waveInGetNumDevs").Call()
	if count > 1024 {
		return nil, errors.New("输入设备数量无效")
	}
	inputs := make([]voiceInput, 0, count)
	for index := uintptr(0); index < count; index++ {
		var caps waveInCaps
		result, _, _ := winmm.NewProc("waveInGetDevCapsW").Call(index, uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps))
		if result != 0 {
			return nil, fmt.Errorf("读取输入设备：%d", result)
		}
		id, err := waveInputInterface(index)
		if err != nil {
			return nil, err
		}
		label := windows.UTF16ToString(caps.name[:])
		if label == "" {
			label = "麦克风"
		}
		inputs = append(inputs, voiceInput{ID: id, Label: label, index: index})
	}
	return inputs, nil
}

const (
	waveQueryDeviceInterface     = 0x80c
	waveQueryDeviceInterfaceSize = 0x80d
)

// DRV_QUERYDEVICEINTERFACESIZE/INTERFACE from mmddk.h. WinMM accepts the
// numeric device ID as the handle for these system-intercepted messages.
func waveInputInterface(index uintptr) (string, error) {
	var size uint32
	result, _, _ := winmm.NewProc("waveInMessage").Call(index, waveQueryDeviceInterfaceSize, uintptr(unsafe.Pointer(&size)), 0)
	if result != 0 {
		return "", fmt.Errorf("读取设备标识长度：%d", result)
	}
	if size < 4 || size > 65536 || size%2 != 0 {
		return "", errors.New("输入设备标识无效")
	}
	buffer := make([]uint16, size/2)
	result, _, _ = winmm.NewProc("waveInMessage").Call(index, waveQueryDeviceInterface, uintptr(unsafe.Pointer(&buffer[0])), uintptr(size))
	if result != 0 {
		return "", fmt.Errorf("读取设备标识：%d", result)
	}
	id := windows.UTF16ToString(buffer)
	if id == "" || buffer[len(buffer)-1] != 0 {
		return "", errors.New("输入设备标识无效")
	}
	return id, nil
}
