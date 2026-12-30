// SPDX-License-Identifier: MIT (see LICENSE)

package ets

import (
	"testing"

	"qc/drivers/testkit"
)

func TestMachine(t *testing.T) {
	code := testkit.File(t, "ETS")
	for _, c := range []struct {
		name        string
		cmos, cache byte
	}{
		{"no clock", 0xFF, 4},
		{"cache off", 0, 0},
		{"cache on", 1, 4},
	} {
		apply := func(start byte) [4][]testkit.PortAccess {
			return [4][]testkit.PortAccess{
				{{Port: 0x20AF, Value: c.cache | start}},
				{{Port: 0x20AF, Value: c.cache | 2}},
				{{Port: 0x20AF, Value: c.cache | start}, {Port: 0x05AF}, {Port: 0x04AF}, {Port: 0x03AF}, {Port: 0x02AF},
					{Port: 0x01AF}, {Port: 0x00AF}, {Port: 0x01AF, Value: 5}}, // the offsets, VConfig, VPage
				{{Port: 0x20AF, Value: c.cache}},
			}
		}
		t.Run(c.name, func(t *testing.T) {
			testkit.CheckMachine(t, code, testkit.MachineCase{
				Tag: "ETS", Speed: 1, Highest: 2, ResidentBytes: 27, AtHighest: true,
				Device: func() testkit.Device { return testkit.Inputs{0xBFF7: c.cmos} },
				Setup: []testkit.PortAccess{
					{Port: 0xEFF7, Value: 0x90}, {Port: 0xDFF7, Value: 0xB3},
					{Port: 0xBFF7, Value: c.cmos, Read: true}, {Port: 0xEFF7, Value: 0x10},
				},
				Apply: apply(1), ApplyHighest: apply(2),
			}, testkit.MachineCase{ // SysConfig is never written
				Tag: "ETS", Speed: 1, Highest: 2, ResidentBytes: 19, AtHighest: true, TurboOff: true,
				Device: func() testkit.Device { return testkit.Inputs{0xBFF7: c.cmos} },
				Apply:  [4][]testkit.PortAccess{2: apply(1)[2][1:]},
			})
		})
	}
}
