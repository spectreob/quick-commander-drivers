// SPDX-License-Identifier: MIT (see LICENSE)

package nemo

import (
	"testing"

	"github.com/stretchr/testify/require"
	"qc/drivers/testkit"
)

const buffer = 0x9000

var row = testkit.Row{
	Tag: "HDD",
}

// The two boards, each with its driver. What they share (ata.inc) is checked on both here.
type board struct {
	name, file string
	smuc       bool
}

var (
	nemoBoard = board{"Nemo", "NEMO", false}
	smucBoard = board{"SMUC", "SMUC", true}
	boards    = []board{nemoBoard, smucBoard}
)

// disk is an empty disk with sectors at the numbers' every byte.
func disk() *testkit.ATADisk {
	d := &testkit.ATADisk{Image: make([]byte, 257*testkit.BlockSize), Far: map[uint32][]byte{}}
	for _, n := range []uint32{0x123456, 0x0FFFFFFF} {
		d.Far[n] = make([]byte, testkit.BlockSize)
	}
	return d
}

func TestStorage(t *testing.T) {
	fault := func(name string, entry int, err byte, set func(*testkit.ATADisk)) testkit.Fault {
		return testkit.Fault{Name: name, Entry: entry, Error: err,
			Make: func(m testkit.Medium) { set(m.(*testkit.ATA).Disk[0]) }}
	}
	for _, b := range boards {
		t.Run(b.name, func(t *testing.T) {
			t.Parallel()
			row := row
			row.Name = b.name + "  "
			testkit.CheckStorage(t, testkit.Storage{
				File: testkit.File(t, b.file),
				Row:  row,
				Plug: func(t testing.TB, host testkit.Host) testkit.Medium {
					return testkit.NewATA(t, host, b.smuc, disk())
				},
				Empty:  func(m testkit.Medium) { m.(*testkit.ATA).Disk[0] = nil },
				Blocks: []uint32{0, 1, 255, 256, 0x123456, 0x0FFFFFFF},
				Past:   []uint32{257, 0x0FFFFFFE, 0x10000000, 0xFFFFFFFF},
				Faults: []testkit.Fault{
					fault("no LBA", testkit.Start, testkit.ErrMedia, func(d *testkit.ATADisk) { d.NoLBA = true }),
					fault("4096-byte sectors", testkit.Start, testkit.ErrMedia,
						func(d *testkit.ATADisk) { d.LargeSector = true }),
					fault("no IDENTIFY", testkit.Start, testkit.ErrCard,
						func(d *testkit.ATADisk) { d.FailCommand = testkit.ATAIdentify }),
					fault("a bad sector", testkit.Read, testkit.ErrCard,
						func(d *testkit.ATADisk) { d.FailCommand = testkit.ATARead }),
					fault("a refused write", testkit.Write, testkit.ErrCard,
						func(d *testkit.ATADisk) { d.FailCommand = testkit.ATAWrite }),
					fault("a failed write", testkit.Write, testkit.ErrCard,
						func(d *testkit.ATADisk) { d.FailWriteEnd = true }),
				},
			})
		})
	}
}

// install puts b's driver on a machine with the board.
func install(t *testing.T, b board, set func(*testkit.Machine, *testkit.ATA)) (*testkit.Driver, *testkit.ATA) {
	t.Helper()
	m := testkit.NewMachine()
	ata := testkit.NewATA(t, m, b.smuc, disk())
	m.Device = ata
	set(m, ata)
	d, _ := testkit.Install(t, m, testkit.File(t, b.file), testkit.Place{At: 0x7F6C, Room: 900})
	return d, ata
}

// Installation reads the disk without writing to it and leaves it ready for Start.
func TestInstallerPorts(t *testing.T) {
	for _, b := range boards {
		d, ata := install(t, b, func(*testkit.Machine, *testkit.ATA) {})
		require.NotNil(t, d, b.name)
		require.Len(t, ata.Commands, 2)
		require.EqualValues(t, testkit.ATAIdentify, ata.Commands[0].Command)
		require.Zero(t, ata.Commands[0].Unit)
		require.Equal(t, testkit.ATACommand{Command: testkit.ATARead}, ata.Commands[1])
		require.False(t, d.Begin(buffer).Failed, b.name)
	}
	d, ata := install(t, smucBoard, func(m *testkit.Machine, _ *testkit.ATA) { clear(m.Trdos[0x3FF0:0x3FF6]) })
	require.Nil(t, d)
	require.Zero(t, ata.Accesses)
}

// With no board the ULA answers on NemoIDE's even ports: no row of keys is selected there, the tape's input is bit 6. A
// row held somehow, #FD, is no disk either.
func TestInstallerWithoutNemo(t *testing.T) {
	for _, value := range []byte{0xBF, 0xFD, 0xFF} {
		m := testkit.NewMachine()
		ula := &ulaPorts{input: value}
		m.Device = ula
		file := testkit.File(t, "NEMO")
		before := m.Now()
		d, _ := testkit.Install(t, m, file, testkit.Place{At: 0x7F6C, Room: 900})
		require.Nil(t, d, "ULA input #%02X", value)
		require.Less(t, m.Now()-before, uint64(testkit.Second/10))
		require.NotEmpty(t, ula.output)
		require.Zero(t, ula.output[len(ula.output)-1], "the installer restores the border and speaker")
		if value != 0xFD {
			require.Equal(t, []byte{0xE0, 0, 0xF0, 0}, ula.output, "nothing but the select of the two units")
		}
	}
}

type ulaPorts struct {
	input  byte
	output []byte
}

func (u *ulaPorts) In(port uint16) (byte, bool) { return u.input, port&1 == 0 }

func (u *ulaPorts) Out(port uint16, value byte) bool {
	if port&1 != 0 {
		return false
	}
	u.output = append(u.output, value)
	return true
}

// SMUC's version port tells the board: D7:D5 the version, 0 to 2, D3 one more low bit; no bit at all is no board.
func TestSmucVersion(t *testing.T) {
	for version := range 256 {
		d, _ := install(t, smucBoard, func(_ *testkit.Machine, a *testkit.ATA) { a.Version = byte(version) })
		require.Equal(t, version&0xE8 == 0x40 || version&0xC0 == 0 && version&0x28 != 0, d != nil, "#%02X", version)
	}
}

// A slave alone is found and used.
func TestSlaveAlone(t *testing.T) {
	for _, b := range boards {
		d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[0], a.Disk[1] = nil, a.Disk[0] })
		require.NotNil(t, d, b.name)
		require.False(t, d.Begin(buffer).Failed, b.name)
		copy(ata.Block(1), "On the slave")
		require.False(t, d.ReadBlock(1, buffer).Failed, b.name)
		require.Equal(t, "On the slave", string(d.Bytes(buffer, 12)))
		require.Equal(t, testkit.ATACommand{Command: testkit.ATARead, Unit: 1, LBA: 1}, ata.Commands[len(ata.Commands)-1], b.name)
	}
}

// A slave alone may answer for the absent master, with an error to its commands or with no answer at all: the slave is
// the disk found, and it works.
func TestSlaveForMaster(t *testing.T) {
	for _, b := range boards {
		for _, ignored := range []bool{false, true} {
			for _, status := range []byte{0x50, 0x52} {
				var m *testkit.Machine
				d, ata := install(t, b, func(installed *testkit.Machine, a *testkit.ATA) {
					m, a.Disk[0], a.Disk[1] = installed, nil, a.Disk[0]
					a.Shadow, a.Ignored = status, ignored
				})
				require.NotNil(t, d, b.name)
				require.Less(t, m.Now(), uint64(testkit.Second/5), b.name)
				r := d.Begin(buffer)
				require.False(t, r.Failed, "%s, #%02X: error %d", b.name, status, r.Error)
				copy(ata.Block(1), "On the slave")
				require.False(t, d.ReadBlock(1, buffer).Failed, b.name)
				require.Equal(t, "On the slave", string(d.Bytes(buffer, 12)))
			}
		}
	}
}

// A bus that reads as another value with no disk is no disk.
func TestBusWithoutDisk(t *testing.T) {
	for _, b := range boards {
		for _, value := range []byte{0x7F, 0x7E, 0x58, 0x50, 0} {
			var m *testkit.Machine
			d, _ := install(t, b, func(installed *testkit.Machine, a *testkit.ATA) {
				m, a.Disk[0], a.Bus = installed, nil, value
			})
			require.Nil(t, d, "%s, #%02X", b.name, value)
			require.Less(t, m.Now(), uint64(testkit.Second/10), "%s, #%02X", b.name, value)
		}
	}
}

// The master that refuses IDENTIFY, as a CD drive does, leaves the place to the slave.
func TestMasterWithoutIdentify(t *testing.T) {
	for _, b := range boards {
		d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) {
			a.Disk[1] = disk()
			a.Disk[0].FailCommand = testkit.ATAIdentify
		})
		require.NotNil(t, d, b.name)
		require.False(t, d.Begin(buffer).Failed, b.name)
		require.EqualValues(t, 1, ata.Commands[len(ata.Commands)-1].Unit, b.name)
	}
}

// A disk still spinning up at the start is installed; Start waits seconds for it, and gives up within the contract's 30
// on one that is never ready.
func TestSpinUp(t *testing.T) {
	for _, b := range boards {
		for _, c := range []struct {
			ready uint64
			ok    bool
		}{{testkit.Second, true}, {15 * testkit.Second, true}, {1000 * testkit.Second, false}} {
			var m *testkit.Machine
			d, _ := install(t, b, func(installed *testkit.Machine, a *testkit.ATA) {
				m, a.Disk[0].SpinningUntil = installed, c.ready
			})
			require.NotNil(t, d, b.name)
			require.Less(t, m.Now(), uint64(testkit.Second/10), "%s: the installer doesn't wait", b.name)
			r := d.Begin(buffer)
			require.Equal(t, c.ok, !r.Failed, "%s, ready at %d", b.name, c.ready)
			if !c.ok {
				require.EqualValues(t, testkit.ErrNoDisk, r.Error)
			}
			require.Less(t, r.Took, uint64(30*testkit.Second), b.name)
			t.Logf("%s: Start %.2f s", b.name, float64(r.Took)/testkit.Second)
		}
	}
}

// A disk whose motor is off may take seconds over the installer's IDENTIFY: it is waited for, one that never answers is
// installed still, both in a time with an end.
func TestSleepingDiskInstalled(t *testing.T) {
	for _, b := range boards {
		for _, wake := range []uint64{10 * testkit.Second, 1000 * testkit.Second} {
			var m *testkit.Machine
			d, _ := install(t, b, func(installed *testkit.Machine, a *testkit.ATA) {
				m, a.Disk[0].WakeTime = installed, wake
			})
			require.NotNil(t, d, b.name)
			require.Less(t, m.Now(), uint64(30*testkit.Second), b.name)
			t.Logf("%s: the installer %.2f s", b.name, float64(m.Now())/testkit.Second)
			require.Equal(t, wake > 30*testkit.Second, d.Begin(buffer).Failed, b.name)
		}
	}
}

// A disk that stopped its motor while idle spins up within the command that wakes it: a block is read and written.
// 24 s at 3.5 MHz are 6 at 14.
func TestSleepingDisk(t *testing.T) {
	const wake = 24
	for _, b := range boards {
		d, ata := install(t, b, func(*testkit.Machine, *testkit.ATA) {})
		require.False(t, d.Begin(buffer).Failed)
		copy(ata.Block(1), "Slept")
		ata.Disk[0].WakeTime = wake * testkit.Second
		r := d.ReadBlock(1, buffer)
		require.False(t, r.Failed, "%s: error %d", b.name, r.Error)
		require.Equal(t, "Slept", string(d.Bytes(buffer, 5)))
		require.Greater(t, r.Took, uint64(wake*testkit.Second))
		ata.Disk[0].WakeTime = wake * testkit.Second
		require.False(t, d.WriteBlock(2, buffer).Failed, b.name)
		require.Equal(t, "Slept", string(ata.Block(2)[:5]))
	}
}

// A block refused doesn't stop the next one, with no Start between.
func TestAfterError(t *testing.T) {
	for _, b := range boards {
		d, ata := install(t, b, func(*testkit.Machine, *testkit.ATA) {})
		require.False(t, d.Begin(buffer).Failed)
		copy(ata.Block(0), "Still read")
		require.True(t, d.ReadBlock(1000, buffer).Failed)
		require.False(t, d.ReadBlock(0, buffer).Failed)
		require.Equal(t, "Still read", string(d.Bytes(buffer, 10)))
		require.True(t, d.WriteBlock(1000, buffer).Failed)
		require.False(t, d.WriteBlock(1, buffer).Failed)
		require.Equal(t, "Still read", string(ata.Block(1)[:10]))
	}
}

// A refused write past LBA28 leaves both ATA units unchanged. The next valid
// write still goes to the unit selected at Start.
func TestLastBlockAfterRefusal(t *testing.T) {
	for _, board := range boards {
		t.Run(board.name, func(t *testing.T) {
			d, ata := install(t, board, func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk[1] = disk()
			})
			require.False(t, d.Begin(buffer).Failed)
			const last = 0x0FFFFFFF
			body := make([]byte, testkit.BlockSize)
			for i := range body {
				body[i] = byte(i*7 + 11)
			}
			d.Load(buffer, body)
			commands := len(ata.Commands)
			bad := d.WriteBlock(last+1, buffer)
			require.True(t, bad.Failed)
			require.EqualValues(t, testkit.ErrCard, bad.Error)
			require.Len(t, ata.Commands, commands)
			for _, unit := range ata.Disk {
				require.Equal(t, make([]byte, testkit.BlockSize), unit.Far[last])
			}

			require.False(t, d.WriteBlock(last, buffer).Failed)
			require.Equal(t, body, ata.Disk[0].Far[last])
			require.Equal(t, make([]byte, testkit.BlockSize), ata.Disk[1].Far[last])
			require.Equal(t, testkit.ATACommand{Command: testkit.ATAWrite, LBA: last}, ata.Commands[commands])
			d.Load(buffer, make([]byte, testkit.BlockSize))
			require.False(t, d.ReadBlock(last, buffer).Failed)
			require.Equal(t, body, d.Bytes(buffer, testkit.BlockSize))
		})
	}
}
