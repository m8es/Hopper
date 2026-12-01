// Package dump copies games and system software from the owner's own
// consoles over their USB link, with nothing taken apart.
package dump

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// DFTP is the file service LeapFrog's Linux tablets (LeapPad, LeapPad2,
// Leapster Explorer, LeapsterGS...) run for LeapFrog Connect. Over USB the
// tablet is a network adapter; its dftpdevice program listens on TCP port
// 5000 for commands and sends every reply, and all data, on a second
// connection the PC makes to port 5001. Learned by running the LeapPad2's
// own dftpdevice (version 1.11) inside Hopper and talking to it:
//
//	ETHR <pc address> 1383    first command; the tablet then accepts port 5001
//	LIST <path>               "D size mode name/" or "  size mode name" lines, CR LF
//	RETR <path>               "200 OK", then the file in blocks of up to 131072
//	                          bytes. The tablet sends a block each time the PC
//	                          has acknowledged the one before, "100 ACK: <bytes>"
//	                          (the first, "100 ACK: 0", starts it), and "101 EOF"
//	                          after a short block or when nothing is left.
//
// Commands and replies end in a zero byte. Replies start with a number:
// 200 OK, 5xx errors. The tablet runs this as root, so device files such as
// the cartridge's flash partition can be read like any file.
const (
	dftpCmdPort  = 5000
	dftpDataPort = 5001
	dftpBlock    = 131072
)

// Client is a DFTP session with one tablet.
type Client struct {
	cmd, data net.Conn
	r         *bufio.Reader
	Timeout   time.Duration
}

// DialDFTP connects to the tablet at addr (its IP address; ports are added
// unless addr and dataAddr name them, which tests use).
func DialDFTP(addr, dataAddr string) (*Client, error) {
	if !strings.Contains(addr, ":") {
		dataAddr = net.JoinHostPort(addr, strconv.Itoa(dftpDataPort))
		addr = net.JoinHostPort(addr, strconv.Itoa(dftpCmdPort))
	}
	cmd, err := net.DialTimeout("tcp", addr, 4*time.Second)
	if err != nil {
		return nil, fmt.Errorf("the tablet did not answer: %v", err)
	}
	c := &Client{cmd: cmd, Timeout: 20 * time.Second}
	host, _, _ := net.SplitHostPort(cmd.LocalAddr().String())
	if err := c.send("ETHR " + host + " 1383"); err != nil {
		cmd.Close()
		return nil, err
	}
	// the tablet opens port 5001 once it has the ETHR command
	for try := 0; ; try++ {
		if c.data, err = net.DialTimeout("tcp", dataAddr, 2*time.Second); err == nil {
			break
		}
		if try == 10 {
			cmd.Close()
			return nil, fmt.Errorf("the tablet did not open its data connection: %v", err)
		}
		time.Sleep(300 * time.Millisecond)
	}
	c.r = bufio.NewReaderSize(c.data, 1<<16)
	if _, err := c.reply(); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// Close ends the session.
func (c *Client) Close() {
	if c.cmd != nil {
		c.send("DCON")
		c.cmd.Close()
	}
	if c.data != nil {
		c.data.Close()
	}
}

func (c *Client) send(s string) error {
	c.cmd.SetWriteDeadline(time.Now().Add(c.Timeout))
	_, err := c.cmd.Write(append([]byte(s), 0))
	return err
}

// reply reads one zero-terminated reply. The text before a final "200 OK"
// is returned; any other final line is an error.
func (c *Client) reply() (string, error) {
	c.data.SetReadDeadline(time.Now().Add(c.Timeout))
	b, err := c.r.ReadBytes(0)
	if err != nil {
		return "", fmt.Errorf("the tablet stopped answering: %v", err)
	}
	s := string(b[:len(b)-1])
	if s == "200 OK" {
		return "", nil
	}
	if strings.HasSuffix(s, "\r\n200 OK") {
		return strings.TrimSuffix(s, "200 OK"), nil
	}
	return "", errors.New("the tablet said: " + s)
}

// Entry is one line of a directory listing.
type Entry struct {
	Name string
	Dir  bool
	Size int64
	Mode uint32
}

// List reads a directory.
func (c *Client) List(path string) ([]Entry, error) {
	if err := c.send("LIST " + path); err != nil {
		return nil, err
	}
	text, err := c.reply()
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, l := range strings.Split(text, "\r\n") {
		if len(l) < 4 {
			continue
		}
		f := strings.Fields(l[2:])
		if len(f) < 3 {
			continue
		}
		e := Entry{Dir: l[0] == 'D'}
		e.Size, _ = strconv.ParseInt(f[0], 10, 64)
		m, _ := strconv.ParseUint(f[1], 8, 32)
		e.Mode = uint32(m)
		e.Name = strings.TrimSuffix(strings.TrimSpace(l[2+strings.Index(l[2:], f[1])+len(f[1]):]), "/")
		if e.Name == "." || e.Name == ".." || e.Name == "" {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

var eofMark = []byte("101 EOF\x00")

// Retr copies the file (or device) at path to w. size is its length when
// known (a flash partition's, from /proc/mtd), or -1. progress, if set, is
// told the bytes copied so far.
func (c *Client) Retr(path string, size int64, w io.Writer, progress func(done int64)) (int64, error) {
	if err := c.send("RETR " + path); err != nil {
		return 0, err
	}
	if _, err := c.reply(); err != nil {
		return 0, err
	}
	if err := c.send("100 ACK: 0"); err != nil {
		return 0, err
	}
	var done int64
	buf := make([]byte, dftpBlock)
	for {
		n, eof, err := c.block(buf, size, done)
		if err != nil {
			return done, err
		}
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return done, err
			}
			done += int64(n)
			if progress != nil {
				progress(done)
			}
		}
		if eof {
			if size >= 0 && done != size {
				return done, fmt.Errorf("the tablet sent %d bytes of %d", done, size)
			}
			return done, nil
		}
	}
}

// block reads one block, acknowledging it, and reports the end of the file.
func (c *Client) block(buf []byte, size, done int64) (n int, eof bool, err error) {
	if size >= 0 {
		// known length: the block's size is known too
		want := int(min(int64(dftpBlock), size-done))
		c.data.SetReadDeadline(time.Now().Add(c.Timeout))
		if want > 0 {
			if _, err := io.ReadFull(c.r, buf[:want]); err != nil {
				return 0, false, fmt.Errorf("the copy stopped: %v", err)
			}
			if err := c.send("100 ACK: " + strconv.Itoa(want)); err != nil {
				return 0, false, err
			}
		}
		if want < dftpBlock {
			var m [8]byte
			if _, err := io.ReadFull(c.r, m[:]); err != nil || !bytes.Equal(m[:], eofMark) {
				return want, false, errors.New("the tablet did not finish the file as expected")
			}
			return want, true, nil
		}
		return want, false, nil
	}
	// unknown length: a block ends when it is full or the tablet goes quiet;
	// it is acknowledged whole, so whatever comes next starts a new block,
	// and the file ends with the EOF mark arriving as a block of its own
	for n < len(buf) {
		wait := c.Timeout
		if n > 0 {
			wait = 400 * time.Millisecond
		}
		c.data.SetReadDeadline(time.Now().Add(wait))
		k, err := c.r.Read(buf[n:])
		n += k
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() && n > 0 {
				break
			}
			return n, false, fmt.Errorf("the copy stopped: %v", err)
		}
		if n == len(eofMark) && bytes.Equal(buf[:n], eofMark) && c.r.Buffered() == 0 {
			break
		}
	}
	if bytes.Equal(buf[:n], eofMark) {
		return 0, true, nil
	}
	if err := c.send("100 ACK: " + strconv.Itoa(n)); err != nil {
		return n, false, err
	}
	return n, false, nil
}
