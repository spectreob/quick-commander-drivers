// SPDX-License-Identifier: MIT (see LICENSE)

package hello

import (
	"testing"

	"github.com/stretchr/testify/require"
	"qc/drivers/testkit"
)

const room = 34 // the resident's bytes

func TestStorage(t *testing.T) {
	testkit.CheckStorage(t, testkit.Storage{
		File: testkit.File(t, "HELLO"),
		Row:  testkit.Row{Tag: "HEL", Name: "Hello "},
	})
}

// The resident takes its 34 bytes whatever room it is given; Start works with no device, Read and Write say there is
// none.
func TestResident(t *testing.T) {
	for _, p := range []testkit.Place{{At: 0x7F69, Room: room}, {At: 0x8001, Room: 120}, {At: 0x8002, Room: room - 1}} {
		m := testkit.NewMachine()
		past := m.Bytes(p.At+room, 100)
		d, _ := testkit.Install(t, m, testkit.File(t, "HELLO"), p)
		if p.Room < room {
			require.Nil(t, d)
			continue
		}
		require.NotNil(t, d)
		require.Equal(t, past, m.Bytes(p.At+room, 100), "the memory past the resident")
		require.False(t, d.Begin(0x9000).Failed)
		for _, r := range []testkit.Result{d.ReadBlock(0, 0x9000), d.WriteBlock(0, 0x9000)} {
			require.True(t, r.Failed)
			require.EqualValues(t, testkit.ErrNoDisk, r.Error)
		}
	}
}
