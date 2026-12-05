package ios

// NSXMLParser: an event-driven XML reader. parse walks the document with
// Go's XML decoder and calls the delegate's methods for each element,
// run of text and the document's start and end, as Foundation's does.

import (
	"bytes"
	"encoding/xml"
	"io"
	"strings"
)

type xmlParser struct {
	data       []byte
	delegate   uint32
	namespaces bool
	abort      bool
	line       int
	err        uint32
}

func init() { extraRegistrations = append(extraRegistrations, registerXMLParser) }

func registerXMLParser(m *Machine) {
	o := m.objc
	auto := o.autorelease
	px := o.defineHost("NSXMLParser", "NSObject", 4)
	st := func(self uint32) *xmlParser {
		if p, ok := o.state[self].(*xmlParser); ok {
			return p
		}
		p := &xmlParser{}
		o.state[self] = p
		return p
	}
	px.inst["initWithData:"] = func(m *Machine, self, sel uint32) {
		st(self).data = append([]byte(nil), o.dataBytes(m.Arg(2))...)
		m.Ret(self)
	}
	px.inst["initWithContentsOfURL:"] = func(m *Machine, self, sel uint32) {
		p, _ := o.msgSend(m.Arg(2), "path")
		b, err := m.readGuestFile(o.str(p))
		if err != nil {
			o.release(self)
			m.Ret(0)
			return
		}
		st(self).data = b
		m.Ret(self)
	}
	px.inst["initWithStream:"] = func(m *Machine, self, sel uint32) { st(self); m.Ret(self) }
	px.inst["delegate"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).delegate) }
	px.inst["setDelegate:"] = func(m *Machine, self, sel uint32) { st(self).delegate = m.Arg(2) }
	px.inst["setShouldProcessNamespaces:"] = func(m *Machine, self, sel uint32) { st(self).namespaces = m.Arg(2) != 0 }
	px.inst["shouldProcessNamespaces"] = func(m *Machine, self, sel uint32) { m.Ret(b2w(st(self).namespaces)) }
	for _, s := range []string{"setShouldReportNamespacePrefixes:", "setShouldResolveExternalEntities:"} {
		px.inst[s] = func(m *Machine, self, sel uint32) {}
	}
	px.inst["abortParsing"] = func(m *Machine, self, sel uint32) { st(self).abort = true }
	px.inst["parserError"] = func(m *Machine, self, sel uint32) { m.Ret(st(self).err) }
	px.inst["lineNumber"] = func(m *Machine, self, sel uint32) { m.Ret(uint32(st(self).line)) }
	px.inst["columnNumber"] = func(m *Machine, self, sel uint32) { m.Ret(0) }
	px.inst["parse"] = func(m *Machine, self, sel uint32) {
		p := st(self)
		d := p.delegate
		responds := map[string]bool{}
		has := func(s string) bool {
			if v, ok := responds[s]; ok {
				return v
			}
			r, _ := o.msgSend(d, "respondsToSelector:", o.sel(s))
			responds[s] = r != 0
			return r != 0
		}
		call := func(s string, args ...uint32) {
			if d != 0 && has(s) {
				o.msgSend(d, s, append([]uint32{self}, args...)...)
			}
		}
		p.abort = false
		dec := xml.NewDecoder(bytes.NewReader(p.data))
		dec.Strict = false
		dec.AutoClose = xml.HTMLAutoClose
		dec.Entity = xml.HTMLEntity
		dec.CharsetReader = func(label string, in io.Reader) (io.Reader, error) { return in, nil }
		call("parserDidStartDocument:")
		ok := true
		name := func(n xml.Name) (string, uint32) {
			local := n.Local
			if p.namespaces {
				if n.Space == "" {
					return local, 0
				}
				return local, auto(o.newString(n.Space))
			}
			if n.Space != "" {
				// the decoder resolves prefixes; without namespace
				// processing the app expects the qualified name
				return n.Space + ":" + local, 0
			}
			return local, 0
		}
		for !p.abort && m.Halt == "" {
			var tok xml.Token
			var err error
			if p.namespaces {
				tok, err = dec.Token() // resolves prefixes to namespace URIs
			} else {
				tok, err = dec.RawToken()
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				ok = false
				e, _ := o.msgSend(o.hosts["NSError"].cls, "errorWithDomain:code:userInfo:", auto(o.newString("NSXMLParserErrorDomain")), 4, 0)
				o.retain(e)
				o.release(p.err)
				p.err = e
				call("parser:parseErrorOccurred:", e)
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				n, ns := name(t.Name)
				attrs, ad := o.newDict(false)
				auto(attrs)
				for _, a := range t.Attr {
					if p.namespaces && (a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns") {
						continue // namespace declarations aren't attributes
					}
					an, _ := name(a.Name)
					o.dictSet(ad, auto(o.newString(an)), auto(o.newString(a.Value)))
				}
				ns0 := ns
				qn := uint32(0)
				if p.namespaces {
					qn = auto(o.newString(n))
				}
				call("parser:didStartElement:namespaceURI:qualifiedName:attributes:", auto(o.newString(n)), ns0, qn, attrs)
			case xml.EndElement:
				n, ns := name(t.Name)
				qn := uint32(0)
				if p.namespaces {
					qn = auto(o.newString(n))
				}
				call("parser:didEndElement:namespaceURI:qualifiedName:", auto(o.newString(n)), ns, qn)
			case xml.CharData:
				if len(t) > 0 {
					call("parser:foundCharacters:", auto(o.newString(string(t))))
				}
				p.line += strings.Count(string(t), "\n")
			case xml.Comment:
				call("parser:foundComment:", auto(o.newString(string(t))))
			case xml.ProcInst:
				call("parser:foundProcessingInstructionWithTarget:data:", auto(o.newString(t.Target)), auto(o.newString(string(t.Inst))))
			}
		}
		if ok && !p.abort {
			call("parserDidEndDocument:")
		}
		m.Ret(b2w(ok && !p.abort))
	}
	px.inst["dealloc"] = func(m *Machine, self, sel uint32) {
		if p, ok := o.state[self].(*xmlParser); ok {
			o.release(p.err)
		}
		delete(o.state, self)
		m.free(self)
	}
}
