package dump

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"leapemu/firmware"
)

// LeapFrog's Linux tablets appear to the PC as a USB network adapter (the
// driver comes with LeapFrog Connect). Both ends take link-local addresses
// (169.254.x.x); the adapter's addresses start 80:38:FD.

// Part is one flash partition of a tablet, from its /proc/mtd.
type Part struct {
	Dev  string // "/dev/mtd7"
	Size int64
	Name string // "Kernel", "RFS", "Bulk", "Cartridge"...
}

// FindTablet looks for a connected LeapFrog tablet and returns its address.
func FindTablet() (string, error) {
	ifs, _ := net.Interfaces()
	type local struct {
		ifc net.Interface
		ip  net.IP
	}
	var locals []local
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip := n.IP.To4(); ip != nil && ip[0] == 169 && ip[1] == 254 {
					l := local{ifc, ip}
					if strings.HasPrefix(strings.ToLower(ifc.HardwareAddr.String()), "80:38:fd") {
						locals = append([]local{l}, locals...) // LeapFrog's adapter first
					} else {
						locals = append(locals, l)
					}
				}
			}
		}
	}
	if len(locals) == 0 {
		return "", errors.New("no tablet found. Plug it in with its USB cable, turn it on and wait for its \"connected\" screen. Windows needs the LeapFrog USB driver, which LeapFrog Connect installs")
	}
	answers := func(ip string) bool {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(ip, strconv.Itoa(dftpCmdPort)), 1500*time.Millisecond)
		if err != nil {
			return false
		}
		c.Close()
		return true
	}
	seen := map[string]bool{}
	try := func(ip string) bool {
		if ip == "" || seen[ip] {
			return false
		}
		seen[ip] = true
		return answers(ip)
	}
	for _, l := range locals {
		// 1. ask on the link: the tablet's name service answers a query, and
		// its answer comes from its address
		if pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: l.ip}); err == nil {
			pc.WriteToUDP(mdnsQuery, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353})
			pc.SetReadDeadline(time.Now().Add(1500 * time.Millisecond))
			buf := make([]byte, 1500)
			for {
				_, from, err := pc.ReadFromUDP(buf)
				if err != nil {
					break
				}
				if !from.IP.Equal(l.ip) && try(from.IP.String()) {
					pc.Close()
					return from.IP.String(), nil
				}
			}
			pc.Close()
		}
		// 2. the tablet announces itself to 224.0.0.251:5002 ("ADDR: ...")
		if mc, err := net.ListenMulticastUDP("udp4", &l.ifc, &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5002}); err == nil {
			mc.SetReadDeadline(time.Now().Add(2500 * time.Millisecond))
			buf := make([]byte, 1500)
			for {
				n, from, err := mc.ReadFromUDP(buf)
				if err != nil {
					break
				}
				ip := from.IP.String()
				if m := regexp.MustCompile(`ADDR: ([0-9.]+)`).FindSubmatch(buf[:n]); m != nil {
					ip = string(m[1])
				}
				if try(ip) {
					mc.Close()
					return ip, nil
				}
			}
			mc.Close()
		}
	}
	// 3. Windows' own table of neighbours
	if out, err := exec.Command("arp", "-a").Output(); err == nil {
		for _, m := range regexp.MustCompile(`(?i)(169\.254\.\d+\.\d+)\s+80[-:]38[-:]fd`).FindAllSubmatch(out, -1) {
			if try(string(m[1])) {
				return string(m[1]), nil
			}
		}
	}
	return "", errors.New("a USB network link is there, but no tablet answered on it. Leave the tablet on its \"connected\" screen and try again; if LeapFrog Connect is open, close it first")
}

// mdnsQuery asks for _services._dns-sd._udp.local (PTR), answer by unicast.
var mdnsQuery = func() []byte {
	q := []byte{0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0}
	for _, l := range []string{"_services", "_dns-sd", "_udp", "local"} {
		q = append(q, byte(len(l)))
		q = append(q, l...)
	}
	return append(q, 0, 0, 12, 0x80, 1)
}()

func connectTablet(say func(string)) (*Client, error) {
	say("Looking for the tablet…")
	ip, err := FindTablet()
	if err != nil {
		return nil, err
	}
	return DialDFTP(ip, "")
}

// Partitions reads the tablet's flash layout.
func (c *Client) Partitions() ([]Part, error) {
	var b bytes.Buffer
	if _, err := c.Retr("/proc/mtd", -1, &b, nil); err != nil {
		return nil, err
	}
	var out []Part
	for _, m := range regexp.MustCompile(`(?m)^(mtd\d+): ([0-9a-fA-F]+) [0-9a-fA-F]+ "([^"]*)"`).FindAllStringSubmatch(b.String(), -1) {
		sz, _ := strconv.ParseInt(m[2], 16, 64)
		out = append(out, Part{"/dev/" + m[1], sz, m[3]})
	}
	if len(out) == 0 {
		return nil, errors.New("the tablet's flash layout could not be read")
	}
	return out, nil
}

func findPart(parts []Part, name string) (Part, bool) {
	for _, p := range parts {
		if p.Name == name {
			return p, true
		}
	}
	return Part{}, false
}

func (c *Client) dumpPart(p Part, say func(string), what string) ([]byte, error) {
	b := bytes.NewBuffer(make([]byte, 0, p.Size))
	last := time.Now()
	_, err := c.Retr(p.Dev, p.Size, b, func(done int64) {
		if time.Since(last) > 300*time.Millisecond {
			last = time.Now()
			say(fmt.Sprintf("%s: %d of %d MB", what, done>>20, p.Size>>20))
		}
	})
	return b.Bytes(), err
}

// DumpTabletCartridge copies the cartridge in a connected tablet to a file
// in dir and returns its path. The file is the cartridge's flash contents,
// the form Hopper's LeapPad2 uses.
func DumpTabletCartridge(dir string, say func(string)) (string, error) {
	c, err := connectTablet(say)
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.cartridgeTo(dir, say)
}

func (c *Client) cartridgeTo(dir string, say func(string)) (string, error) {
	parts, err := c.Partitions()
	if err != nil {
		return "", err
	}
	p, ok := findPart(parts, "Cartridge")
	if !ok {
		return "", errors.New("the tablet reports no cartridge. Push the cartridge in fully, wait until its game shows on the tablet's home screen, then try again")
	}
	img, err := c.dumpPart(p, say, "Copying the cartridge")
	if err != nil {
		return "", err
	}
	blank := true
	for _, b := range img[:min(len(img), 1<<20)] {
		if b != 0xff {
			blank = false
			break
		}
	}
	if blank {
		return "", errors.New("the cartridge read as empty; take it out, put it back and try again")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "Cartridge "+time.Now().Format("2006-01-02 150405")+".bin")
	if err := os.WriteFile(path+".tmp", img, 0o644); err != nil {
		return "", err
	}
	return path, os.Rename(path+".tmp", path)
}

// DumpTabletFirmware copies a connected tablet's system software into dir
// as Hopper's firmware files: kernel.uImage, rootfs.tar.gz and (the
// tablet's own apps and content) bulk-content.tar.gz.
func DumpTabletFirmware(dir string, say func(string)) (string, error) {
	c, err := connectTablet(say)
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.firmwareTo(dir, say)
}

func (c *Client) firmwareTo(dir string, say func(string)) (string, error) {
	parts, err := c.Partitions()
	if err != nil {
		return "", err
	}
	kp, ok1 := findPart(parts, "Kernel")
	rp, ok2 := findPart(parts, "RFS")
	if !ok1 || !ok2 {
		return "", errors.New("this tablet's flash has no Kernel and RFS partitions; its layout is not one Hopper knows")
	}
	kraw, err := c.dumpPart(kp, say, "Copying the kernel")
	if err != nil {
		return "", err
	}
	kernel, err := cutUImage(kraw)
	if err != nil {
		return "", err
	}
	rraw, err := c.dumpPart(rp, say, "Copying the system software")
	if err != nil {
		return "", err
	}
	say("Unpacking the system software…")
	rootfs, err := firmware.UBIFSToTar(rraw)
	if err != nil {
		return "", fmt.Errorf("the system partition could not be unpacked: %v", err)
	}
	rraw = nil
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	write := func(name string, b []byte) error {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
			return err
		}
		return os.Rename(p+".tmp", p)
	}
	if err := write("kernel.uImage", kernel); err != nil {
		return "", err
	}
	if err := write("rootfs.tar.gz", rootfs); err != nil {
		return "", err
	}
	res := "System software copied from the tablet."
	if bp, ok := findPart(parts, "Bulk"); ok {
		braw, err := c.dumpPart(bp, say, "Copying the built-in apps and content")
		if err == nil {
			say("Unpacking the built-in apps and content…")
			var bulk []byte
			if bulk, err = firmware.UBIFSToTar(braw); err == nil {
				err = write("bulk-content.tar.gz", bulk)
			}
		}
		if err != nil {
			res += " The built-in apps and content could not be copied (" + err.Error() + "); the tablet still starts without them."
		}
	}
	return res, nil
}

// cutUImage finds the u-boot image in a kernel partition and cuts it to
// its own length.
func cutUImage(raw []byte) ([]byte, error) {
	i := bytes.Index(raw, []byte{0x27, 0x05, 0x19, 0x56})
	if i < 0 || i+64 > len(raw) {
		return nil, errors.New("no kernel image was found in the tablet's kernel partition")
	}
	n := int(binary.BigEndian.Uint32(raw[i+12:])) + 64
	if n <= 64 || i+n > len(raw) {
		return nil, errors.New("the tablet's kernel image is cut short")
	}
	return raw[i : i+n], nil
}
