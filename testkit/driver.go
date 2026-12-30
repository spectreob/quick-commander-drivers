// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"bytes"
	"testing"

	"github.com/mtrisic/gozilog/z80"
	"github.com/stretchr/testify/require"
)

// Limits of a call in T-states of a 3.5 MHz Z80. Every call of a driver ends within CallLimit, whatever its device
// does; an installer that finds no device answers within AbsentLimit, as it runs at each start of QC. Shutdown ends
// within ShutdownLimit.
const (
	Second      = 3_500_000
	CallLimit   = 30 * Second
	AbsentLimit = Second / 10

	ShutdownLimit = Second / 10
)

// Row is a storage row of a resident.
type Row struct {
	Tag, Name string // padded with spaces: 3 and 6 characters
}

// Place is where QC puts a driver's resident.
type Place struct {
	At, Room uint16
	Machine  string // the machine's tag
	NoTrdos  bool   // no gateway: IX = 0
}

// Driver is a resident installed on a machine.
type Driver struct {
	*Machine
	At    uint16 // its first entry
	Room  int    // the bytes it was given, all it may change of its own
	Token byte   // the device's byte, the C of the last good Start

	file []byte // as the installer left it
	t    testing.TB
}

// registers are distinct values in every register: a call that must keep one is seen to.
func (m *Machine) registers() z80.State {
	return z80.State{IFF1: m.Interrupts, IFF2: m.Interrupts, AF: 0x1200, BC: 0x3456, DE: 0x789A, HL: 0xBCDE,
		AF2: 0x1122, BC2: 0x3344, DE2: 0x5566, HL2: 0x7788, IX: 0x99AA, IY: 0x5C3A, SP: stackAt, I: 0x3F, IM: 1}
}

// keep checks what every call keeps: the page, the stack, the interrupts, IY and the second set of registers.
func (m *Machine) keep(t testing.TB, what string, before, after z80.State, page int) {
	t.Helper()
	require.Equal(t, page, m.Page, "%s: the page at #C000", what)
	require.Equal(t, before.SP, after.SP, "%s: SP", what)
	require.Equal(t, before.IY, after.IY, "%s: IY", what)
	require.Equal(t, []any{before.IM, before.IFF1, before.I}, []any{after.IM, after.IFF1, after.I},
		"%s: the interrupts' mode, state and I", what)
	require.Equal(t, []uint16{before.AF2, before.BC2, before.DE2, before.HL2},
		[]uint16{after.AF2, after.BC2, after.DE2, after.HL2}, "%s: AF', BC', DE', HL'", what)
}

// changed are the RAM's bytes that differ from before outside the ranges allowed (address and length, as the CPU sees
// them now) and the stack.
func (m *Machine) changed(t testing.TB, what string, before *[8][0x4000]byte, allowed ...[2]int) {
	t.Helper()
	allowed = append(allowed, [2]int{stackAt - 2 - StackRoom, StackRoom + 2})
	now := m.RAM
	for _, r := range allowed {
		for a := r[0]; a < r[0]+r[1]; a++ {
			page := [4]int{0, 5, 2, m.Page}[uint16(a)>>14]
			now[page][a&0x3FFF] = before[page][a&0x3FFF]
		}
	}
	for page := range now {
		if bytes.Equal(now[page][:], before[page][:]) {
			continue
		}
		for i := range now[page] {
			require.Equal(t, before[page][i], now[page][i], "%s: memory not the call's own changed, page %d, #%04X", what,
				page, i)
		}
	}
}

// Install runs the installer of file and puts the resident at p, as QC does: the file at FileAt, DE the machine's tag,
// IX the TR-DOS gateway; then the resident copied and its words adjusted. Out: the resident, nil refused; the T-states
// the installer took. It checks what the installer must keep: all but its load area.
func Install(t testing.TB, m *Machine, file []byte, p Place) (*Driver, uint64) {
	t.Helper()
	m.Load(FileAt, file)
	tag := append([]byte(p.Machine), "   "...)[:3]
	m.Load(tagAt, tag)
	regs := m.registers()
	regs.DE, regs.IX = tagAt, gateAt
	if p.NoTrdos {
		regs.IX = 0
	}
	before, page, start := m.RAM, m.Page, m.ticks
	after, err := m.Call(FileAt+FileHeader, regs, CallLimit)
	require.NoError(t, err, "the installer")
	took := m.ticks - start
	m.keep(t, "the installer", regs, after, page)
	m.changed(t, "the installer", &before, [2]int{FileAt, FileMost})
	if after.AF&1 != 0 {
		return nil, took
	}
	d := &Driver{Machine: m, file: m.Bytes(FileAt, len(file)), t: t}
	// Nothing of the file stays in the memory, and another page comes to its place.
	m.Load(FileAt, bytes.Repeat([]byte{0xC7}, FileMost))
	m.Page = 3
	if !d.Place(p.At, int(p.Room)) {
		return nil, took
	}
	return d, took
}

// Place puts the resident into the memory at at, as the installer left it, unless it is larger than room: QC may do it
// again between any two calls, at another address. What was there before is filled with other bytes.
func (d *Driver) Place(at uint16, room int) bool {
	resident := Placed(d.file, at)
	if len(resident) > room {
		return false
	}
	if d.At != 0 {
		d.Load(d.At, bytes.Repeat([]byte{0xC7}, d.Room))
	}
	d.Load(at, resident)
	d.At, d.Room = at, len(resident)
	return true
}

// Row reads the resident's storage row.
func (d *Driver) Row() Row {
	b := d.Bytes(d.At+Entries, RowLength)
	return Row{Tag: string(b[:3]), Name: string(b[3:9])}
}

// Result is an entry's answer.
type Result struct {
	Failed bool // CF
	Error  byte // A, an Err*
	Token  byte // C, the device's byte of Start
	Took   uint64
}

// Entry calls one of the six entries with regs' AF, BC, DE and HL and checks what each keeps: IX, IY, SP, the second
// set of registers, the interrupts, the page at #C000, and all the memory but the resident's room and the 512 bytes at
// HL that Start and Read fill.
func (d *Driver) Entry(entry int, regs z80.State) Result {
	d.t.Helper()
	name := [...]string{"Init", "Shutdown", "Start", "Use", "Read", "Write"}[entry/3]
	all := d.registers()
	all.AF, all.BC, all.DE, all.HL = regs.AF, regs.BC, regs.DE, regs.HL
	allowed := [][2]int{{int(d.At), d.Room}}
	if entry == Start || entry == Read {
		allowed = append(allowed, [2]int{int(regs.HL), BlockSize})
	}
	before, page, start := d.RAM, d.Page, d.ticks
	after, err := d.Call(d.At+uint16(entry), all, CallLimit)
	require.NoError(d.t, err, name)
	d.keep(d.t, name, all, after, page)
	require.Equal(d.t, all.IX, after.IX, "%s: IX", name)
	d.changed(d.t, name, &before, allowed...)
	if entry == Use {
		require.Equal(d.t, []uint16{all.BC, all.DE, all.HL}, []uint16{after.BC, after.DE, after.HL}, "Use: BC, DE, HL")
	}
	r := Result{Failed: after.AF&1 != 0, Error: byte(after.AF >> 8), Token: byte(after.BC), Took: d.ticks - start}
	if r.Failed && entry >= Start && entry != Use {
		require.Contains(d.t, []byte{ErrMedia, ErrNoDisk, ErrCard, ErrProtected}, r.Error, "%s: A, the error", name)
	}
	return r
}

// Begin is Start of the driver's first device, scratch its buffer, and Use of what Start gave.
func (d *Driver) Begin(scratch uint16) Result {
	d.t.Helper()
	r := d.Entry(Start, z80.State{HL: scratch})
	if !r.Failed {
		d.Token = r.Token
		d.Entry(Use, z80.State{BC: uint16(d.Token)})
	}
	return r
}

// Quit is Shutdown, within its time.
func (d *Driver) Quit() {
	d.t.Helper()
	r := d.Entry(Shutdown, z80.State{AF: 0xA5A5, BC: 0xA5A5, DE: 0xA5A5, HL: 0xA5A5})
	require.LessOrEqual(d.t, r.Took, uint64(ShutdownLimit), "Shutdown: T-states")
}

// ReadBlock is Read of block n to the memory at to.
func (d *Driver) ReadBlock(n uint32, to uint16) Result {
	d.t.Helper()
	return d.Entry(Read, z80.State{BC: uint16(n >> 16), DE: uint16(n), HL: to})
}

// WriteBlock is Write of block n from the memory at from.
func (d *Driver) WriteBlock(n uint32, from uint16) Result {
	d.t.Helper()
	return d.Entry(Write, z80.State{BC: uint16(n >> 16), DE: uint16(n), HL: from})
}
