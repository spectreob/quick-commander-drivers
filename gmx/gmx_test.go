// SPDX-License-Identifier: MIT (see LICENSE)

package gmx

import (
	"testing"

	"qc/drivers/testkit"
)

type graphics struct{ testkit.Inputs }

func (graphics) Out(port uint16, _ byte) bool { return port == 0x7EFD }

func TestMachine(t *testing.T) {
	// The start's turbo is D7 of the saved mode. The graphics are on (D3).
	for _, start := range []byte{0x40, 0xC0} {
		testkit.CheckMachine(t, testkit.File(t, "GMX"), testkit.MachineCase{
			Tag: "GMX", Speed: start >> 7, Highest: 1, Mode: start | 1, ResidentBytes: 27, NeedsMode: true, AtHighest: true,
			Device: func() testkit.Device { return graphics{testkit.Inputs{0x7EFD: 0x48}} },
			Apply: [4][]testkit.PortAccess{
				{{Port: 0x7EFD, Value: 0x48, Read: true}, {Port: 0x7EFD, Value: start | 8}},
				{{Port: 0x7EFD, Value: 0x48, Read: true}, {Port: 0x7EFD, Value: 0xC8}},
				{{Port: 0x7EFD, Value: start}},
				{{Port: 0x7EFD, Value: 0x48, Read: true}, {Port: 0x7EFD, Value: 0x48}},
			},
		}, testkit.MachineCase{ // each A but 2 leaves the start's speed
			Tag: "GMX", Speed: start >> 7, Highest: 1, Mode: start | 1, ResidentBytes: 27, NeedsMode: true, AtHighest: true,
			TurboOff: true,
			Device:   func() testkit.Device { return graphics{testkit.Inputs{0x7EFD: 0x48}} },
			Apply: [4][]testkit.PortAccess{
				{{Port: 0x7EFD, Value: 0x48, Read: true}, {Port: 0x7EFD, Value: start | 8}},
				{{Port: 0x7EFD, Value: 0x48, Read: true}, {Port: 0x7EFD, Value: start | 8}},
				{{Port: 0x7EFD, Value: start}},
				{{Port: 0x7EFD, Value: 0x48, Read: true}, {Port: 0x7EFD, Value: start | 8}},
			},
		})
	}
}
