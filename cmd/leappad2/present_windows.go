package main

import (
	"fmt"
	"leapemu/emu"
	"leapemu/ui"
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
	scale        *scaler // full-screen enlarging (nil until first used)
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
	if p.scale != nil {
		p.scale.close()
		p.scale = nil
	}
	comRelease(&p.ctx)
	comRelease(&p.sc)
	comRelease(&p.dev)
}

// presentPlay shows the play window's canvas through the graphics card,
// starting it on first use. It reports false when GDI must draw instead.
func presentPlay(hwnd uintptr, pix []byte, w, h int) bool {
	ensure := pix == nil // only start it (presentScaledPlay)
	if presentOff || presentErr != "" || !app.GPUPresent() || !ensure && (len(pix) < w*h*4 || w <= 0 || h <= 0) {
		closePresenter()
		return false
	}
	if playPresenter == nil {
		var cr rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
		if ensure {
			w, h = max(int(cr.right), 1), max(int(cr.bottom), 1)
		}
		p, err := newPresenter(hwnd, w, h)
		if err != nil {
			presentErr = err.Error()
			return false
		}
		playPresenter = p
	}
	if ensure {
		return true
	}
	scaled = false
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
		case playPresenter != nil && scaled:
			return "shown and enlarged by the graphics card"
		case playPresenter != nil && scaleErr != "":
			return "shown by the graphics card (enlarging failed: " + scaleErr + ")"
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

// Full screen, the tablet's picture is enlarged by the graphics card: it
// goes up at its own size as a texture, and one triangle over the screen
// draws it into its rectangle (black around it) with the chosen filter, so
// no screen-sized picture is made or copied by the processor. Shaders are
// compiled by Windows' own d3dcompiler_47.dll; without it, or on any
// failure, the canvas is shown as before.

var (
	d3dcompiler = syscall.NewLazyDLL("d3dcompiler_47.dll")
	pD3DCompile = d3dcompiler.NewProc("D3DCompile")
)

const scaleHLSL = `
cbuffer C : register(b0) { float4 r; float4 t; };
Texture2D tx : register(t0);
SamplerState sm : register(s0);
float4 vs(uint id : SV_VertexID) : SV_Position {
	float2 p = float2((id << 1) & 2, id & 2);
	return float4(p * float2(2, -2) + float2(-1, 1), 0, 1);
}
float4 ps(float4 pos : SV_Position) : SV_Target {
	float2 uv = (pos.xy - r.xy) / r.zw;
	if (any(uv < 0) || any(uv >= 1)) return float4(0, 0, 0, 1);
	if (t.z > 0.5) { // sharp: whole texels, blended only across their edges
		float2 texel = uv * t.xy;
		float2 fl = floor(texel);
		float2 s = r.zw / t.xy;
		float2 reg = 0.5 - 0.5 / max(s, 1);
		float2 cd = frac(texel) - 0.5;
		float2 f = (cd - clamp(cd, -reg, reg)) * s + 0.5;
		uv = (fl + f) / t.xy;
	}
	return float4(tx.Sample(sm, uv).rgb, 1);
}`

// device and context slots used here
const (
	vtCreateBuffer       = 3
	vtCreateTexture2D    = 5
	vtCreateSRV          = 7
	vtCreateRTV          = 9
	vtCreateVertexShader = 12
	vtCreatePixelShader  = 15
	vtCreateSampler      = 23
	cxPSSetSRV           = 8
	cxPSSetShader        = 9
	cxPSSetSamplers      = 10
	cxVSSetShader        = 11
	cxDraw               = 13
	cxPSSetCB            = 16
	cxIASetInputLayout   = 17
	cxIASetTopology      = 24
	cxOMSetRenderTargets = 33
	cxRSSetViewports     = 44
)

type scaler struct {
	vs, ps, cb uintptr
	samp       [2]uintptr // point, linear
	tex, srv   uintptr
	tw, th     int
	failed     bool
}

func compileHLSL(entry, target string) (uintptr, error) {
	if err := pD3DCompile.Find(); err != nil {
		return 0, err
	}
	src := []byte(scaleHLSL)
	e := append([]byte(entry), 0)
	t := append([]byte(target), 0)
	var code, errs uintptr
	hr, _, _ := pD3DCompile.Call(uintptr(unsafe.Pointer(&src[0])), uintptr(len(src)), 0, 0, 0,
		uintptr(unsafe.Pointer(&e[0])), uintptr(unsafe.Pointer(&t[0])), 0, 0,
		uintptr(unsafe.Pointer(&code)), uintptr(unsafe.Pointer(&errs)))
	if errs != 0 {
		comRelease(&errs)
	}
	if failed(hr) || code == 0 {
		return 0, fmt.Errorf("D3DCompile %s: %#x", entry, uint32(hr))
	}
	return code, nil
}

func blobBytes(b uintptr) (uintptr, uintptr) {
	return comCall(b, 3), comCall(b, 4) // GetBufferPointer, GetBufferSize
}

func (p *presenter) newScaler() (*scaler, error) {
	sc := &scaler{}
	vb, err := compileHLSL("vs", "vs_4_0")
	if err != nil {
		return nil, err
	}
	defer comRelease(&vb)
	pb, err := compileHLSL("ps", "ps_4_0")
	if err != nil {
		return nil, err
	}
	defer comRelease(&pb)
	ptr, n := blobBytes(vb)
	if hr := comCall(p.dev, vtCreateVertexShader, ptr, n, 0, uintptr(unsafe.Pointer(&sc.vs))); failed(hr) {
		return nil, fmt.Errorf("CreateVertexShader: %#x", uint32(hr))
	}
	ptr, n = blobBytes(pb)
	if hr := comCall(p.dev, vtCreatePixelShader, ptr, n, 0, uintptr(unsafe.Pointer(&sc.ps))); failed(hr) {
		sc.close()
		return nil, fmt.Errorf("CreatePixelShader: %#x", uint32(hr))
	}
	cbd := [6]uint32{32, 0, 4 /* constant buffer */, 0, 0, 0}
	if hr := comCall(p.dev, vtCreateBuffer, uintptr(unsafe.Pointer(&cbd[0])), 0, uintptr(unsafe.Pointer(&sc.cb))); failed(hr) {
		sc.close()
		return nil, fmt.Errorf("CreateBuffer: %#x", uint32(hr))
	}
	for i, filter := range []uint32{0 /* point */, 0x15 /* linear */} {
		// D3D11_SAMPLER_DESC: filter, address u v w (clamp), mip bias,
		// anisotropy, comparison (never), border colour, min and max LOD
		d := [13]uint32{filter, 3, 3, 3, 0, 1, 1, 0, 0, 0, 0, 0, 0x7f7fffff}
		if hr := comCall(p.dev, vtCreateSampler, uintptr(unsafe.Pointer(&d[0])), uintptr(unsafe.Pointer(&sc.samp[i]))); failed(hr) {
			sc.close()
			return nil, fmt.Errorf("CreateSamplerState: %#x", uint32(hr))
		}
	}
	return sc, nil
}

func (sc *scaler) close() {
	comRelease(&sc.srv)
	comRelease(&sc.tex)
	comRelease(&sc.samp[0])
	comRelease(&sc.samp[1])
	comRelease(&sc.cb)
	comRelease(&sc.ps)
	comRelease(&sc.vs)
}

// drawScaled shows pic enlarged into its rectangle of a w x h screen.
func (p *presenter) drawScaled(pic *ui.GPUPicture, w, h int) error {
	if w != p.w || h != p.h {
		if hr := comCall(p.sc, vtResizeBuffers, 0, uintptr(w), uintptr(h), 0, 0); failed(hr) {
			return fmt.Errorf("ResizeBuffers: %#x", uint32(hr))
		}
		p.w, p.h = w, h
	}
	if p.scale == nil {
		sc, err := p.newScaler()
		if err != nil {
			return err
		}
		p.scale = sc
	}
	sc := p.scale
	if sc.tex == 0 || sc.tw != pic.W || sc.th != pic.H {
		comRelease(&sc.srv)
		comRelease(&sc.tex)
		// D3D11_TEXTURE2D_DESC: size, 1 level, 1 layer, RGBA8, 1 sample,
		// default use, shader resource
		d := [11]uint32{uint32(pic.W), uint32(pic.H), 1, 1, 28, 1, 0, 0, 8, 0, 0}
		if hr := comCall(p.dev, vtCreateTexture2D, uintptr(unsafe.Pointer(&d[0])), 0, uintptr(unsafe.Pointer(&sc.tex))); failed(hr) {
			return fmt.Errorf("CreateTexture2D: %#x", uint32(hr))
		}
		if hr := comCall(p.dev, vtCreateSRV, sc.tex, 0, uintptr(unsafe.Pointer(&sc.srv))); failed(hr) {
			return fmt.Errorf("CreateShaderResourceView: %#x", uint32(hr))
		}
		sc.tw, sc.th = pic.W, pic.H
	}
	comCall(p.ctx, vtUpdateSubresource, sc.tex, 0, 0, uintptr(unsafe.Pointer(&pic.Pix[0])), uintptr(pic.W*4), 0)
	sharp := float32(0)
	if pic.Filter == ui.FilterSharp {
		sharp = 1
	}
	cb := [8]float32{float32(pic.X), float32(pic.Y), float32(pic.DW), float32(pic.DH), float32(pic.W), float32(pic.H), sharp, 0}
	comCall(p.ctx, vtUpdateSubresource, sc.cb, 0, 0, uintptr(unsafe.Pointer(&cb[0])), 0, 0)
	var bb, rtv uintptr
	if hr := comCall(p.sc, vtGetBuffer, 0, uintptr(unsafe.Pointer(&iidTexture2D)), uintptr(unsafe.Pointer(&bb))); failed(hr) {
		return fmt.Errorf("GetBuffer: %#x", uint32(hr))
	}
	hr := comCall(p.dev, vtCreateRTV, bb, 0, uintptr(unsafe.Pointer(&rtv)))
	comRelease(&bb)
	if failed(hr) {
		return fmt.Errorf("CreateRenderTargetView: %#x", uint32(hr))
	}
	vp := [6]float32{0, 0, float32(w), float32(h), 0, 1}
	samp := sc.samp[1] // linear: smooth, and sharp's edge blending
	if pic.Filter == ui.FilterPixel {
		samp = sc.samp[0]
	}
	comCall(p.ctx, cxOMSetRenderTargets, 1, uintptr(unsafe.Pointer(&rtv)), 0)
	comCall(p.ctx, cxRSSetViewports, 1, uintptr(unsafe.Pointer(&vp[0])))
	comCall(p.ctx, cxIASetInputLayout, 0)
	comCall(p.ctx, cxIASetTopology, 4) // triangle list
	comCall(p.ctx, cxVSSetShader, sc.vs, 0, 0)
	comCall(p.ctx, cxPSSetShader, sc.ps, 0, 0)
	comCall(p.ctx, cxPSSetSRV, 0, 1, uintptr(unsafe.Pointer(&sc.srv)))
	comCall(p.ctx, cxPSSetSamplers, 0, 1, uintptr(unsafe.Pointer(&samp)))
	comCall(p.ctx, cxPSSetCB, 0, 1, uintptr(unsafe.Pointer(&sc.cb)))
	comCall(p.ctx, cxDraw, 3, 0)
	comCall(p.ctx, cxOMSetRenderTargets, 0, 0, 0)
	comRelease(&rtv)
	if hr := comCall(p.sc, vtPresent, 1, 0); failed(hr) {
		return fmt.Errorf("Present: %#x", uint32(hr))
	}
	return nil
}

// presentScaledPlay shows the full-screen picture enlarged by the card;
// false when the canvas must be shown instead (and the card's enlarging
// is then left off for the session).
func presentScaledPlay(hwnd uintptr, pic *ui.GPUPicture, w, h int) bool {
	if scaleErr != "" || !pic.Valid || pic.W <= 0 || pic.H <= 0 || len(pic.Pix) < pic.W*pic.H*4 || !presentPlay(hwnd, nil, 0, 0) {
		return false
	}
	if err := playPresenter.drawScaled(pic, w, h); err != nil {
		scaleErr = err.Error()
		if playPresenter.scale != nil {
			playPresenter.scale.close()
			playPresenter.scale = nil
		}
		return false
	}
	scaled = true
	return true
}

var (
	scaleErr string // why the card doesn't enlarge, once it failed
	scaled   bool   // the last picture shown was enlarged by the card
)
