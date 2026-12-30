// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// PortAccess records one read or write, including whether the TR-DOS ROM was mapped.
type PortAccess struct {
	Port  uint16
	Value byte
	Read  bool
	Trdos bool
}

// MachineCase describes one working configuration of a machine driver.
type MachineCase struct {
	Tag                   string
	Speed, Highest, Mode  byte
	ResidentBytes         int
	NeedsTrdos, NeedsMode bool
	AtHighest             bool // installed at the highest speed too: its entry has the video mode to take off
	TurboOff              bool // installed with the speed not to be changed (no MaySwitch)
	Refused               bool // never installed: the driver has nothing but the speed
	VideoShadow           bool
	Device                func() Device
	WithoutGateway        bool
	Setup                 []PortAccess
	Apply                 [4][]PortAccess // A = 0 to 3; mode 2 left out: as A = 0
	ApplyHighest          [4][]PortAccess // installed at the highest speed (AtHighest); left out: as Apply
}

// Inputs answers reads from the listed ports.
type Inputs map[uint16]byte

func (p Inputs) In(port uint16) (byte, bool) {
	value, ok := p[port]
	return value, ok
}

func (Inputs) Out(uint16, byte) bool { return false }

type portTrace struct {
	host   Host
	device Device
	ops    []PortAccess
}

func (p *portTrace) In(port uint16) (byte, bool) {
	value := byte(0xFF)
	if p.device != nil {
		if v, ok := p.device.In(port); ok {
			value = v
		}
	}
	p.ops = append(p.ops, PortAccess{Port: port, Value: value, Read: true, Trdos: p.host.InTrdos()})
	return value, true
}

func (p *portTrace) Out(port uint16, value byte) bool {
	p.ops = append(p.ops, PortAccess{Port: port, Value: value, Trdos: p.host.InTrdos()})
	return p.device != nil && p.device.Out(port, value)
}

// CheckMachine checks the machine installer's header, refusals and resident entry at two addresses.
// Apply supplies its expected port accesses for A = 0 to 3, ApplyHighest after an installation at the highest speed.
func CheckMachine(t *testing.T, file []byte, cases ...MachineCase) {
	t.Helper()
	checkHeader(t, file, MachineKind)
	for _, c := range cases {
		t.Run(c.Tag, func(t *testing.T) {
			type attempt struct {
				name          string
				tag           string
				speed, mode   byte
				room          int
				noGateway     bool
				refuse, quiet bool
			}
			good := attempt{tag: c.Tag, speed: c.Speed, mode: c.Mode, room: MachineRoom, noGateway: c.WithoutGateway}
			foreign, high, small := good, good, good
			foreign.name, foreign.tag, foreign.refuse, foreign.quiet = "foreign", "???", true, true
			high.name, high.speed, high.refuse = "highest", c.Highest, !c.AtHighest
			small.name, small.room, small.refuse = "short room", c.ResidentBytes-1, true
			if c.Refused {
				good.refuse, high.refuse = true, true
			}
			attempts := []attempt{good, foreign, high, small}
			if c.NeedsTrdos {
				missing := good
				missing.name, missing.noGateway, missing.refuse = "no gateway", true, true
				attempts = append(attempts, missing)
			}
			if c.NeedsMode {
				missing := good
				missing.name, missing.mode, missing.refuse = "no saved mode", 0, true
				attempts = append(attempts, missing)
			}
			for _, a := range attempts {
				for _, at := range []uint16{0x7F69, 0x8001} {
					m := NewMachine()
					m.Interrupts = at == 0x8001
					ports := &portTrace{host: m}
					if c.Device != nil {
						ports.device = c.Device()
					}
					m.Device = ports
					m.Load(FileAt, file)
					m.Load(tagAt, append([]byte(a.tag), "   "...)[:3])
					if c.VideoShadow {
						m.Load(at+uint16(a.room), []byte{0x10})
					}
					regs := m.registers()
					if m.Interrupts {
						regs.IM = 2
					}
					if !c.TurboOff {
						a.mode |= MaySwitch
					}
					regs.AF, regs.BC = uint16(a.mode)<<8, uint16(a.speed)<<8|uint16(a.room)
					regs.HL, regs.DE, regs.IX = at, tagAt, gateAt
					if a.noGateway {
						regs.IX = 0
					}
					before, page := m.RAM, m.Page
					after, err := m.Call(FileAt+FileHeader, regs, AbsentLimit)
					require.NoError(t, err, a.name)
					m.keep(t, a.name, regs, after, page)
					require.Equal(t, regs.IFF2, after.IFF2, a.name)
					require.Equal(t, a.refuse, after.AF&1 != 0, a.name)
					own := [2]int{FileAt, len(file)}
					if a.refuse {
						m.changed(t, a.name, &before, own)
						if a.quiet {
							require.Empty(t, ports.ops, a.name)
						}
						continue
					}
					m.changed(t, "install", &before, own, [2]int{int(at), c.ResidentBytes})
					if c.Setup != nil {
						require.Equal(t, c.Setup, ports.ops, "setup")
					}
					m.Page = 3
					allowed := [][2]int{}
					if c.VideoShadow {
						allowed = append(allowed, [2]int{int(at) + a.room, 1})
					}
					calls := c.Apply
					if a.speed == c.Highest && (c.ApplyHighest[0] != nil || c.ApplyHighest[2] != nil) {
						calls = c.ApplyHighest
					}
					for _, value := range []int{1, TurboExact, 0, 2} {
						want := calls[value]
						if value == 2 && want == nil && !c.TurboOff {
							want = calls[0]
						}
						ports.ops = nil
						regs := m.registers()
						if m.Interrupts {
							regs.IM = 2
						}
						regs.AF = uint16(value) << 8
						before, page := m.RAM, m.Page
						after, err := m.Call(at, regs, AbsentLimit)
						require.NoError(t, err)
						m.keep(t, "apply", regs, after, page)
						require.Equal(t, regs.IFF2, after.IFF2)
						require.Equal(t, regs.IX, after.IX)
						require.Equal(t, regs.DE, after.DE)
						m.changed(t, "apply", &before, allowed...)
						require.Equal(t, want, ports.ops, "apply with A = %d", value)
					}
				}
			}
		})
	}
}
