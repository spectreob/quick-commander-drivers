// SPDX-License-Identifier: MIT (see LICENSE)

package atm

import (
	"testing"

	"qc/drivers/testkit"
)

type baseConf struct{ latch, port byte }

func (b *baseConf) In(port uint16) (byte, bool) {
	return b.latch, byte(port) == b.port && (port>>8 == 0x8B || port>>8 == 0x0B)
}

func (b *baseConf) Out(port uint16, value byte) bool {
	if port == 0xEFF7 {
		b.latch = value
		return true
	}
	return false
}

func TestMachine(t *testing.T) {
	code := testkit.File(t, "ATM")
	const port = 0xFF77
	set := func(values ...byte) (apply [4][]testkit.PortAccess) {
		for i, v := range values {
			apply[i] = []testkit.PortAccess{{Port: port, Value: v, Trdos: true}}
		}
		return apply
	}
	// The host's shadow is #10 at first; A = 2 leaves the Spectrum's mode in it.
	testkit.CheckMachine(t, code, testkit.MachineCase{
		Tag: "ATM", Highest: 1, ResidentBytes: 27, NeedsTrdos: true, VideoShadow: true, AtHighest: true,
		Apply: set(0x10, 0x18, 0xA3, 0x10), ApplyHighest: set(0x18, 0x18, 0xAB, 0x10),
	})
	testkit.CheckMachine(t, code, testkit.MachineCase{
		Tag: "EBC", Highest: 2, ResidentBytes: 27, VideoShadow: true, AtHighest: true,
		Device: func() testkit.Device { return &baseConf{latch: 0x14, port: 0xBD} },
		Apply:  set(0x10, 0x18, 0xA3, 0x10), ApplyHighest: set(0x18, 0x18, 0xAB, 0x10),
	})
	// The speed not to be changed: the Spectrum's mode alone, with the start's turbo.
	spectrum := func(value byte) [4][]testkit.PortAccess { return [4][]testkit.PortAccess{2: set(0, 0, value)[2]} }
	testkit.CheckMachine(t, code, testkit.MachineCase{
		Tag: "ATM", Highest: 1, ResidentBytes: 27, NeedsTrdos: true, VideoShadow: true, AtHighest: true, TurboOff: true,
		Apply: spectrum(0xA3), ApplyHighest: spectrum(0xAB),
	})
	for _, latch := range []byte{0x14, 0x44} {
		testkit.CheckMachine(t, code, testkit.MachineCase{
			Tag: "EBC", Speed: 1, Highest: 2, ResidentBytes: 27, VideoShadow: true, AtHighest: true, TurboOff: true,
			Device: func() testkit.Device { return &baseConf{latch: latch, port: 0xBD} },
			Apply:  spectrum(0xA3), ApplyHighest: spectrum(0xAB),
		})
	}
	testkit.CheckMachine(t, code, testkit.MachineCase{
		Tag: "EBC", Highest: 2, ResidentBytes: 26, WithoutGateway: true, TurboOff: true, Refused: true,
		Device: func() testkit.Device { return &baseConf{latch: 0x54, port: 0xBD} },
	})
	latch := func(before, after byte) []testkit.PortAccess {
		return []testkit.PortAccess{{Port: 0x0BBD, Value: before, Read: true}, {Port: 0xEFF7, Value: after}}
	}
	for i, start := range []byte{0x10, 0x18} {
		calls := set(start, 0x18, 0xA3|start&8, 0x10)
		for mode, values := range [4][2]byte{{0x54, 0x44}, {0x44, 0x44}, {0x44, 0x44}, {0x44, 0x54}} {
			calls[mode] = append(latch(values[0], values[1]), calls[mode]...)
		}
		testkit.CheckMachine(t, code, testkit.MachineCase{
			Tag: "EBC", Speed: byte(i + 1), Highest: byte(i + 1), ResidentBytes: 46,
			VideoShadow: true, AtHighest: true, Device: func() testkit.Device { return &baseConf{latch: 0x44, port: 0xBD} },
			Apply: calls,
		})
	}
	for speed, startupLatch := range []byte{0x54, 0x44} {
		testkit.CheckMachine(t, code, testkit.MachineCase{
			Tag: "EBC", Speed: byte(speed), Highest: 2, ResidentBytes: 26, WithoutGateway: true,
			Device: func() testkit.Device { return &baseConf{latch: startupLatch, port: 0xBD} },
			Apply: [4][]testkit.PortAccess{
				latch(0x54, startupLatch), latch(startupLatch, 0x44), latch(startupLatch, startupLatch), latch(0x44, 0x54),
			},
		})
	}
}

// Older BaseConf firmware exposes the clock latch at #xxBE.
func TestBaseConfOldLatch(t *testing.T) {
	t.Parallel()
	latch := func(before, after byte) []testkit.PortAccess {
		return []testkit.PortAccess{{Port: 0x0BBE, Value: before, Read: true}, {Port: 0xEFF7, Value: after}}
	}
	testkit.CheckMachine(t, testkit.File(t, "ATM"), testkit.MachineCase{
		Tag: "EBC", Highest: 2, ResidentBytes: 26, WithoutGateway: true,
		Device: func() testkit.Device { return &baseConf{latch: 0x54, port: 0xBE} },
		Setup: []testkit.PortAccess{
			{Port: 0x8BBD, Value: 0xFF, Read: true},
			{Port: 0x0BBE, Value: 0x54, Read: true},
		},
		Apply: [4][]testkit.PortAccess{
			latch(0x54, 0x54), latch(0x54, 0x44), latch(0x54, 0x54), latch(0x44, 0x54),
		},
	})
}
