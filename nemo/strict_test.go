// SPDX-License-Identifier: MIT (see LICENSE)

package nemo

import (
	"testing"

	"github.com/stretchr/testify/require"
	"qc/drivers/testkit"
)

// A disk with a real one's times and its rules of the registers: sectors written and read in turn, on both boards.
func TestStrictDisk(t *testing.T) {
	for _, b := range boards {
		d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) { a.Strict = true })
		require.NotNil(t, d, b.name)
		require.False(t, d.Begin(buffer).Failed, b.name)
		for n := range uint32(100) {
			block := make([]byte, testkit.BlockSize)
			for i := range block {
				block[i] = byte(i) ^ byte(n*7)
			}
			d.Load(buffer, block)
			r := d.WriteBlock(n, buffer)
			require.False(t, r.Failed, "%s, write %d: error %d", b.name, n, r.Error)
			require.Equal(t, block, ata.Block(n), "%s, block %d", b.name, n)
			d.Load(buffer, make([]byte, testkit.BlockSize))
			r = d.ReadBlock(n, buffer)
			require.False(t, r.Failed, "%s, read %d: error %d", b.name, n, r.Error)
			require.Equal(t, block, d.Bytes(buffer, testkit.BlockSize), "%s, block %d", b.name, n)
		}
	}
}

// A sector that can't be read, its data given all the same: the error is told at once, and the next sector is read.
func TestErrorWithData(t *testing.T) {
	for _, b := range boards {
		d, ata := install(t, b, func(_ *testkit.Machine, a *testkit.ATA) { a.Disk[0].ErrorData = true })
		require.False(t, d.Begin(buffer).Failed, b.name)
		ata.Disk[0].RejectBlock = func(_ bool, n uint32) bool { return n == 5 }
		copy(ata.Block(6), "The next one")
		at := d.Now()
		for range 3 {
			r := d.ReadBlock(5, buffer)
			require.True(t, r.Failed, b.name)
			require.EqualValues(t, testkit.ErrCard, r.Error, b.name)
			require.False(t, d.ReadBlock(6, buffer).Failed, b.name)
			require.Equal(t, "The next one", string(d.Bytes(buffer, 12)), b.name)
		}
		require.True(t, d.ReadBlock(5, buffer).Failed, b.name)
		require.False(t, d.WriteBlock(7, buffer).Failed, b.name)
		require.True(t, d.ReadBlock(5, buffer).Failed, b.name)
		require.False(t, d.Begin(buffer).Failed, b.name)
		require.Less(t, d.Now()-at, uint64(testkit.Second), b.name)
	}
}
