// SPDX-License-Identifier: MIT (see LICENSE)

package nemo

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/mtrisic/gozilog/z80"
	"github.com/stretchr/testify/require"
	"qc/drivers/testkit"
)

type volume struct {
	unit byte
	lba  uint32
}

// A sparse disk holding the sectors the installer needs, with room for writes in each partition.
func fatDisk(serial string, kinds ...int) *testkit.ATADisk {
	const partSize = 70000
	d := &testkit.ATADisk{
		Serial: serial, Sectors: 1 + uint32(len(kinds))*partSize, Image: make([]byte, testkit.BlockSize),
		Far: make(map[uint32][]byte),
	}
	if len(kinds) == 0 {
		return d
	}
	binary.LittleEndian.PutUint16(d.Image[510:], 0xAA55)
	for i, kind := range kinds {
		lba := 1 + uint32(i)*partSize
		entry := d.Image[446+16*i:]
		entry[4] = map[int]byte{0: 0x83, 12: 1, 16: 6, 32: 0x0C}[kind]
		binary.LittleEndian.PutUint32(entry[8:], lba)
		binary.LittleEndian.PutUint32(entry[12:], partSize)
		boot := make([]byte, testkit.BlockSize)
		switch kind {
		case 12:
			binary.LittleEndian.PutUint16(boot[17:], 32)
			binary.LittleEndian.PutUint16(boot[19:], 2048)
			binary.LittleEndian.PutUint16(boot[22:], 6)
		case 16:
			binary.LittleEndian.PutUint16(boot[17:], 512)
			binary.LittleEndian.PutUint16(boot[19:], 6000)
			binary.LittleEndian.PutUint16(boot[22:], 24)
		case 32:
			binary.LittleEndian.PutUint32(boot[32:], partSize)
			binary.LittleEndian.PutUint32(boot[36:], 550)
			binary.LittleEndian.PutUint32(boot[44:], 2)
		}
		if kind != 0 {
			boot[13], boot[16] = 1, 2
			binary.LittleEndian.PutUint16(boot[11:], testkit.BlockSize)
			binary.LittleEndian.PutUint16(boot[14:], 32)
			binary.LittleEndian.PutUint16(boot[510:], 0xAA55)
		}
		d.Far[lba] = boot
		d.Far[lba+1] = make([]byte, testkit.BlockSize)
	}
	return d
}

func TestPartitionVolumes(t *testing.T) {
	for _, board := range boards {
		for _, tc := range []struct {
			name  string
			kinds []int
			edit  func(*testkit.ATADisk)
			lbas  [2]uint32
		}{
			{name: "FAT12 and FAT16", kinds: []int{12, 16}, lbas: [2]uint32{1, 70001}},
			{name: "skip foreign filesystem", kinds: []int{16, 0, 32}, lbas: [2]uint32{1, 140001}},
			{name: "skip empty entry", kinds: []int{12, 16, 32}, lbas: [2]uint32{70001, 140001},
				edit: func(d *testkit.ATADisk) { d.Image[450] = 0 }},
			{name: "skip duplicate start", kinds: []int{12, 16, 32}, lbas: [2]uint32{1, 140001},
				edit: func(d *testkit.ATADisk) { binary.LittleEndian.PutUint32(d.Image[470:], 1) }},
			{name: "skip volume larger than partition", kinds: []int{12, 16, 32}, lbas: [2]uint32{70001, 140001},
				edit: func(d *testkit.ATADisk) { binary.LittleEndian.PutUint32(d.Image[458:], 2047) }},
		} {
			t.Run(board.name+"/"+tc.name, func(t *testing.T) {
				master := fatDisk("master", tc.kinds...)
				if tc.edit != nil {
					tc.edit(master)
				}
				d, ata := install(t, board, func(_ *testkit.Machine, a *testkit.ATA) {
					a.Disk[0] = master
					a.Disk[1] = fatDisk("slave", 32)
				})
				for _, cmd := range ata.Commands {
					require.Zero(t, cmd.Unit, "two volumes on Master suffice")
				}
				checkVolumes(t, d, ata, [2]volume{{0, tc.lbas[0]}, {0, tc.lbas[1]}})
			})
		}
	}
}

// A disk that takes its time over IDENTIFY, a motor off or a slow adapter, still shows both volumes.
func TestLateAnswerVolumes(t *testing.T) {
	for _, board := range boards {
		for _, wake := range []uint64{testkit.Second / 50, 10 * testkit.Second} {
			d, ata := install(t, board, func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk[0] = fatDisk("master", 16, 32)
				a.Disk[0].WakeTime = wake
			})
			checkVolumes(t, d, ata, [2]volume{{0, 1}, {0, 70001}})
			d, ata = install(t, board, func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk[0], a.Disk[1] = fatDisk("master", 16), fatDisk("slave", 32)
				a.Disk[1].WakeTime = wake
			})
			checkVolumes(t, d, ata, [2]volume{{0, 1}, {1, 1}})
		}
	}
}

func TestATAVolumesAfterUnreadablePartition(t *testing.T) {
	for _, board := range boards {
		for failed := 0; failed < 2; failed++ {
			name := []string{"first partition", "second partition"}[failed]
			t.Run(board.name+"/"+name, func(t *testing.T) {
				master := fatDisk("master", 16, 16, 32)
				start := uint32(1 + 70000*failed)
				master.RejectBlock = func(write bool, lba uint32) bool { return !write && lba == start }
				d, ata := install(t, board, func(_ *testkit.Machine, a *testkit.ATA) {
					a.Disk[0] = master
					a.Disk[1] = nil
				})
				first := uint32(70001)
				if failed == 1 {
					first = 1
				}
				checkVolumes(t, d, ata, [2]volume{{0, first}, {0, 140001}})
			})
		}
	}
}

func checkVolumes(t *testing.T, d *testkit.Driver, ata *testkit.ATA, want [2]volume) {
	t.Helper()
	require.NotNil(t, d)
	require.Equal(t, "HD2", d.Row().Tag)
	for _, command := range ata.Commands {
		require.NotEqualValues(t, testkit.ATAWrite, command.Command, "installer writes to disk")
	}
	for i := range want {
		a := uint16(3*i) << 8
		d.Entry(testkit.Use, z80.State{AF: a, BC: 0xFF})
		r := d.ReadBlock(0, buffer)
		require.False(t, r.Failed, "Use before Start")
		checkRead(t, d, ata, want[i])
		r = d.Entry(testkit.Start, z80.State{AF: a, HL: buffer})
		require.False(t, r.Failed, "Start error %d", r.Error)
		d.Entry(testkit.Use, z80.State{AF: a, BC: uint16(r.Token)})
		require.False(t, d.ReadBlock(0, buffer).Failed)
		checkRead(t, d, ata, want[i])
	}
}

func checkRead(t *testing.T, d *testkit.Driver, ata *testkit.ATA, want volume) {
	t.Helper()
	require.Equal(t, testkit.ATACommand{Command: testkit.ATARead, Unit: want.unit, LBA: want.lba},
		ata.Commands[len(ata.Commands)-1])
	var boot []byte
	if want.lba == 0 {
		boot = ata.Disk[want.unit].Image[:testkit.BlockSize]
	} else {
		boot = ata.Disk[want.unit].Far[want.lba]
	}
	require.Equal(t, boot, d.Bytes(buffer, testkit.BlockSize))
}

func TestPartitionWrites(t *testing.T) {
	for _, b := range boards {
		t.Run(b.name, func(t *testing.T) {
			master, slave := fatDisk("master", 16, 32), fatDisk("slave", 12)
			d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk = [2]*testkit.ATADisk{master, slave}
			})
			volumes := [2]volume{{0, 1}, {0, 70001}}
			checkVolumes(t, d, ata, volumes)
			checkVolumeWrites(t, d, ata, volumes)

			// A failed read or write must leave the same volume selected.
			master.FailCommand = testkit.ATARead
			d.Entry(testkit.Use, z80.State{AF: 0x0300})
			require.True(t, d.ReadBlock(0, buffer).Failed)
			master.FailCommand = 0
			require.False(t, d.ReadBlock(0, buffer).Failed)
			checkRead(t, d, ata, volumes[1])
			master.FailCommand = testkit.ATAWrite
			require.True(t, d.WriteBlock(1, buffer).Failed)
			master.FailCommand = 0
			require.False(t, d.ReadBlock(0, buffer).Failed)
			checkRead(t, d, ata, volumes[1])

			ata.Disk[0] = nil
			require.True(t, d.ReadBlock(0, buffer).Failed)
			replacement := fatDisk("new master", 16, 32)
			ata.Disk[0] = replacement
			require.False(t, d.ReadBlock(0, buffer).Failed)
			checkRead(t, d, ata, volumes[1])
		})
	}
}

func checkVolumeWrites(t *testing.T, d *testkit.Driver, ata *testkit.ATA, volumes [2]volume) {
	t.Helper()
	for i, v := range volumes {
		before := [2]*testkit.ATADisk{}
		for unit, disk := range ata.Disk {
			if disk != nil {
				copyDisk := *disk
				copyDisk.Image = bytes.Clone(disk.Image)
				copyDisk.Far = make(map[uint32][]byte, len(disk.Far))
				for lba, block := range disk.Far {
					copyDisk.Far[lba] = bytes.Clone(block)
				}
				before[unit] = &copyDisk
			}
		}
		data := bytes.Repeat([]byte{byte(i + 1)}, testkit.BlockSize)
		d.Load(buffer, data)
		d.Entry(testkit.Use, z80.State{AF: uint16(3*i) << 8, BC: 0xFF})
		require.False(t, d.WriteBlock(1, buffer).Failed)
		require.Equal(t, testkit.ATACommand{Command: testkit.ATAWrite, Unit: v.unit, LBA: v.lba + 1},
			ata.Commands[len(ata.Commands)-1])
		if v.lba == 0 {
			copy(before[v.unit].Image[testkit.BlockSize:], data)
		} else {
			before[v.unit].Far[v.lba+1] = data
		}
		for unit, disk := range ata.Disk {
			if disk != nil {
				require.Equal(t, before[unit].Image, disk.Image)
				require.Equal(t, before[unit].Far, disk.Far)
			}
		}
	}
}

func TestPartitionLBA28(t *testing.T) {
	const last = 0x0FFFFFFF
	for _, b := range boards {
		t.Run(b.name, func(t *testing.T) {
			master := fatDisk("master", 16, 32)
			master.Far[last-1] = master.Far[70001]
			master.Far[last] = make([]byte, testkit.BlockSize)
			binary.LittleEndian.PutUint32(master.Image[470:], last-1)
			d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[0] = master })
			checkVolumes(t, d, ata, [2]volume{{0, 1}, {0, last - 1}})
			require.False(t, d.WriteBlock(1, buffer).Failed)
			require.EqualValues(t, last, ata.Commands[len(ata.Commands)-1].LBA)
			n := len(ata.Commands)
			for _, block := range []uint32{2, 0xFFFFFFFF, 0xF0000002} {
				require.EqualValues(t, testkit.ErrCard, d.ReadBlock(block, buffer).Error)
				require.EqualValues(t, testkit.ErrCard, d.WriteBlock(block, buffer).Error)
			}
			require.Len(t, ata.Commands, n)
		})
	}
}

func TestATAVolumeSelection(t *testing.T) {
	for _, b := range boards {
		for _, tc := range []struct {
			name          string
			master, slave []int
			want          [2]volume
			edit          func(*testkit.ATA)
		}{
			{name: "two disks", master: []int{16}, slave: []int{32}, want: [2]volume{{0, 1}, {1, 1}}},
			{name: "master first", master: []int{16}, slave: []int{12, 32}, want: [2]volume{{0, 1}, {1, 1}}},
			{name: "master first after one successful read", master: []int{16, 32}, slave: []int{12},
				want: [2]volume{{0, 1}, {1, 1}}, edit: func(a *testkit.ATA) {
					a.Disk[0].RejectBlock = func(write bool, lba uint32) bool { return !write && lba == 70001 }
				}},
			{name: "slave only", slave: []int{16, 32}, want: [2]volume{{1, 1}, {1, 70001}}},
			{name: "only slave FAT", master: []int{0}, slave: []int{12, 32}, want: [2]volume{{1, 1}, {1, 70001}}},
			{name: "master read error", master: []int{16, 32}, slave: []int{12, 32},
				want: [2]volume{{1, 1}, {1, 70001}}, edit: func(a *testkit.ATA) {
					a.Disk[0].RejectBlock = func(write bool, lba uint32) bool { return !write && lba == 0 }
				}},
			{name: "superfloppy and partition", master: []int{16}, slave: []int{32}, want: [2]volume{{0, 0}, {1, 1}},
				edit: func(a *testkit.ATA) { superfloppy(a.Disk[0]) }},
			{name: "same MBR and different serial", master: []int{32}, slave: []int{32},
				want: [2]volume{{0, 1}, {1, 1}}},
			{name: "same serial and different MBR", master: []int{32}, slave: []int{32},
				want: [2]volume{{0, 1}, {1, 1}}, edit: func(a *testkit.ATA) {
					a.Disk[1].Serial = a.Disk[0].Serial
					a.Disk[1].Image[0] = 1
				}},
			{name: "same MBR and serial but different start", master: []int{16, 16}, slave: []int{16, 16},
				want: [2]volume{{0, 1}, {1, 70001}}, edit: func(a *testkit.ATA) {
					a.Disk[1].Serial = a.Disk[0].Serial
					a.Disk[0].Far[70001][13] = 0
					a.Disk[1].Far[1][13] = 0
				}},
		} {
			t.Run(b.name+"/"+tc.name, func(t *testing.T) {
				d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) {
					a.Disk[0] = nil
					if tc.master != nil {
						a.Disk[0] = fatDisk("master", tc.master...)
					}
					a.Disk[1] = fatDisk("slave", tc.slave...)
					if tc.edit != nil {
						tc.edit(a)
					}
				})
				checkVolumes(t, d, ata, tc.want)
				checkVolumeWrites(t, d, ata, tc.want)
			})
		}
	}
}

func superfloppy(d *testkit.ATADisk) {
	d.Image = append(bytes.Clone(d.Far[1]), make([]byte, testkit.BlockSize)...)
}

func TestATAOneVolume(t *testing.T) {
	for _, b := range boards {
		for _, tc := range []struct {
			name string
			unit byte
			edit func(*testkit.Machine, *testkit.ATA)
		}{
			{name: "master only", edit: func(*testkit.Machine, *testkit.ATA) {}},
			{name: "same disk", edit: func(_ *testkit.Machine, a *testkit.ATA) { a.MirrorMaster = true }},
			{name: "exact clone", edit: func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[1] = fatDisk("master", 16) }},
			{name: "slave has no FAT", edit: func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[1] = fatDisk("slave", 0) }},
			{name: "slave read error", edit: func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk[1] = fatDisk("slave", 32)
				a.Disk[1].FailCommand = testkit.ATARead
			}},
			{name: "slave busy", edit: func(m *testkit.Machine, a *testkit.ATA) {
				a.Disk[1] = fatDisk("slave", 32)
				a.Disk[1].SpinningUntil = m.Now() + 3*testkit.Second
			}},
			{name: "only slave FAT", unit: 1, edit: func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk[0], a.Disk[1] = fatDisk("master", 0), fatDisk("slave", 32)
			}},
			{name: "superfloppy", edit: func(_ *testkit.Machine, a *testkit.ATA) { superfloppy(a.Disk[0]) }},
		} {
			t.Run(b.name+"/"+tc.name, func(t *testing.T) {
				d, ata := install(t, b, func(m *testkit.Machine, a *testkit.ATA) {
					a.Disk[0] = fatDisk("master", 16)
					tc.edit(m, a)
				})
				require.NotNil(t, d)
				require.Equal(t, "HDD", d.Row().Tag)
				for _, command := range ata.Commands {
					require.NotEqual(t, byte(testkit.ATAWrite), command.Command)
				}
				require.False(t, d.Begin(buffer).Failed)
				require.False(t, d.ReadBlock(0, buffer).Failed)
				checkRead(t, d, ata, volume{tc.unit, 0})
			})
		}
	}
}

func TestATASwitchAfterRemoval(t *testing.T) {
	for _, b := range boards {
		t.Run(b.name, func(t *testing.T) {
			d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk = [2]*testkit.ATADisk{fatDisk("master", 16), fatDisk("slave", 32)}
			})
			volumes := [2]volume{{0, 1}, {1, 1}}
			checkVolumes(t, d, ata, volumes)
			masterBefore := bytes.Clone(ata.Disk[0].Far[2])
			ata.Disk[1].FailCommand = testkit.ATAWrite
			require.True(t, d.WriteBlock(1, buffer).Failed)
			ata.Disk[1] = nil
			require.True(t, d.WriteBlock(1, buffer).Failed)
			require.Equal(t, masterBefore, ata.Disk[0].Far[2])
			d.Entry(testkit.Use, z80.State{})
			require.False(t, d.ReadBlock(0, buffer).Failed)
			checkRead(t, d, ata, volumes[0])
			ata.Disk[1] = fatDisk("replacement", 12)
			d.Entry(testkit.Use, z80.State{AF: 0x0300})
			require.False(t, d.WriteBlock(1, buffer).Failed)
			require.Equal(t, testkit.ATACommand{Command: testkit.ATAWrite, Unit: 1, LBA: 2},
				ata.Commands[len(ata.Commands)-1])
			require.Equal(t, masterBefore, ata.Disk[0].Far[2])
		})
	}
}

func TestATAPartitionBootFields(t *testing.T) {
	for _, b := range boards {
		for _, tc := range []struct {
			name string
			edit func([]byte)
		}{
			{"signature", func(boot []byte) { boot[510] = 0 }},
			{"sector size", func(boot []byte) { boot[12] = 4 }},
			{"cluster size", func(boot []byte) { boot[13] = 0 }},
			{"FAT copies zero", func(boot []byte) { boot[16] = 0 }},
			{"FAT copies three", func(boot []byte) { boot[16] = 3 }},
			{"reserved sectors", func(boot []byte) { clear(boot[14:16]) }},
			{"sector count zero", func(boot []byte) { clear(boot[32:36]) }},
			{"sector count too large", func(boot []byte) { binary.LittleEndian.PutUint32(boot[32:], 70001) }},
		} {
			t.Run(b.name+"/"+tc.name, func(t *testing.T) {
				master := fatDisk("master", 32, 12, 16, 32)
				tc.edit(master.Far[1])
				master.Far[70001][16] = 1
				// One FAT and the 16-bit count are valid even with a nonzero 32-bit count.
				binary.LittleEndian.PutUint32(master.Far[70001][32:], 0xFFFFFFFF)
				d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[0] = master })
				checkVolumes(t, d, ata, [2]volume{{0, 70001}, {0, 140001}})
			})
		}
	}
}

func TestATAInstallTimes(t *testing.T) {
	for _, b := range boards {
		for _, tc := range []struct {
			name string
			set  func(*testkit.Machine, *testkit.ATA)
			want bool
		}{
			{"one blank disk", func(_ *testkit.Machine, _ *testkit.ATA) {}, true},
			{"one FAT disk", func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[0] = fatDisk("disk", 16) }, true},
			{"no board", func(m *testkit.Machine, a *testkit.ATA) {
				if a.SMUC {
					m.Device = nil
				} else {
					m.Device = &ulaPorts{input: 0xBF}
				}
			}, false},
			{"board without disks", func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[0] = nil }, false},
			{"slave reads zero", missingSlaveStatus(0), true},
			{"slave reads ones", missingSlaveStatus(0xFF), true},
			{"slave reads 7F", missingSlaveStatus(0x7F), true},
			{"slave silent", missingSlaveStatus(0x50), true},
			{"slave repeats master", func(_ *testkit.Machine, a *testkit.ATA) {
				a.Disk[0] = fatDisk("disk", 16)
				a.MirrorMaster = true
			}, true},
		} {
			t.Run(b.name+"/"+tc.name, func(t *testing.T) {
				m := testkit.NewMachine()
				a := testkit.NewATA(t, m, b.smuc, disk())
				m.Device = a
				tc.set(m, a)
				d, took := testkit.Install(t, m, testkit.File(t, b.file), testkit.Place{At: 0x7F6C, Room: 360})
				t.Logf("%.6f s at 3.5 MHz (%d T-states)", float64(took)/testkit.Second, took)
				require.Less(t, took, uint64(testkit.Second/5))
				require.Equal(t, tc.want, d != nil)
				if d != nil {
					require.Contains(t, a.Commands, testkit.ATACommand{Command: testkit.ATARead}, "sector 0 was probed")
					require.Equal(t, "HDD", d.Row().Tag)
					require.False(t, d.Begin(buffer).Failed, "Master remains usable after probing Slave")
				}
			})
		}
	}
}

func missingSlaveStatus(status byte) func(*testkit.Machine, *testkit.ATA) {
	return func(_ *testkit.Machine, a *testkit.ATA) {
		a.Disk[0] = fatDisk("disk", 16)
		a.MissingSlave = &status
	}
}
