// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"bytes"
	"fmt"
	"slices"
	"testing"

	"github.com/mtrisic/gozilog/z80"
	"github.com/stretchr/testify/require"
)

// Medium is a storage's device with its medium in, for CheckStorage.
type Medium interface {
	Device
	Block(n uint32) []byte // block n itself, to be read and changed; nil past the end
	Attach(in bool)        // takes the device out of the machine or puts it back
}

// Fault is a way for the device to refuse and the error the driver tells it with.
type Fault struct {
	Name  string
	Make  func(Medium)
	Entry int  // Start, Read or Write: the entry that fails, those before it work
	Error byte // Err*
}

// Storage is a storage driver under CheckStorage: one device of it.
type Storage struct {
	File     []byte   // the QCD file
	Machines []string // the tags of the machines the driver takes; nil: it leaves the choice to the rules and takes any
	Row      Row      // the storage row, as it is to be

	// Plug makes the device, its medium in; nil: the driver has none, its installation alone is checked.
	Plug   func(t testing.TB, host Host) Medium
	Empty  func(Medium) // takes the medium out, its controller stays; nil: there is no controller without the medium
	Blocks []uint32     // blocks the medium has: 0, 1, the last one, and some with every byte of the number in use
	Past   []uint32     // blocks past its end
	Faults []Fault
}

// Machines are the tags QC gives an installer.
var Machines = []string{"ZX ", "PEN", "EBC", "ATM", "SCO", "PRO", "GMX", "ETS"}

const otherTag = "???" // no machine's

// The places of a check: the resident low and up to #C000, a buffer between.
const (
	lowAt  = 0x6003
	mainAt = 0x9000
)

// CheckStorage is the checks every storage driver goes through, the contract of driver.asm: the file, its installation,
// the storage row, the blocks, the errors, and what each call keeps.
func CheckStorage(t *testing.T, s Storage) {
	CheckHeader(t, s.File)
	if s.Machines == nil {
		s.Machines = append(slices.Clone(Machines), otherTag)
	}
	from, to := Resident(s.File)
	room := to - from
	places := []Place{{At: lowAt, Room: uint16(room)}, {At: uint16(0xC000 - room), Room: uint16(room)}}
	type check struct {
		name string
		run  func(*testing.T)
	}
	checks := []check{
		{"install", func(t *testing.T) { s.checkInstall(t, places) }},
		{"refuse", func(t *testing.T) { s.checkRefusal(t, room) }},
	}
	if s.Plug != nil {
		require.NotEmpty(t, s.Blocks)
		checks = append(checks,
			check{"blocks, low", func(t *testing.T) { s.checkBlocks(t, places[0], true) }},
			check{"blocks, high", func(t *testing.T) { s.checkBlocks(t, places[1], false) }},
			check{"Use first", func(t *testing.T) { s.checkUseFirst(t, places[0]) }},
			check{"moved", func(t *testing.T) { s.checkMoved(t, places) }},
			check{"Shutdown", func(t *testing.T) { s.checkShutdown(t, places[0]) }},
			check{"faults", func(t *testing.T) { s.checkFaults(t, places[0]) }},
			check{"taken out", func(t *testing.T) { s.checkTakenOut(t, places[0]) }},
			check{"taken out in Start", func(t *testing.T) { s.checkTakenInCall(t, places[0], Start) }},
			check{"taken out in Read", func(t *testing.T) { s.checkTakenInCall(t, places[0], Read) }},
			check{"taken out in Write", func(t *testing.T) { s.checkTakenInCall(t, places[0], Write) }},
			check{"a stuck bus", func(t *testing.T) { s.checkStuck(t, places[0]) }})
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			c.run(t)
		})
	}
}

// machine is a machine with the device in it and the medium's blocks filled, each with bytes of its own.
func (s Storage) machine(t testing.TB) (*Machine, Medium) {
	m := NewMachine()
	if s.Plug == nil {
		return m, nil
	}
	medium := s.Plug(t, m)
	m.Device = medium
	for _, n := range s.Blocks {
		block := medium.Block(n)
		require.Len(t, block, BlockSize, "block %d", n)
		copy(block, pattern(n, 0))
	}
	return m, medium
}

// pattern is a block's bytes: no two blocks or salts have the same, nor two halves of one.
func pattern(n uint32, salt int) []byte {
	block := make([]byte, BlockSize)
	x := n*2654435761 + uint32(salt)*40503 + 1
	for i := range block {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		block[i] = byte(x >> 11)
	}
	return block
}

func (s Storage) install(t testing.TB, m *Machine, p Place) *Driver {
	t.Helper()
	p.Machine = s.Machines[0]
	d, _ := Install(t, m, s.File, p)
	require.True(t, d != nil, "installed at #%04X, %d bytes", p.At, p.Room)
	return d
}

// ready is the driver installed at p and its device started.
func (s Storage) ready(t testing.TB, p Place) (*Driver, Medium) {
	t.Helper()
	m, medium := s.machine(t)
	d := s.install(t, m, p)
	d.Entry(Init, m.registers())
	d.started(t)
	return d, medium
}

func (d *Driver) started(t testing.TB) {
	t.Helper()
	r := d.Begin(mainAt)
	require.False(t, r.Failed, "Start: error %d", r.Error)
}

// checkInstall: on each of its machines, at each place, with the interrupts on and off, the row and the entries in
// place.
func (s Storage) checkInstall(t *testing.T, places []Place) {
	for _, tag := range s.Machines {
		for i, p := range places {
			m, _ := s.machine(t)
			m.Interrupts = i == 0
			p.Machine = tag
			d, _ := Install(t, m, s.File, p)
			require.True(t, d != nil, "%s, #%04X", tag, p.At)
			row := d.Row()
			require.Equal(t, s.Row, row, "the storage row")
			require.Regexp(t, `^[A-Z0-9]{2,3} ?$`, row.Tag, "the tag")
			require.Len(t, row.Tag, 3, "the tag")
			require.Regexp(t, `^[!-~][ -~]{5}$`, row.Name, "the name")
			for entry := Init; entry < Entries; entry += 3 {
				at := p.At + uint16(entry)
				if entry == Init {
					require.EqualValues(t, 0xC9, d.Peek(at), "Init is a RET")
				}
				switch d.Peek(at) {
				case 0xC9:
				case 0xC3:
					to := int(d.Peek(at+1)) | int(d.Peek(at+2))<<8
					require.True(t, to >= int(p.At)+Entries+RowLength && to < int(p.At)+d.Room,
						"entry %d: JP #%04X out of the resident", entry, to)
				default:
					require.Fail(t, "an entry is a JP or a RET", "entry %d: #%02X", entry, d.Peek(at))
				}
			}
			d.Entry(Init, m.registers())
			d.Quit()
		}
	}
}

// checkRefusal: a machine that can't have the device, no port of its reached, one that has none in it, the answer quick,
// and one with its controller alone. With no TR-DOS the driver works or refuses.
func (s Storage) checkRefusal(t *testing.T, room int) {
	p := Place{At: lowAt, Room: uint16(room)}
	for _, tag := range append(slices.Clone(Machines), otherTag) {
		if slices.Contains(s.Machines, tag) {
			continue
		}
		m, medium := s.machine(t)
		ports := &counted{Medium: medium}
		if medium != nil {
			m.Device = ports
		}
		p.Machine = tag
		d, _ := Install(t, m, s.File, p)
		require.True(t, d == nil, "installed on %q", tag)
		require.Zero(t, ports.accesses, "the installer on %q: the device's ports reached", tag)
	}
	if s.Plug == nil {
		return
	}
	for _, tag := range s.Machines {
		m, medium := s.machine(t)
		medium.Attach(false)
		p.Machine = tag
		d, took := Install(t, m, s.File, p)
		require.True(t, d == nil, "%s: installed with no device", tag)
		require.LessOrEqual(t, took, uint64(AbsentLimit), "%s: T-states to find no device", tag)

		if s.Empty != nil {
			m, medium = s.machine(t)
			s.Empty(medium)
			d, _ = Install(t, m, s.File, p)
			require.True(t, d == nil, "%s: installed with no medium", tag)
		}

		m, _ = s.machine(t)
		m.Trdos = nil
		q := p
		q.NoTrdos = true
		if d, _ = Install(t, m, s.File, q); d != nil {
			d.started(t)
			require.False(t, d.ReadBlock(s.Blocks[0], mainAt).Failed)
			require.Equal(t, pattern(s.Blocks[0], 0), d.Bytes(mainAt, BlockSize))
		}
	}
}

// checkBlocks: each block read and written, and no other, in the main memory and at #C000 with several pages there.
func (s Storage) checkBlocks(t *testing.T, p Place, low bool) {
	type buffer struct {
		at   uint16
		page int
	}
	buffers := []buffer{{mainAt, 1}, {mainAt + 1, 1}, {0xC000, 0}, {0xD0FF, 3}, {0xE000, 7}, {0xFE00, 4}}
	if low { // the resident isn't there
		buffers = append(buffers, buffer{0xBF01, 6})
	}
	for _, interrupts := range []bool{false, true} {
		d, medium := s.ready(t, p)
		d.Interrupts = interrupts
		want := map[uint32][]byte{}
		for _, n := range s.Blocks {
			want[n] = pattern(n, 0)
		}
		for i, b := range buffers {
			d.Page = b.page
			if i%2 == 0 { // it may be started at any time
				r := d.Begin(b.at)
				require.False(t, r.Failed, "Start, the scratch at #%04X: error %d", b.at, r.Error)
			}
			for _, n := range s.Blocks {
				what := fmt.Sprintf("block %d, #%04X, page %d", n, b.at, b.page)
				r := d.ReadBlock(n, b.at)
				require.False(t, r.Failed, "Read, %s: error %d", what, r.Error)
				require.Equal(t, want[n], d.Bytes(b.at, BlockSize), "Read, %s", what)

				want[n] = pattern(n, i+1)
				d.Load(b.at, want[n])
				r = d.WriteBlock(n, b.at)
				require.False(t, r.Failed, "Write, %s: error %d", what, r.Error)
				for _, other := range s.Blocks {
					require.True(t, bytes.Equal(want[other], medium.Block(other)), "Write, %s: block %d", what, other)
				}
			}
		}
		for _, n := range s.Past {
			require.Nil(t, medium.Block(n), "block %d is past the end", n)
			for what, r := range map[string]Result{"Read": d.ReadBlock(n, mainAt), "Write": d.WriteBlock(n, mainAt)} {
				require.True(t, r.Failed, "%s past the end, block %d", what, n)
				require.Equal(t, byte(ErrCard), r.Error, "%s past the end, block %d", what, n)
			}
		}
		for _, n := range s.Blocks {
			require.True(t, bytes.Equal(want[n], medium.Block(n)), "block %d after writes past the end", n)
		}
	}
}

// checkShutdown: quick with the device in, taken out and on a stuck bus, and it leaves the blocks as they are.
func (s Storage) checkShutdown(t *testing.T, p Place) {
	d, medium := s.ready(t, p)
	for _, in := range []bool{true, false} {
		medium.Attach(in)
		d.Quit()
		d.Quit()
	}
	for _, n := range s.Blocks {
		require.Equal(t, pattern(n, 0), medium.Block(n), "block %d after Shutdown", n)
	}
	d, _ = s.ready(t, p)
	d.Device = stuck(0xFF)
	d.Quit()
}

func (s Storage) checkFaults(t *testing.T, p Place) {
	for _, f := range s.Faults {
		m, medium := s.machine(t)
		d := s.install(t, m, p)
		if f.Entry != Start {
			d.started(t)
		}
		f.Make(medium)
		var r Result
		switch f.Entry {
		case Start:
			r = d.Begin(mainAt)
		case Read:
			r = d.ReadBlock(s.Blocks[0], mainAt)
		case Write:
			r = d.WriteBlock(s.Blocks[0], mainAt)
		default:
			require.Fail(t, "a fault is of Start, Read or Write", f.Name)
		}
		require.True(t, r.Failed, f.Name)
		require.Equal(t, f.Error, r.Error, f.Name)
	}
}

// checkUseFirst: Use before the first Start, with any byte, reaches no port and doesn't get in Start's way.
func (s Storage) checkUseFirst(t *testing.T, p Place) {
	m, medium := s.machine(t)
	d := s.install(t, m, p)
	ports := &counted{Medium: medium}
	d.Device = ports
	for token := range 256 {
		d.Entry(Use, z80.State{BC: 0xA500 | uint16(token)})
		require.Zero(t, ports.accesses, "Use, C = #%02X: the device's ports reached", token)
		if token%51 == 0 {
			d.started(t)
			require.False(t, d.ReadBlock(s.Blocks[0], mainAt).Failed, "after Use, C = #%02X", token)
			require.Equal(t, pattern(s.Blocks[0], 0), d.Bytes(mainAt, BlockSize), "after Use, C = #%02X", token)
			ports.accesses = 0
		}
	}
}

// checkMoved: the resident taken out of the memory after each call and put back at another address, as the installer left
// it: with Start's byte given to Use the blocks are read and written on, with no other Start.
func (s Storage) checkMoved(t *testing.T, places []Place) {
	d, medium := s.ready(t, places[0])
	for i, n := range s.Blocks {
		for step, call := range []func() Result{
			func() Result { return d.ReadBlock(n, mainAt) },
			func() Result {
				d.Load(mainAt, pattern(n, 1))
				return d.WriteBlock(n, mainAt)
			},
		} {
			p := places[(i+step+1)%len(places)]
			require.True(t, d.Place(p.At, int(p.Room)))
			d.Entry(Use, z80.State{BC: uint16(d.Token)})
			require.False(t, call().Failed, "block %d, the resident at #%04X", n, p.At)
			require.Equal(t, pattern(n, step), d.Bytes(mainAt, BlockSize), "block %d", n)
		}
		require.True(t, bytes.Equal(pattern(n, 1), medium.Block(n)), "block %d on the medium", n)
	}
}

// checkTakenOut: with the device out between two calls each entry says so. Once it is back a Read with no Start fails or
// reads right, and Start brings it to work.
func (s Storage) checkTakenOut(t *testing.T, p Place) {
	n := s.Blocks[0]
	for _, entry := range []string{"Start", "Read", "Write"} {
		d, medium := s.ready(t, p)
		medium.Attach(false)
		call := map[string]func() Result{
			"Start": func() Result { return d.Begin(mainAt) },
			"Read":  func() Result { return d.ReadBlock(n, mainAt) },
			"Write": func() Result { return d.WriteBlock(n, mainAt) },
		}[entry]
		for range 2 {
			r := call()
			require.True(t, r.Failed, "%s with no device", entry)
			require.Equal(t, byte(ErrNoDisk), r.Error, "%s with no device", entry)
		}
		medium.Attach(true)
		if r := d.ReadBlock(n, mainAt); !r.Failed { // QC asks so first, with no Start
			require.Equal(t, pattern(n, 0), d.Bytes(mainAt, BlockSize), "Read before Start, the device back after %s", entry)
		}
		d.started(t)
		require.False(t, d.ReadBlock(n, mainAt).Failed, "Read, the device back after %s", entry)
		require.Equal(t, pattern(n, 0), d.Bytes(mainAt, BlockSize), "Read, the device back after %s", entry)
	}
}

// counted is a device that counts the accesses to its ports and goes away after some of them.
type counted struct {
	Medium
	accesses int
	most     int // 0: it stays
}

func (c *counted) count(ours bool) {
	if ours {
		if c.accesses++; c.accesses == c.most {
			c.Attach(false)
		}
	}
}

func (c *counted) In(port uint16) (byte, bool) {
	value, ours := c.Medium.In(port)
	c.count(ours)
	return value, ours
}

func (c *counted) Out(port uint16, value byte) bool {
	ours := c.Medium.Out(port, value)
	c.count(ours)
	return ours
}

// checkTakenInCall: the device goes away after each of the entry's accesses in turn. The call ends; where it says all
// is well, the block is right.
func (s Storage) checkTakenInCall(t *testing.T, p Place, entry int) {
	n := s.Blocks[0]
	d, medium := s.ready(t, p)
	old, written := pattern(n, 0), pattern(n, 1)
	for after := 1; ; after++ {
		d.Device = medium
		medium.Attach(true)
		d.started(t)
		copy(medium.Block(n), old)
		device := &counted{Medium: medium, most: after}
		d.Device = device
		var r Result
		done := true
		switch entry {
		case Start:
			r = d.Begin(mainAt)
		case Read:
			r = d.ReadBlock(n, mainAt)
			done = bytes.Equal(old, d.Bytes(mainAt, BlockSize))
		case Write:
			d.Load(mainAt, written)
			r = d.WriteBlock(n, mainAt)
			done = bytes.Equal(written, medium.Block(n))
		}
		require.True(t, r.Failed || done, "the call says all is well, the device out after its access %d", after)
		if r.Failed {
			require.Equal(t, byte(ErrNoDisk), r.Error, "the device out after the call's access %d", after)
		}
		if device.accesses < after { // the call needs no more accesses
			require.False(t, r.Failed, "the device in: error %d", r.Error)
			require.Greater(t, after, 1, "the call doesn't reach the device")
			return
		}
	}
}

// stuck is a bus where every port reads the same.
type stuck byte

func (s stuck) In(uint16) (byte, bool) { return byte(s), true }
func (s stuck) Out(uint16, byte) bool  { return false }

// checkStuck: a device that answers one byte whatever is asked, a busy flag that never falls among them: every call
// ends, the installer's too.
func (s Storage) checkStuck(t *testing.T, p Place) {
	for _, value := range []stuck{0x00, 0x01, 0x08, 0x10, 0x20, 0x21, 0x40, 0x41, 0x48, 0x50, 0x58, 0x5A, 0x7F, 0x80, 0xA5,
		0xC0, 0xFE, 0xFF} {
		t.Run(fmt.Sprintf("%02X", byte(value)), func(t *testing.T) {
			t.Parallel()
			d, _ := s.ready(t, p)
			d.Device = value
			d.Begin(mainAt)
			d.ReadBlock(s.Blocks[0], mainAt)
			d.WriteBlock(s.Blocks[0], mainAt)
			m := NewMachine()
			m.Device = value
			p.Machine = s.Machines[0]
			Install(t, m, s.File, p)
		})
	}
}
