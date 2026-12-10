package ios

// Unity's WWW on Android: a Java thread (com.unity3d.player.WWW) that
// fetches a URL and hands the bytes back through native callbacks. Games
// use it to read their own StreamingAssets ("jar:file://<apk>!/assets/…")
// and files they saved; those are served here. Network URLs fail as if
// offline (Hopper doesn't go on the internet for games).

import (
	"io"
	"net/url"
	"os"
	"strings"
)

type wwwReq struct {
	id   int32
	url  string
	done bool
	// started: the request runs once (Unity's Java WWW starts itself from
	// its constructor, and the engine calls start() too on some versions:
	// run twice, the app got every file's bytes twice over)
	started bool
}

// wwwFetch reads a URL the game can reach offline.
func (m *Machine) wwwFetch(u string) ([]byte, string) {
	switch {
	case strings.HasPrefix(u, "jar:"):
		rest := strings.TrimPrefix(u, "jar:")
		file, entry, ok := strings.Cut(rest, "!/")
		if !ok {
			return nil, "bad jar URL"
		}
		file = strings.TrimPrefix(file, "file://")
		if p, err := url.PathUnescape(file); err == nil {
			file = p
		}
		if m.Android == nil || m.Android.apk == nil {
			return nil, "no apk"
		}
		if file != m.Android.apkPath() {
			if _, ok := m.androidFile(file); !ok {
				return nil, "no such archive"
			}
		}
		if p, err := url.PathUnescape(entry); err == nil {
			entry = p
		}
		f, err := m.Android.apk.Open(entry)
		if err != nil {
			return nil, "file not found"
		}
		defer f.Close()
		b, err := io.ReadAll(f)
		if err != nil {
			return nil, err.Error()
		}
		return b, ""
	case strings.HasPrefix(u, "file://"):
		p := strings.TrimPrefix(u, "file://")
		if q, err := url.PathUnescape(p); err == nil {
			p = q
		}
		if b, ok := m.androidFile(p); ok {
			return b, ""
		}
		if h, ok := m.androidHostPath(p); ok {
			if b, err := os.ReadFile(h); err == nil {
				return b, ""
			}
		}
		return nil, "file not found"
	}
	return nil, "Unable to resolve host"
}

func init() {
	jm := javaMethods
	w := "com/unity3d/player/WWW"
	req := func(c *jcall) *wwwReq { r, _ := c.this.val.(*wwwReq); return r }
	jm[w+".<init>(ILjava/lang/String;[BLjava/util/Map;)V"] = func(c *jcall) uint64 {
		c.this.val = &wwwReq{id: c.Int(0), url: c.Str(1)}
		// Unity's Java WWW starts its thread from the constructor
		return javaMethods[w+".start()V"](c)
	}
	jm[w+".start()V"] = func(c *jcall) uint64 {
		r := req(c)
		if r == nil || r.started {
			return 0
		}
		r.started = true
		m, this := c.m, uint32(c.m.jni.ref(c.this))
		m.javaLater(func() {
			defer func() { r.done = true }()
			b, err := m.wwwFetch(r.url)
			if m.Log != nil {
				m.Log("android: WWW %s: %d bytes %s", r.url, len(b), err)
			}
			cb := func(name, sig string, args ...uint32) uint32 {
				v, _ := m.CallNative(w+"."+name+sig, this, args...)
				return v
			}
			if err != "" {
				cb("errorCallback", "(ILjava/lang/String;)V", uint32(r.id), m.jni.newString(err))
				return
			}
			cb("headerCallback", "(ILjava/lang/String;)Z", uint32(r.id), m.jni.newString("HTTP/1.1 200 OK\r\nContent-Length: "+itoa32(uint32(len(b)))+"\r\n"))
			arr := m.jni.ref(&jobj{cls: "[B", val: jarray{b, 1}})
			cb("readCallback", "(I[BI)Z", uint32(r.id), arr, uint32(len(b)))
			// progress: (id, upload 1.0, download 1.0, bytes/s, total)
			cb("doneCallback", "(I)V", uint32(r.id))
		})
		return 0
	}
	jm[w+".isAlive()Z"] = func(c *jcall) uint64 {
		if r := req(c); r != nil && !r.done {
			return 1
		}
		return 0
	}
	jm[w+".join()V"] = func(c *jcall) uint64 { return 0 }
	jm[w+".interrupt()V"] = func(c *jcall) uint64 { return 0 }
}
