package dump

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestTabletDump runs the cartridge and firmware copies against the fake
// tablet. With LEAPPAD_RFS (a system partition read from a used tablet's
// flash) and LEAPPAD_KERNEL (a kernel.uImage) set, the firmware copy is
// tried too.
func TestTabletDump(t *testing.T) {
	f := newFakeTablet(t)
	cart := make([]byte, 4*dftpBlock)
	rand.Read(cart)
	mtd := "dev:    size   erasesize  name\n"
	add := func(n int, name string, b []byte) {
		f.files[fmt.Sprintf("/dev/mtd%d", n)] = b
		mtd += fmt.Sprintf("mtd%d: %08x 00020000 \"%s\"\n", n, len(b), name)
	}
	rfs, _ := os.ReadFile(os.Getenv("LEAPPAD_RFS"))
	kernel, _ := os.ReadFile(os.Getenv("LEAPPAD_KERNEL"))
	if rfs != nil && kernel != nil {
		kpart := bytes.Repeat([]byte{0xff}, 16<<20)
		copy(kpart, kernel)
		add(4, "Kernel", kpart)
		add(5, "RFS", rfs)
	}
	add(7, "Cartridge", cart)
	f.files["/proc/mtd"] = []byte(mtd)
	c, err := DialDFTP(f.cmdL.Addr().String(), f.dataL.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Timeout = 10 * time.Second
	dir := t.TempDir()
	path, err := c.cartridgeTo(dir, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, cart) {
		t.Fatal("the cartridge copy differs")
	}
	if rfs == nil || kernel == nil {
		return
	}
	if _, err := c.firmwareTo(dir, func(string) {}); err != nil {
		t.Fatal(err)
	}
	// the image is cut to the length its header gives
	if got, _ := os.ReadFile(filepath.Join(dir, "kernel.uImage")); len(got) < 1<<20 || !bytes.HasPrefix(kernel, got) {
		t.Fatal("the kernel copy differs")
	}
	if fi, err := os.Stat(filepath.Join(dir, "rootfs.tar.gz")); err != nil || fi.Size() < 1<<20 {
		t.Fatal("no rootfs.tar.gz")
	}
}
