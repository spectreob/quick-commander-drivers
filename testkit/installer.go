// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"testing"

	"github.com/mtrisic/gozilog/z80"
	"github.com/stretchr/testify/require"
)

// InstallerCase supplies the machine and optionally a device for one installer's call.
type InstallerCase struct {
	Name, Machine string
	NoTrdos       bool
	Device        func(Host) Device
}

// TaggedCase expects a three-byte Tag, including padding, and whether a resident is offered.
// An empty Tag expects refusal. Key is the row of a device that is off in the list of drives, 0: no row.
type TaggedCase struct {
	InstallerCase
	Tag     string
	Storage bool
	Key     byte
}

// OnceCase expects refusal or a successful answer, optionally asking QC to rediscover the RAM disk.
type OnceCase struct {
	InstallerCase
	CMOS                byte
	Refused, Rediscover bool
}

// CheckTagged checks a tagged installer, its returned tag and the header fields of any supplied resident.
func CheckTagged(t *testing.T, file []byte, cases ...TaggedCase) {
	t.Helper()
	checkHeader(t, file, TaggedKind)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			c.run(t, file, TaggedKind, c.Tag == "", func(m *Machine, after z80.State) {
				require.True(t, after.HL >= FileAt && int(after.HL)+3 <= FileAt+len(file), "tag is in the file")
				tag := string(m.Bytes(after.HL, 3))
				require.Regexp(t, `^[A-Za-z0-9]{1,3} *$`, tag)
				require.Equal(t, c.Tag, tag)
				want := byte(0)
				if c.Storage {
					want = 1
				}
				require.Equal(t, want, byte(after.AF>>8), "A: offer a storage")
				row := uint16(NoRow)<<8 | NoRow
				if c.Key != 0 {
					row = uint16(c.Key)<<8 | OffNumber
				}
				require.Equal(t, row, after.BC, "BC: the row in the list of drives")
				if c.Storage {
					installed := m.Bytes(FileAt, len(file))
					checkHeader(t, installed, TaggedKind)
					from, _ := Resident(installed)
					require.NotZero(t, from, "a resident was offered")
				}
			})
		})
	}
}

// CheckOnce checks a one-shot installer. Test writes to dedicated RAM banks in a model of those banks.
func CheckOnce(t *testing.T, file []byte, cases ...OnceCase) {
	t.Helper()
	checkHeader(t, file, OnceKind)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			c.run(t, file, c.CMOS, c.Refused, func(_ *Machine, after z80.State) {
				want := byte(0)
				if c.Rediscover {
					want = 1
				}
				require.Equal(t, want, byte(after.AF>>8), "A: rediscover the RAM disk")
			})
		})
	}
}

func (c InstallerCase) run(t *testing.T, file []byte, a byte, refused bool, accepted func(*Machine, z80.State)) {
	t.Helper()
	limit := uint64(CallLimit)
	if refused {
		limit = AbsentLimit
	}
	for _, interrupts := range []bool{false, true} {
		m := NewMachine()
		m.Interrupts = interrupts
		if c.Device != nil {
			m.Device = c.Device(m)
		}
		m.Load(FileAt, file)
		m.Load(tagAt, append([]byte(c.Machine), "   "...)[:3])
		regs := m.registers()
		regs.AF, regs.DE, regs.IX = uint16(a)<<8, tagAt, gateAt
		if interrupts {
			regs.IM = 2
		}
		if c.NoTrdos {
			regs.IX = 0
		}
		page := m.Page
		m.writeCheck = func(addr uint16) {
			inStack := addr >= stackAt-2-StackRoom && addr < stackAt
			inFile := addr >= FileAt && int(addr) < FileAt+len(file) && m.Page == page
			require.True(t, inStack || inFile, "write outside the file and stack at #%04X", addr)
		}
		after, err := m.Call(FileAt+FileHeader, regs, limit)
		require.NoError(t, err, "the installer")
		m.keep(t, "the installer", regs, after, page)
		require.Equal(t, regs.IFF2, after.IFF2, "IFF2")
		require.Equal(t, refused, after.AF&1 != 0, "carry")
		if !refused {
			accepted(m, after)
		}
	}
}
