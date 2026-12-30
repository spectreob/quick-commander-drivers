// SPDX-License-Identifier: MIT (see LICENSE)

package testkit

import (
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The ATA commands of the model.
const (
	ATARead     = 0x20
	ATAWrite    = 0x30
	ATAIdentify = 0xEC
)

// ATAFault replaces the status of a data command before transferring any bytes.
// A busy fault with ReleaseAfter set answers busy for that many status polls.
type ATAFault struct {
	Status       byte
	ReleaseAfter int
}

// ATADisk is a hard disk of 512-byte sectors.
type ATADisk struct {
	Serial        string            // IDENTIFY words 10 to 19
	Sectors       uint32            // IDENTIFY capacity; zero uses the image length
	Image         []byte            // its sectors from 0 on
	Far           map[uint32][]byte // those past the image; another sector is an error
	SpinningUntil uint64            // busy till this time
	WakeTime      uint64            // its motor is off: the next command is busy this long
	NoLBA         bool              // an old disk with cylinders and heads alone
	LargeSector   bool              // sectors of 4096 bytes
	FailCommand   byte              // the command it answers with an error
	FailWriteEnd  bool              // an error once a sector to write is in
	// ErrorData: a read that fails gives its data all the same (ERR with DRQ, as ATA-1 to ATA-3 let it), and the disk
	// takes no command till they are read out.
	ErrorData bool
	// RejectBlock can fail a data command. It may also detach the disk from its board.
	RejectBlock func(write bool, block uint32) bool
	FaultBlock  func(write bool, block uint32) ATAFault
}

// ATACommand is a command given to a disk.
type ATACommand struct {
	Command byte
	Unit    byte
	LBA     uint32
}

// ATA is a pair of disks, master and slave, on a NemoIDE or a SMUC board. A driver's error of the protocol (the bytes
// of a word in the wrong order, no LBA mode, a data access with no command) fails the test.
type ATA struct {
	SMUC     bool // the ports of SMUC, reached with the TR-DOS ROM in; else NemoIDE's
	Version  byte // what SMUC's version port gives
	Detached bool // no board
	Disk     [2]*ATADisk
	Bus      byte // what the ports give with no disk; 0: #FF
	Shadow   byte // not 0: a slave alone answers with this status for the master and refuses its commands
	Ignored  bool // such a slave leaves the master's commands with no answer, its status stays
	// With no slave, some masters answer status on its behalf. Others execute all its commands.
	MissingSlave *byte
	MirrorMaster bool
	Commands     []ATACommand
	Accesses     int // of the board's ports
	// Strict is a disk no kinder than a real one: a read takes some milliseconds, a write too, one in 64 a second; the
	// status of a busy disk has any bits beside BSY; no register but the status may be used while it is busy, none
	// written while it waits for data; past a command the task file's registers hold anything.
	Strict bool

	t            testing.TB
	host         Host
	selected     byte
	register     [8]byte
	state        byte
	mode         byte
	pos          int
	buffer       [BlockSize]byte
	lba          uint32
	wordHigh     byte
	highPending  bool
	pendingUntil uint64
	busyPolls    int
	random       uint32
}

// strictATA makes each board of the process a strict one.
var strictATA = strings.Contains(os.Getenv("QC_STRICT_DEVICES"), "ata")

const (
	ataUsual = 10 * 3500   // T-states, the most a sector takes as a rule
	ataMost  = 1000 * 3500 // now and then: the disk moves the sector or wakes
)

func (b *ATA) next32() uint32 {
	if b.random == 0 {
		b.random = 0x2545F491
	}
	b.random ^= b.random << 13
	b.random ^= b.random >> 17
	b.random ^= b.random << 5
	return b.random
}

// phase is the time a phase of a command takes.
func (b *ATA) phase() uint64 {
	switch {
	case !b.Strict:
		return ataPhase
	case b.next32()%64 == 0:
		return ataMost
	}
	return ataPhase + uint64(b.next32())%ataUsual
}

// used spoils the task file as a command leaves it.
func (b *ATA) used() {
	if b.Strict {
		for i := 1; i < 6; i++ {
			b.register[i] = byte(b.next32())
		}
	}
}

// busy tells whether the disk selected is busy.
func (b *ATA) busy() bool {
	disk, now := b.Disk[b.unit()], b.host.Now()
	return disk != nil && (now < disk.SpinningUntil || now < b.pendingUntil)
}

// NewATA is a board with one disk, the master.
func NewATA(t testing.TB, host Host, smuc bool, disk *ATADisk) *ATA {
	return &ATA{SMUC: smuc, Version: 0x40, Disk: [2]*ATADisk{disk}, Strict: strictATA, t: t, host: host, state: 0x40}
}

// ReadOnlyCopy gives host an independent controller with access to the same sectors for reads.
func (b *ATA) ReadOnlyCopy(host Host) *ATA {
	fork := *b
	fork.host, fork.Commands = host, nil
	for i, disk := range b.Disk {
		if disk != nil {
			d := *disk
			d.FaultBlock = nil
			d.RejectBlock = func(write bool, _ uint32) bool { return write }
			d.FailWriteEnd = true // a transfer already in progress cannot commit either
			fork.Disk[i] = &d
		}
	}
	return &fork
}

// Attach takes the board out or puts it back, its disks just powered.
func (b *ATA) Attach(in bool) {
	b.Detached = !in
	b.selected, b.register, b.state, b.mode, b.pos = 0, [8]byte{}, 0x40, 0, 0
	b.highPending, b.pendingUntil = false, 0
	b.busyPolls = 0
}

// Block is sector n of the first disk there is.
func (b *ATA) Block(n uint32) []byte {
	if b.Disk[0] != nil {
		return b.Disk[0].sector(n)
	}
	return b.Disk[1].sector(n)
}

func (d *ATADisk) sector(n uint32) []byte {
	offset := uint64(n) * BlockSize
	if offset+BlockSize <= uint64(len(d.Image)) {
		return d.Image[offset : offset+BlockSize]
	}
	return d.Far[n]
}

const smucVersion = 0x5FBA

// shadowed: the absent master is selected and the slave answers for it.
func (b *ATA) shadowed() bool {
	return b.Shadow != 0 && b.selected == 0 && b.Disk[0] == nil && b.Disk[1] != nil
}

func (b *ATA) unit() byte {
	if b.selected == 1 && b.Disk[1] == nil && b.MirrorMaster {
		return 0
	}
	return b.selected
}

func (b *ATA) missingSlave() bool {
	return b.selected == 1 && b.Disk[b.unit()] == nil && b.Disk[0] != nil && b.MissingSlave != nil
}

func (b *ATA) port(port uint16) (register byte, high, ours bool) {
	if b.SMUC {
		if port == 0xD8BE {
			return 0, true, true
		}
		return byte(port>>8) & 7, false, port&0xF8FF == 0xF8BE
	}
	if port == 0xFF11 {
		return 0, true, true
	}
	return byte(port) >> 5, false, port&0xFF1F == 0xFF10
}

func (b *ATA) access(port uint16) {
	b.Accesses++
	if b.SMUC {
		require.True(b.t, b.host.InTrdos(), "SMUC's port #%04X must be reached with the TR-DOS ROM in", port)
	}
}

func (b *ATA) In(port uint16) (byte, bool) {
	if b.SMUC && port == smucVersion {
		b.access(port)
		if b.Detached {
			return 0xFF, true
		}
		return b.Version, true
	}
	r, high, ours := b.port(port)
	if !ours {
		return 0, false
	}
	b.access(port)
	disk := b.Disk[b.unit()]
	if !b.Detached && b.missingSlave() {
		switch r {
		case 7:
			return *b.MissingSlave, true
		case 3, 4:
			return b.register[r], true
		}
	}
	if !b.Detached && b.shadowed() {
		switch r {
		case 7:
			return b.state, true
		case 3, 4:
			return b.register[r], true
		}
	}
	if b.Detached || disk == nil {
		if b.Bus != 0 {
			return b.Bus, true
		}
		return 0xFF, true
	}
	if b.busy() {
		if !b.Strict {
			return 0x80, true
		}
		require.Equal(b.t, byte(7), r, "a register read from a busy disk")
		return 0x80 | byte(b.next32())&0x7E, true
	}
	if r == 7 {
		if b.busyPolls > 0 {
			b.busyPolls--
			if b.busyPolls == 0 {
				b.state = 0x40
			}
			return 0x80, true
		}
		return b.state, true
	}
	if r == 3 || r == 4 {
		return b.register[r], true
	}
	require.Zero(b.t, r, "an unexpected ATA register read")
	require.Contains(b.t, []byte{ATARead, ATAIdentify}, b.mode, "data read with no command")
	require.Equal(b.t, high, b.highPending, "read a word's low byte before the high one")
	if high {
		b.highPending = false
		v := b.wordHigh
		b.nextWord(disk)
		return v, true
	}
	b.highPending = true
	b.wordHigh = b.buffer[b.pos+1]
	return b.buffer[b.pos], true
}

func (b *ATA) Out(port uint16, value byte) bool {
	r, high, ours := b.port(port)
	if !ours {
		return false
	}
	b.access(port)
	if b.Detached {
		return true
	}
	if b.Strict && b.Disk[b.unit()] != nil && !b.shadowed() {
		require.False(b.t, b.busy(), "register %d written to a busy disk", r)
		require.True(b.t, r == 0 || b.state&8 == 0, "register %d written with data due", r)
	}
	if r == 6 {
		if next := value >> 4 & 1; next != b.selected {
			b.state, b.pos, b.mode, b.highPending = 0x40, 0, 0, false
			b.pendingUntil = 0
			b.busyPolls = 0
			b.selected = next
		}
	}
	if b.missingSlave() {
		b.register[r] = value
		return true
	}
	if b.shadowed() {
		if r == 6 {
			b.state = b.Shadow
		}
		b.register[r] = value
		if r == 7 {
			b.Commands = append(b.Commands, ATACommand{Command: value})
			if !b.Ignored {
				b.state = 0x51
			}
		}
		return true
	}
	disk := b.Disk[b.unit()]
	if disk == nil {
		return true
	}
	if r != 0 {
		b.register[r] = value
		if r == 7 {
			b.start(disk, value)
		}
		return true
	}
	require.Equal(b.t, byte(ATAWrite), b.mode, "data written with no command")
	require.NotEqual(b.t, high, b.highPending, "write a word's high byte before the low one")
	if high {
		b.highPending = true
		b.wordHigh = value
		return true
	}
	b.highPending = false
	b.buffer[b.pos], b.buffer[b.pos+1] = value, b.wordHigh
	b.nextWord(disk)
	return true
}

// The time a command's phase takes, in T-states.
const ataPhase = 100

func (b *ATA) start(disk *ATADisk, command byte) {
	count := b.register[2]
	b.lba = uint32(b.register[3]) | uint32(b.register[4])<<8 |
		uint32(b.register[5])<<16 | uint32(b.register[6]&15)<<24
	b.Commands = append(b.Commands, ATACommand{command, b.unit(), b.lba})
	b.state, b.pos, b.mode, b.highPending = 0x48, 0, command, false
	b.busyPolls = 0
	b.pendingUntil = b.host.Now() + b.phase() + disk.WakeTime
	b.used()
	disk.WakeTime = 0
	if command == disk.FailCommand {
		b.failed(disk, command)
		return
	}
	switch command {
	case ATAIdentify:
		clear(b.buffer[:])
		for i := range 20 {
			b.buffer[20+(i^1)] = ' '
			if i < len(disk.Serial) {
				b.buffer[20+(i^1)] = disk.Serial[i]
			}
		}
		sectors := disk.Sectors
		if sectors == 0 {
			sectors = uint32(len(disk.Image) / BlockSize)
		}
		binary.LittleEndian.PutUint32(b.buffer[120:], sectors)
		if !disk.NoLBA {
			b.buffer[2*49+1] = 2
		}
		if disk.LargeSector {
			b.buffer[2*106+1] = 0x50
		}
	case ATARead, ATAWrite:
		require.Equal(b.t, byte(1), count, "the number of sectors")
		require.NotZero(b.t, b.register[6]&0x40, "LBA mode")
		block := disk.sector(b.lba)
		if block == nil || disk.RejectBlock != nil && disk.RejectBlock(command == ATAWrite, b.lba) {
			b.failed(disk, command)
			return
		}
		if disk.FaultBlock != nil {
			fault := disk.FaultBlock(command == ATAWrite, b.lba)
			if fault.Status != 0 {
				b.state, b.mode, b.busyPolls = fault.Status, 0, fault.ReleaseAfter
				b.pendingUntil = 0
				return
			}
		}
		if command == ATARead {
			copy(b.buffer[:], block)
		}
	default:
		require.Fail(b.t, "an unexpected ATA command", "#%02X", command)
	}
}

// failed ends a command with an error: a read's data are due, if the disk gives them.
func (b *ATA) failed(disk *ATADisk, command byte) {
	b.state = 0x41
	if disk.ErrorData && command == ATARead {
		b.state = 0x49
	}
}

func (b *ATA) nextWord(disk *ATADisk) {
	b.pos += 2
	if b.pos < BlockSize {
		return
	}
	if b.mode == ATAWrite && disk.FailWriteEnd {
		b.state = 0x41
		return
	}
	if b.mode == ATAWrite {
		copy(disk.sector(b.lba), b.buffer[:])
		b.pendingUntil = b.host.Now() + b.phase()
	}
	b.state, b.mode = b.state&^8, 0
}
