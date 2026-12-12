package vorbis

import (
	"math"
	"math/cmplx"
)

// The inverse MDCT, as Vorbis defines it:
//
//	y[n] = sum over k < N/2 of X[k] cos(2π/N (n + 1/2 + N/4)(k + 1/2))
//
// worked out with a DCT-IV of size M = N/2 (u(m) is the same sum with m
// for n + N/4), which is one complex FFT of size N:
//
//	u(m) = Re(e^{-iπ(m/2 + 1/4)/M} · Σ_k X[k] e^{-iπk/(2M)} e^{-2πi mk/(2M)})
//
// and u's symmetries: u(2M-1-m) = -u(m), u(m+2M) = -u(m).

type fftPlan struct {
	n    int
	rev  []int
	tw   []complex128 // e^{-2πik/n}
	pre  []complex128 // e^{-iπk/(2M)}
	post []complex128 // e^{-iπ(m/2+1/4)/M}
	buf  []complex128
	u    []float64
}

func newPlan(n int) *fftPlan {
	p := &fftPlan{n: n, rev: make([]int, n), tw: make([]complex128, n/2), buf: make([]complex128, n)}
	bitsN := 0
	for 1<<bitsN < n {
		bitsN++
	}
	for i := range p.rev {
		r := 0
		for b := 0; b < bitsN; b++ {
			if i&(1<<b) != 0 {
				r |= 1 << (bitsN - 1 - b)
			}
		}
		p.rev[i] = r
	}
	for k := range p.tw {
		p.tw[k] = cmplx.Exp(complex(0, -2*math.Pi*float64(k)/float64(n)))
	}
	m := n / 2
	p.pre = make([]complex128, m)
	p.post = make([]complex128, m)
	for k := 0; k < m; k++ {
		p.pre[k] = cmplx.Exp(complex(0, -math.Pi*float64(k)/float64(2*m)))
		p.post[k] = cmplx.Exp(complex(0, -math.Pi*(float64(k)/2+0.25)/float64(m)))
	}
	p.u = make([]float64, m)
	return p
}

func (p *fftPlan) fft(a []complex128) {
	n := p.n
	for i, r := range p.rev {
		if i < r {
			a[i], a[r] = a[r], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		half := size / 2
		step := n / size
		for start := 0; start < n; start += size {
			for k := 0; k < half; k++ {
				t := p.tw[k*step] * a[start+k+half]
				a[start+k+half] = a[start+k] - t
				a[start+k] += t
			}
		}
	}
}

// imdct turns n/2 coefficients into n samples.
func (d *decoder) imdct(x []float32, out []float32) {
	n := len(out)
	p := d.fft[n]
	if p == nil {
		p = newPlan(n)
		d.fft[n] = p
	}
	m := n / 2
	a := p.buf
	for k := 0; k < m; k++ {
		a[k] = complex(float64(x[k]), 0) * p.pre[k]
	}
	for k := m; k < n; k++ {
		a[k] = 0
	}
	p.fft(a)
	for i := 0; i < m; i++ {
		p.u[i] = real(a[i] * p.post[i])
	}
	u := func(i int) float64 {
		switch {
		case i < m:
			return p.u[i]
		case i < 2*m:
			return -p.u[2*m-1-i]
		default:
			return -p.u[i-2*m]
		}
	}
	for i := range out {
		out[i] = float32(u(i + m/2))
	}
}
