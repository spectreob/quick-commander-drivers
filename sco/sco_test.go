// SPDX-License-Identifier: MIT (see LICENSE)

package sco

import (
	"testing"

	"qc/drivers/testkit"
)

func TestMachine(t *testing.T) {
	testkit.CheckMachine(t, testkit.File(t, "SCO"), testkit.MachineCase{
		Tag: "SCO", Highest: 1, ResidentBytes: 19, AtHighest: true,
		Apply: [4][]testkit.PortAccess{
			{{Port: 0x1FFD, Value: 0xFF, Read: true}},
			{{Port: 0x7FFD, Value: 0xFF, Read: true}},
			nil,
			{{Port: 0x1FFD, Value: 0xFF, Read: true}},
		},
		ApplyHighest: [4][]testkit.PortAccess{
			{{Port: 0x7FFD, Value: 0xFF, Read: true}},
			{{Port: 0x7FFD, Value: 0xFF, Read: true}},
			nil,
			{{Port: 0x1FFD, Value: 0xFF, Read: true}},
		},
	}, testkit.MachineCase{Tag: "SCO", Highest: 1, ResidentBytes: 19, TurboOff: true, Refused: true})
}
