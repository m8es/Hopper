package ios

// More of libstdc++ out of line: std::list's node links, std::map/set's
// red-black tree balancing, and the copy-on-write std::string's _Rep
// management. Layouts follow GCC 4.2 (Apple's): list nodes are
// {next, prev}; tree nodes are {colour (red 0, black 1), parent, left,
// right}, the header node holding root, leftmost and rightmost; a string
// _Rep is {length, capacity, refcount} followed by the characters.

func init() {
	extraRegistrations = append(extraRegistrations, registerCxx2)
	dataSymbols["__ZNSs4_Rep20_S_empty_rep_storageE"] = func(m *Machine) uint32 {
		if m.emptyRep == 0 {
			m.emptyRep = m.malloc(16)
		}
		return m.emptyRep
	}
}

func registerCxx2(m *Machine) {
	reg := m.Register
	// ---- std::list ----
	next := func(n uint32) uint32 { return m.r32(n) }
	prev := func(n uint32) uint32 { return m.r32(n + 4) }
	setNext := func(n, v uint32) { m.w32(n, v) }
	setPrev := func(n, v uint32) { m.w32(n+4, v) }
	hook := func(m *Machine) { // this->hook(pos): insert this before pos
		x, pos := m.Arg(0), m.Arg(1)
		setNext(x, pos)
		setPrev(x, prev(pos))
		setNext(prev(pos), x)
		setPrev(pos, x)
	}
	unhook := func(m *Machine) {
		x := m.Arg(0)
		setNext(prev(x), next(x))
		setPrev(next(x), prev(x))
	}
	transfer := func(m *Machine) { // this->transfer(first, last): move [first, last) before this
		pos, first, last := m.Arg(0), m.Arg(1), m.Arg(2)
		if pos == last {
			return
		}
		setNext(prev(last), pos)
		setNext(prev(first), last)
		setNext(prev(pos), first)
		tmp := prev(pos)
		setPrev(pos, prev(last))
		setPrev(last, prev(first))
		setPrev(first, tmp)
	}
	reverse := func(m *Machine) {
		x := m.Arg(0)
		t := x
		for i := 0; i < 1<<24; i++ {
			n, p := next(t), prev(t)
			setNext(t, p)
			setPrev(t, n)
			t = n // the old next
			if t == x {
				break
			}
		}
	}
	swap := func(m *Machine) {
		x, y := m.Arg(0), m.Arg(1)
		switch {
		case next(x) != x && next(y) != y:
			nx, px, ny, py := next(x), prev(x), next(y), prev(y)
			setNext(x, ny)
			setPrev(x, py)
			setNext(y, nx)
			setPrev(y, px)
			setPrev(next(x), x)
			setNext(prev(x), x)
			setPrev(next(y), y)
			setNext(prev(y), y)
		case next(x) != x:
			setNext(y, next(x))
			setPrev(y, prev(x))
			setPrev(next(y), y)
			setNext(prev(y), y)
			setNext(x, x)
			setPrev(x, x)
		case next(y) != y:
			setNext(x, next(y))
			setPrev(x, prev(y))
			setPrev(next(x), x)
			setNext(prev(x), x)
			setNext(y, y)
			setPrev(y, y)
		}
	}
	for _, p := range []string{"__ZNSt15_List_node_base", "__ZNSt8__detail15_List_node_base"} {
		reg(p+"4hookEPS_", hook)
		reg(p+"7_M_hookEPS0_", hook)
		reg(p+"6unhookEv", unhook)
		reg(p+"9_M_unhookEv", unhook)
		reg(p+"8transferEPS_S0_", transfer)
		reg(p+"11_M_transferEPS0_S1_", transfer)
		reg(p+"7reverseEv", reverse)
		reg(p+"10_M_reverseEv", reverse)
		reg(p+"4swapERS_S0_", swap)
		reg(p+"4swapERS0_S1_", swap)
	}

	// ---- red-black trees ----
	const red, black = 0, 1
	color := func(n uint32) uint32 { return m.r32(n) }
	setColor := func(n, c uint32) { m.w32(n, c) }
	parent := func(n uint32) uint32 { return m.r32(n + 4) }
	left := func(n uint32) uint32 { return m.r32(n + 8) }
	right := func(n uint32) uint32 { return m.r32(n + 12) }
	setParent := func(n, v uint32) { m.w32(n+4, v) }
	setLeft := func(n, v uint32) { m.w32(n+8, v) }
	setRight := func(n, v uint32) { m.w32(n+12, v) }
	// root is the address of the header's parent field
	rotLeft := func(x, root uint32) {
		y := right(x)
		setRight(x, left(y))
		if left(y) != 0 {
			setParent(left(y), x)
		}
		setParent(y, parent(x))
		switch {
		case x == m.r32(root):
			m.w32(root, y)
		case x == left(parent(x)):
			setLeft(parent(x), y)
		default:
			setRight(parent(x), y)
		}
		setLeft(y, x)
		setParent(x, y)
	}
	rotRight := func(x, root uint32) {
		y := left(x)
		setLeft(x, right(y))
		if right(y) != 0 {
			setParent(right(y), x)
		}
		setParent(y, parent(x))
		switch {
		case x == m.r32(root):
			m.w32(root, y)
		case x == right(parent(x)):
			setRight(parent(x), y)
		default:
			setLeft(parent(x), y)
		}
		setRight(y, x)
		setParent(x, y)
	}
	reg("__ZSt29_Rb_tree_insert_and_rebalancebPSt18_Rb_tree_node_baseS0_RS_", func(m *Machine) {
		insLeft, x, p, h := m.Arg(0)&0xff != 0, m.Arg(1), m.Arg(2), m.Arg(3)
		root := h + 4
		setParent(x, p)
		setLeft(x, 0)
		setRight(x, 0)
		setColor(x, red)
		if insLeft {
			setLeft(p, x)
			if p == h {
				setParent(h, x)
				setRight(h, x)
			} else if p == left(h) {
				setLeft(h, x)
			}
		} else {
			setRight(p, x)
			if p == right(h) {
				setRight(h, x)
			}
		}
		for x != m.r32(root) && color(parent(x)) == red {
			xpp := parent(parent(x))
			if parent(x) == left(xpp) {
				y := right(xpp)
				if y != 0 && color(y) == red {
					setColor(parent(x), black)
					setColor(y, black)
					setColor(xpp, red)
					x = xpp
				} else {
					if x == right(parent(x)) {
						x = parent(x)
						rotLeft(x, root)
					}
					setColor(parent(x), black)
					setColor(xpp, red)
					rotRight(xpp, root)
				}
			} else {
				y := left(xpp)
				if y != 0 && color(y) == red {
					setColor(parent(x), black)
					setColor(y, black)
					setColor(xpp, red)
					x = xpp
				} else {
					if x == left(parent(x)) {
						x = parent(x)
						rotRight(x, root)
					}
					setColor(parent(x), black)
					setColor(xpp, red)
					rotLeft(xpp, root)
				}
			}
		}
		setColor(m.r32(root), black)
	})
	reg("__ZSt28_Rb_tree_rebalance_for_erasePSt18_Rb_tree_node_baseRS_", func(m *Machine) {
		z, h := m.Arg(0), m.Arg(1)
		root, leftmost, rightmost := h+4, h+8, h+12
		y := z
		var x, xParent uint32
		if left(y) == 0 {
			x = right(y)
		} else if right(y) == 0 {
			x = left(y)
		} else {
			y = right(y)
			for left(y) != 0 {
				y = left(y)
			}
			x = right(y)
		}
		if y != z {
			// relink y in place of z; y is z's successor
			setParent(left(z), y)
			setLeft(y, left(z))
			if y != right(z) {
				xParent = parent(y)
				if x != 0 {
					setParent(x, parent(y))
				}
				setLeft(parent(y), x)
				setRight(y, right(z))
				setParent(right(z), y)
			} else {
				xParent = y
			}
			switch {
			case m.r32(root) == z:
				m.w32(root, y)
			case left(parent(z)) == z:
				setLeft(parent(z), y)
			default:
				setRight(parent(z), y)
			}
			setParent(y, parent(z))
			c := color(y)
			setColor(y, color(z))
			setColor(z, c)
			y = z // y now points to the node actually removed
		} else {
			xParent = parent(y)
			if x != 0 {
				setParent(x, parent(y))
			}
			switch {
			case m.r32(root) == z:
				m.w32(root, x)
			case left(parent(z)) == z:
				setLeft(parent(z), x)
			default:
				setRight(parent(z), x)
			}
			if m.r32(leftmost) == z {
				if right(z) == 0 {
					m.w32(leftmost, parent(z))
				} else {
					n := x
					for left(n) != 0 {
						n = left(n)
					}
					m.w32(leftmost, n)
				}
			}
			if m.r32(rightmost) == z {
				if left(z) == 0 {
					m.w32(rightmost, parent(z))
				} else {
					n := x
					for right(n) != 0 {
						n = right(n)
					}
					m.w32(rightmost, n)
				}
			}
		}
		if color(y) != red {
			for x != m.r32(root) && (x == 0 || color(x) == black) {
				if x == left(xParent) {
					w := right(xParent)
					if color(w) == red {
						setColor(w, black)
						setColor(xParent, red)
						rotLeft(xParent, root)
						w = right(xParent)
					}
					if (left(w) == 0 || color(left(w)) == black) && (right(w) == 0 || color(right(w)) == black) {
						setColor(w, red)
						x = xParent
						xParent = parent(xParent)
					} else {
						if right(w) == 0 || color(right(w)) == black {
							setColor(left(w), black)
							setColor(w, red)
							rotRight(w, root)
							w = right(xParent)
						}
						setColor(w, color(xParent))
						setColor(xParent, black)
						if right(w) != 0 {
							setColor(right(w), black)
						}
						rotLeft(xParent, root)
						break
					}
				} else {
					w := left(xParent)
					if color(w) == red {
						setColor(w, black)
						setColor(xParent, red)
						rotRight(xParent, root)
						w = left(xParent)
					}
					if (right(w) == 0 || color(right(w)) == black) && (left(w) == 0 || color(left(w)) == black) {
						setColor(w, red)
						x = xParent
						xParent = parent(xParent)
					} else {
						if left(w) == 0 || color(left(w)) == black {
							setColor(right(w), black)
							setColor(w, red)
							rotLeft(w, root)
							w = left(xParent)
						}
						setColor(w, color(xParent))
						setColor(xParent, black)
						if left(w) != 0 {
							setColor(left(w), black)
						}
						rotRight(xParent, root)
						break
					}
				}
			}
			if x != 0 {
				setColor(x, black)
			}
		}
		m.Ret(y)
	})
	inc := func(m *Machine) {
		x := m.Arg(0)
		if right(x) != 0 {
			x = right(x)
			for left(x) != 0 {
				x = left(x)
			}
		} else {
			y := parent(x)
			for x == right(y) {
				x = y
				y = parent(y)
			}
			if right(x) != y {
				x = y
			}
		}
		m.Ret(x)
	}
	dec := func(m *Machine) {
		x := m.Arg(0)
		switch {
		case color(x) == red && parent(parent(x)) == x:
			x = right(x)
		case left(x) != 0:
			y := left(x)
			for right(y) != 0 {
				y = right(y)
			}
			x = y
		default:
			y := parent(x)
			for x == left(y) {
				x = y
				y = parent(y)
			}
			x = y
		}
		m.Ret(x)
	}
	reg("__ZSt18_Rb_tree_incrementPSt18_Rb_tree_node_base", inc)
	reg("__ZSt18_Rb_tree_incrementPKSt18_Rb_tree_node_base", inc)
	reg("__ZSt18_Rb_tree_decrementPSt18_Rb_tree_node_base", dec)
	reg("__ZSt18_Rb_tree_decrementPKSt18_Rb_tree_node_base", dec)
	reg("__ZSt20_Rb_tree_black_countPKSt18_Rb_tree_node_baseS1_", func(m *Machine) {
		node, root := m.Arg(0), m.Arg(1)
		n := uint32(0)
		for node != 0 {
			if color(node) == black {
				n++
			}
			if node == root {
				break
			}
			node = parent(node)
		}
		m.Ret(n)
	})

	// ---- std::string's _Rep ----
	dispose := func(m *Machine) {
		rep := m.Arg(0)
		if rep == 0 || rep == m.emptyRep {
			return
		}
		rc := int32(m.r32(rep + 8))
		if rc <= 0 {
			m.free(rep)
			return
		}
		m.w32(rep+8, uint32(rc-1))
	}
	reg("__ZNSs4_Rep10_M_disposeERKSaIcE", dispose)
	reg("__ZNSs4_Rep10_M_destroyERKSaIcE", func(m *Machine) {
		if r := m.Arg(0); r != 0 && r != m.emptyRep {
			m.free(r)
		}
	})
	reg("__ZNSs4_Rep9_S_createEmmRKSaIcE", func(m *Machine) {
		capa := m.Arg(0)
		if old := m.Arg(1); capa > old && capa < 2*old {
			capa = 2 * old
		}
		p := m.malloc(12 + capa + 1)
		m.w32(p, 0)
		m.w32(p+4, capa)
		m.w32(p+8, 0)
		m.w8(p+12, 0)
		m.Ret(p)
	})
	reg("__ZNSs4_Rep8_M_cloneERKSaIcEm", func(m *Machine) {
		rep, extra := m.Arg(0), m.Arg(2)
		n := m.r32(rep)
		capa := n + extra
		p := m.malloc(12 + capa + 1)
		m.w32(p, n)
		m.w32(p+4, capa)
		m.w32(p+8, 0)
		copy(m.RAM[p+12:p+12+n], m.RAM[rep+12:rep+12+n])
		m.w8(p+12+n, 0)
		m.Ret(p + 12)
	})
	reg("__ZNSs4_Rep7_M_grabERKSaIcES2_", func(m *Machine) {
		rep := m.Arg(0)
		if int32(m.r32(rep+8)) >= 0 {
			m.w32(rep+8, m.r32(rep+8)+1)
			m.Ret(rep + 12)
			return
		}
		n := m.r32(rep)
		p := m.newStdRep(string(m.bytes(rep+12, n)))
		m.Ret(p)
	})
	reg("__ZNSs12_S_constructIPKcEEPcT_S3_RKSaIcESt20forward_iterator_tag", func(m *Machine) {
		b, e := m.Arg(0), m.Arg(1)
		if e < b {
			e = b
		}
		m.Ret(m.newStdRep(string(m.bytes(b, e-b))))
	})
	reg("__ZNSs12_S_constructIPcEES0_T_S1_RKSaIcESt20forward_iterator_tag", m.importFn("__ZNSs12_S_constructIPKcEEPcT_S3_RKSaIcESt20forward_iterator_tag"))
	reg("__ZNSs12_M_leak_hardEv", func(m *Machine) {})
	reg("__ZNSs9_M_mutateEmmm", func(m *Machine) {
		// replace len1 characters at pos with room for len2
		obj, pos, len1, len2 := m.Arg(0), m.Arg(1), m.Arg(2), m.Arg(3)
		s := m.stdString(obj)
		if int(pos) > len(s) {
			pos = uint32(len(s))
		}
		end := min(int(pos+len1), len(s))
		ns := s[:pos] + string(make([]byte, len2)) + s[end:]
		m.setStdString(obj, ns)
	})

	// ---- Mach semaphores (one thread runs at a time here) ----
	var nextSem uint32 = 0x5e00
	reg("_semaphore_create", func(m *Machine) {
		nextSem++
		if m.Arg(1) != 0 {
			m.w32(m.Arg(1), nextSem)
		}
		m.Ret(0)
	})
	for _, n := range []string{"_semaphore_destroy", "_semaphore_signal", "_semaphore_signal_all", "_semaphore_wait", "_semaphore_timedwait"} {
		reg(n, func(m *Machine) { m.Ret(0) })
	}
}
