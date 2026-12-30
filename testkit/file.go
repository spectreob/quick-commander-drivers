// SPDX-License-Identifier: MIT (see LICENSE)

// Package testkit is the stand of the drivers' tests: a Spectrum that installs a driver's file and calls its entries as
// Quick Commander does by driver.asm, and the checks every driver of a storage goes through.
package testkit

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The file's format and the entries' places (driver.asm).
const (
	FileAt       = 0xDD00 // where the file is loaded
	StorageKind  = 0
	MachineKind  = 1
	OnceKind     = 2
	TaggedKind   = 3
	MachineRoom  = 46
	TurboExact   = 3
	MaySwitch    = 4
	NoRow        = 0xFF   // a tagged installer's C, and B with it: no row in the list of drives
	OffNumber    = 32     // a row of a device that is off
	FileLength   = 5      // the file's bytes, a word
	FileResident = 7      // the resident's offset, a word
	FileWords    = 9      // the words to adjust in it, a byte
	FileHeader   = 10     // its header; the installer past it
	FileLeast    = 13     // a file's bytes at least
	FileMost     = 0x2300 // a file's bytes at most: up to the memory's end
	Entries      = 18     // the resident's six entries, the storage row past them
	RowLength    = 9      // the storage row
	RowName      = 3      // the device's name in it
	BlockSize    = 512
	StackRoom    = 64 // what a call may use under its return address

	RowNameLength = 6
)

// The entries by their offsets.
const (
	Init = 3 * iota
	Shutdown
	Start
	Use
	Read
	Write
)

// The errors in A.
const (
	ErrMedia     = 1
	ErrNoDisk    = 2
	ErrCard      = 4
	ErrProtected = 0x40
)

// File is the driver's file name as built: from $DRIVERS_OUT, else from this folder's out/ (just build).
func File(t testing.TB, name string) []byte {
	t.Helper()
	dir := os.Getenv("DRIVERS_OUT")
	if dir == "" {
		dir = filepath.Join("..", "out")
	}
	file, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err, "just build makes the drivers")
	return file
}

// CheckHeader checks the QCD v0 storage header.
func CheckHeader(t testing.TB, file []byte) {
	t.Helper()
	checkHeader(t, file, StorageKind)
}

func checkHeader(t testing.TB, file []byte, kind byte) {
	t.Helper()
	require.GreaterOrEqual(t, len(file), FileLeast, "a file's bytes at least")
	require.LessOrEqual(t, len(file), FileMost, "a file's bytes at most")
	require.Equal(t, "QCD", string(file[:3]), "the signature")
	require.Equal(t, []byte{0, kind}, file[3:5], "bytes 3 and 4: version and kind")
	require.EqualValues(t, len(file), binary.LittleEndian.Uint16(file[5:7]), "bytes 5-6: the file's length")
	if kind != StorageKind && kind != TaggedKind {
		require.Equal(t, []byte{0, 0, 0}, file[7:10], "bytes 7-9")
		return
	}
	if kind == TaggedKind && bytes.Equal(file[7:10], []byte{0, 0, 0}) {
		return // tag-only file
	}
	from, to := Resident(file)
	require.Greater(t, from, FileHeader, "bytes 7-8: the resident past the installer")
	require.GreaterOrEqual(t, to-from, Entries+RowLength, "byte 9: the resident up to the list of its words")
	for at := to; at < len(file); at += 2 {
		word := int(binary.LittleEndian.Uint16(file[at:])) - FileAt
		require.True(t, word >= from && word+2 <= to, "a word to adjust out of the resident: #%04X", word+FileAt)
	}
}

// Resident is the resident's place in a storage or a tagged driver's file: its first byte and the one past its last.
func Resident(file []byte) (from, to int) {
	from = int(binary.LittleEndian.Uint16(file[FileResident:]))
	return from, len(file) - 2*int(file[FileWords])
}

// Placed is the resident of a file as QC puts it at at: a copy with its words adjusted.
func Placed(file []byte, at uint16) []byte {
	from, to := Resident(file)
	resident := bytes.Clone(file[from:to])
	moved := at - uint16(FileAt+from)
	for list := file[to:]; len(list) > 0; list = list[2:] {
		word := resident[int(binary.LittleEndian.Uint16(list))-FileAt-from:]
		binary.LittleEndian.PutUint16(word, binary.LittleEndian.Uint16(word)+moved)
	}
	return resident
}
