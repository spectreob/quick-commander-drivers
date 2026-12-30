// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"fmt"

	"github.com/mtrisic/gozilog/z80"
)

// Device is a device's model on the ports: In the byte of a port of its own, Out a byte written there; false is a port
// of another device.
type Device interface {
	In(port uint16) (byte, bool)
	Out(port uint16, value byte) bool
}

// Host is what a device's model sees of its machine: the time in T-states and whether the TR-DOS ROM is in (some boards
// answer only then).
type Host interface {
	Now() uint64
	InTrdos() bool
}

// The stand's places in the main memory, all below the driver.
const (
	gateAt   = 0x5B00 // the way into the TR-DOS ROM
	returnAt = 0x5B10 // the return address of a call
	tagAt    = 0x5D00 // the machine's tag
	stackAt  = 0x5FE0
)

// Machine is a Spectrum 128 for a driver: its memory, page 5 at #4000, 2 at #8000, any at #C000 (#7FFD), the TR-DOS ROM
// that comes in at #3Dxx and goes out at #4000 and up, and a device. TR-DOS holds just the pieces a driver may reach
// through the gateway, at the places of versions 5.03 to 6.11.
type Machine struct {
	RAM        [8][0x4000]byte
	Page       int    // the page at #C000
	Trdos      []byte // the TR-DOS ROM; nil: a machine with none
	Device     Device // nil: no device
	Interrupts bool   // whether they are on when a call begins

	ticks      uint64
	inDos      bool
	cpu        *z80.CPU
	writeCheck func(uint16)
}

// NewMachine is a machine with TR-DOS and random-looking memory.
func NewMachine() *Machine {
	m := &Machine{Trdos: trdosROM(), Page: 1}
	for p := range m.RAM {
		for i := range m.RAM[p] {
			m.RAM[p][i] = byte(i*31 + i>>7 + p*53)
		}
	}
	m.cpu = z80.New(bus{m})
	m.Load(gateAt, []byte{0xE5, 0xC3, 0x2F, 0x3D}) // PUSH HL: JP #3D2F
	return m
}

func trdosROM() []byte {
	rom := make([]byte, 0x4000)
	for at, code := range map[int][]byte{
		0x1D79: {0xE1, 0xC9},                         // POP HL: RET
		0x28EF: {0xED, 0xB0, 0xC9},                   // LDIR: RET
		0x2A53: {0xED, 0x79, 0xC9},                   // OUT (C),A: RET
		0x3D2F: {0x00, 0xC9},                         // NOP: RET, the way to any other piece
		0x3FF0: {0xED, 0x79, 0xC9, 0xED, 0x78, 0xC9}, // OUT (C),A: RET: IN A,(C): RET
	} {
		copy(rom[at:], code)
	}
	return rom
}

func (m *Machine) Now() uint64   { return m.ticks }
func (m *Machine) InTrdos() bool { return m.inDos }

func (m *Machine) ram(addr uint16) *byte {
	page := [4]int{0, 5, 2, m.Page}[addr>>14]
	return &m.RAM[page][addr&0x3FFF]
}

// Peek is the byte at addr as the CPU sees it.
func (m *Machine) Peek(addr uint16) byte {
	if addr >= 0x4000 {
		return *m.ram(addr)
	}
	if m.inDos {
		return m.Trdos[addr]
	}
	return 0xFF
}

// Load puts data in RAM at addr on.
func (m *Machine) Load(addr uint16, data []byte) {
	for i, v := range data {
		*m.ram(addr + uint16(i)) = v
	}
}

// Bytes is n bytes from addr on.
func (m *Machine) Bytes(addr uint16, n int) []byte {
	data := make([]byte, n)
	for i := range data {
		data[i] = m.Peek(addr + uint16(i))
	}
	return data
}

// Call runs the routine at pc from the CPU's state regs, till it returns. Its end past limit T-states is an error, and
// so are a HALT and code run in the BASIC ROM: the machine would hang or restart.
func (m *Machine) Call(pc uint16, regs z80.State, limit uint64) (z80.State, error) {
	regs.PC = pc
	regs.SP -= 2
	m.Load(regs.SP, []byte{returnAt & 0xFF, returnAt >> 8})
	m.cpu.SetState(regs)
	m.inDos = false
	start := m.ticks
	for {
		s := m.cpu.State()
		switch {
		case s.PC == returnAt:
			return s, nil
		case s.Halted:
			return s, fmt.Errorf("HALT at #%04X", s.PC-1)
		case s.PC >= 0x4000:
			m.inDos = false
		case s.PC>>8 == 0x3D && m.Trdos != nil:
			m.inDos = true
		case !m.inDos:
			return s, fmt.Errorf("the code went into the BASIC ROM, #%04X", s.PC)
		}
		m.ticks += uint64(m.cpu.Step())
		if m.ticks-start > limit {
			return s, fmt.Errorf("no return in %d T-states, PC = #%04X", limit, s.PC)
		}
	}
}

type bus struct{ m *Machine }

func (b bus) MemRead(addr uint16) byte { return b.m.Peek(addr) }

func (b bus) MemWrite(addr uint16, value byte) {
	if b.m.writeCheck != nil {
		b.m.writeCheck(addr)
	}
	if addr >= 0x4000 {
		*b.m.ram(addr) = value
	}
}

func (b bus) IORead(port uint16) byte {
	if b.m.Device != nil {
		if value, ours := b.m.Device.In(port); ours {
			return value
		}
	}
	return 0xFF
}

func (b bus) IOWrite(port uint16, value byte) {
	if b.m.Device != nil && b.m.Device.Out(port, value) {
		return
	}
	if port&0x8002 == 0 { // #7FFD
		b.m.Page = int(value & 7)
	}
}
