package main

import (
	"fmt"
	"leapemu/emu"
	"os"
	"syscall"
	"unsafe"
)

// The play window's picture can be put on the screen by the graphics card
// (Direct3D 11, a flip-model swap chain) instead of GDI. Present hands the
// picture to the desktop compositor as a whole frame for the next refresh,
// with no copy through GDI's redirection surface, so it reaches the screen
// on the same refresh every time. Any failure falls back to GDI for the
// rest of the session (Settings "Draw with the graphics card" off, or
// HOPPER_PRESENT=0, never tries).

var (
	d3d11                          = syscall.NewLazyDLL("d3d11.dll")
	pD3D11CreateDeviceAndSwapChain = d3d11.NewProc("D3D11CreateDeviceAndSwapChain")
)

var (
	iidTexture2D   = guid{0x6f15aaf2, 0xd208, 0x4e89, [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	iidDXGIFactory = guid{0x7b7166ec, 0x21c7, 0x44ae, [8]byte{0xb2, 0x1a, 0xc9, 0xae, 0x32, 0x1a, 0xe3, 0x69}}
	iidDXGIDevice1 = guid{0x77db970f, 0x6276, 0x48ba, [8]byte{0xba, 0x28, 0x07, 0x01, 0x43, 0xb4, 0x39, 0x2c}}
)

type dxgiSwapChainDesc struct {
	width, height          uint32
	refreshNum, refreshDen uint32
	format                 uint32
	scanline, scaling      uint32
	sampleCount, sampleQ   uint32
	bufferUsage            uint32
	bufferCount            uint32
	outputWindow           uintptr
	windowed               int32
	swapEffect             uint32
	flags                  uint32
}

// COM method numbers used (vtable slots)
const (
	vtRelease           = 2
	vtQueryInterface    = 0
	vtGetParent         = 6 // IDXGIObject
	vtPresent           = 8 // IDXGISwapChain
	vtGetBuffer         = 9
	vtResizeBuffers     = 13
	vtMakeWindowAssoc   = 8  // IDXGIFactory
	vtSetMaxLatency     = 12 // IDXGIDevice1
	vtUpdateSubresource = 48 // ID3D11DeviceContext
)

func comRelease(p *uintptr) {
	if *p != 0 {
		comCall(*p, vtRelease)
		*p = 0
	}
}

type presenter struct {
	sc, dev, ctx uintptr
	w, h         int
}

var (
	playPresenter *presenter
	presentOff    = os.Getenv("HOPPER_PRESENT") == "0"
	presentErr    string // why the graphics card is not used, once it failed
)

func newPresenter(hwnd uintptr, w, h int) (*presenter, error) {
	if err := pD3D11CreateDeviceAndSwapChain.Find(); err != nil {
		return nil, err
	}
	p := &presenter{w: w, h: h}
	var err error
	for _, effect := range []uint32{4, 3} { // flip discard (Windows 10), flip sequential (8)
		desc := dxgiSwapChainDesc{width: uint32(w), height: uint32(h), format: 87 /* B8G8R8A8_UNORM */, sampleCount: 1,
			bufferUsage: 0x20 /* render target output */, bufferCount: 2, outputWindow: hwnd, windowed: 1, swapEffect: effect}
		var fl uint32
		hr, _, _ := pD3D11CreateDeviceAndSwapChain.Call(0, 1 /* hardware */, 0, 0x20 /* BGRA support */, 0, 0, 7,
			uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(&p.sc)), uintptr(unsafe.Pointer(&p.dev)),
			uintptr(unsafe.Pointer(&fl)), uintptr(unsafe.Pointer(&p.ctx)))
		if !failed(hr) {
			err = nil
			break
		}
		err = fmt.Errorf("D3D11CreateDeviceAndSwapChain: %#x", uint32(hr))
	}
	if err != nil {
		return nil, err
	}
	// Alt+Enter is Hopper's own; at most one picture waits to be shown
	var f uintptr
	if !failed(comCall(p.sc, vtGetParent, uintptr(unsafe.Pointer(&iidDXGIFactory)), uintptr(unsafe.Pointer(&f)))) && f != 0 {
		comCall(f, vtMakeWindowAssoc, hwnd, 2 /* no Alt+Enter */)
		comRelease(&f)
	}
	var d1 uintptr
	if !failed(comCall(p.dev, vtQueryInterface, uintptr(unsafe.Pointer(&iidDXGIDevice1)), uintptr(unsafe.Pointer(&d1)))) && d1 != 0 {
		comCall(d1, vtSetMaxLatency, 1)
		comRelease(&d1)
	}
	return p, nil
}

// present puts the canvas's pixels (BGRA, top row first) on the screen at
// the next refresh.
func (p *presenter) present(pix []byte, w, h int) error {
	if w != p.w || h != p.h {
		if hr := comCall(p.sc, vtResizeBuffers, 0, uintptr(w), uintptr(h), 0, 0); failed(hr) {
			return fmt.Errorf("ResizeBuffers: %#x", uint32(hr))
		}
		p.w, p.h = w, h
	}
	var tex uintptr
	if hr := comCall(p.sc, vtGetBuffer, 0, uintptr(unsafe.Pointer(&iidTexture2D)), uintptr(unsafe.Pointer(&tex))); failed(hr) {
		return fmt.Errorf("GetBuffer: %#x", uint32(hr))
	}
	comCall(p.ctx, vtUpdateSubresource, tex, 0, 0, uintptr(unsafe.Pointer(&pix[0])), uintptr(w*4), 0)
	comRelease(&tex)
	if hr := comCall(p.sc, vtPresent, 1, 0); failed(hr) {
		return fmt.Errorf("Present: %#x", uint32(hr))
	}
	return nil
}

func (p *presenter) close() {
	comRelease(&p.ctx)
	comRelease(&p.sc)
	comRelease(&p.dev)
}

// presentPlay shows the play window's canvas through the graphics card,
// starting it on first use. It reports false when GDI must draw instead.
func presentPlay(hwnd uintptr, pix []byte, w, h int) bool {
	if presentOff || presentErr != "" || !app.GPUPresent() || len(pix) < w*h*4 || w <= 0 || h <= 0 {
		closePresenter()
		return false
	}
	if playPresenter == nil {
		p, err := newPresenter(hwnd, w, h)
		if err != nil {
			presentErr = err.Error()
			return false
		}
		playPresenter = p
	}
	if err := playPresenter.present(pix, w, h); err != nil {
		presentErr = err.Error()
		closePresenter()
		return false
	}
	return true
}

func init() {
	emu.PresentInfo = func() string {
		switch {
		case playPresenter != nil:
			return "shown by the graphics card"
		case presentErr != "":
			return "shown by GDI (graphics card failed: " + presentErr + ")"
		}
		return "shown by GDI"
	}
}

func closePresenter() {
	if playPresenter != nil {
		playPresenter.close()
		playPresenter = nil
	}
}
