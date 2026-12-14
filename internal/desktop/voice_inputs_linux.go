//go:build linux

package desktop

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

func voiceInputSupported() bool { return true }

var pulseLists sync.Map
var pulseListID atomic.Uint64

type pulseInputs struct {
	inputs []voiceInput
	done   bool
	err    error
}

var pulseSourceCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(func(_ uintptr, info *pulseSourceInfo, end int32, token uintptr) {
		value, ok := pulseLists.Load(token)
		if !ok {
			return
		}
		list := value.(*pulseInputs)
		if end != 0 {
			list.done = true
			if end < 0 {
				list.err = errors.New("无法读取输入设备列表")
			}
			return
		}
		if info == nil || info.Monitor != ^uint32(0) {
			return
		} // Never offer loopback monitors as microphones.
		id, label := pulseString(info.Name), pulseString(info.Description)
		if id == "" {
			return
		}
		if label == "" {
			label = id
		}
		if len(list.inputs) >= 1024 {
			list.err = errors.New("输入设备数量无效")
			return
		}
		list.inputs = append(list.inputs, voiceInput{ID: id, Label: label})
	})
})

func pulseString(p *byte) string {
	if p == nil {
		return ""
	}
	b := make([]byte, 0, 64)
	for i := 0; i < 4096; i++ {
		c := *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
	return ""
}
func listVoiceInputs() ([]voiceInput, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := openPulse(ctx)
	if err != nil {
		return nil, err
	}
	defer p.close()
	list := &pulseInputs{}
	token := uintptr(pulseListID.Add(1))
	pulseLists.Store(token, list)
	defer pulseLists.Delete(token)
	op := pulseAPI.sourceList(p.context, pulseSourceCallback(), token)
	if op == 0 {
		return nil, p.failure()
	}
	defer pulseAPI.operationUnref(op)
	err = p.wait(ctx, func() bool { return list.done || pulseAPI.operationState(op) != 0 })
	if err != nil {
		pulseAPI.operationCancel(op)
		return nil, err
	}
	if list.err != nil {
		return nil, list.err
	}
	if !list.done {
		return nil, errors.New("输入设备读取被中断")
	}
	return list.inputs, nil
}
