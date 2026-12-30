# Quick Commander drivers

English | [Русский](README_rus.md)

Quick Commander's device drivers and the interface for writing your own. The sources accompany each release.
[Quick Commander drivers on GitHub](https://github.com/spectreob/quick-commander-drivers).

Drivers supply extended machine functions. QC's kernel detects the machine, manages base and extended RAM,
and reads the keyboard, joystick, mouse and clock.

A driver knows one device or one machine: its ports, commands and errors. What it can give QC:

- **A storage**: a device of 512-byte blocks, such as an SD card or a USB
  stick. The FAT volumes, folders and files on it are the kernel's work.
- **A machine's functions**: the turbo and the extended video modes.
- **One-shot setup**: initialize a machine extension at startup, as RAMD does for the TS-Conf RAM disk.
- **Tagged detection**: publish a plugin rule tag and optionally install a storage resident.

## The storage drivers

| Tag | Device | Source | Bytes |
|---|---|---|---|
| `ZC` | the SD card in a Z-Controller's slot: SDSC, SDHC, SDXC and MMC | `zc/zc.asm` | 410 |
| `GTK` | the USB stick of a Gotek with FlashFloppy, by its Direct Access | `gtk/gtk.asm` | 668 |
| `HDD` / `HD2` | an ATA disk on NemoIDE: Pentagon, ZX Evolution, TS-Conf, ZX | `nemo/nemo.asm` | 335 |
| `HDD` / `HD2` | an ATA disk on SMUC: Scorpion and GMX | `smuc/smuc.asm` | 359 |

The storage tag is two or three letters or digits, padded with spaces to three bytes. The table gives the memory each
driver takes once installed. What `NEMO` and `SMUC` share is in `ata.inc`.

NemoIDE and SMUC use 512-byte ATA sectors and LBA28. The two-volume builds look for up to two FAT volumes,
checking Master before Slave. They can expose two partitions of one disk. Tape and snapshot startup use one-volume
builds, in which QC looks for the FAT volume.

`GS` (`gs/gs.asm`) supplies `NS1` for the SD slot on NeoGS. Its resident takes 275 bytes.
QC's adapter (`gs/adapter.asm`) reads and writes SD 1.x, SD 2.x and MMC cards. When the installer finds a card through
another program's adapter, such as the one of WC or WCI, it replaces that adapter with QC's. If the replacement fails,
the board goes back to its sound firmware. A build with `-DGS_SHORT=1` has no replacement: such a card is read-only.
QC on a tape or in a snapshot carries this short build.

## The interface of a storage driver

It is described in full in `driver.asm`. In brief:

- The resident begins with six 3-byte slots. Use `RET` and two padding bytes in the first one. The other five
  contain `Shutdown`, `Start`, `Use`, `Read` and `Write`. Use a `JP` into the resident or a padded `RET` where no work
  is needed.
- QC calls `Shutdown` before it starts a program or leaves for TR-DOS. The driver returns its device to the state other
  programs expect, in a tenth of a second at most, and returns without waiting for readiness. The device may stop
  answering after that. Most drivers need only a `RET`. `GS` returns NeoGS to its sound firmware.
- `Start` starts the volume selected by A. HL points to a 512-byte scratch buffer. On success C is the byte that
  QC passes to `Use` for that volume.
- `Use` receives the volume selector in A and its byte in C. QC calls it before it reads or writes a different
  volume. Before the first `Start`, A still selects the volume and C may be any value. Record the selection without
  accessing the device. Only AF may change. Use a `RET` here if the driver needs neither A nor C.
- `Read` and `Write` transfer one 512-byte block. BC:DE is the block number with B as the highest byte. HL is
  the buffer address.
- `Shutdown`, `Start`, `Read` and `Write` may change AF, BC, DE and HL. `Start`, `Read` and `Write` return CF clear
  on success or CF set with the error code in A. `ErrNoDisk` (2) means no device or no response in time. `ErrCard`
  (4) means the device reported an error or the block is past the end. `ErrMedia` (1) means `Start` found a device
  without 512-byte blocks. `ErrProtected` (#40) means `Write` found a write-protected device.

A driver keeps these rules:

- Every wait has an end: a card may be taken out at any time. A call returns within 30 seconds whatever the device
  does. Better wait for the device no longer than 5 seconds: the user is looking at a still screen.
- During storage calls the memory page stays mapped. The buffer in HL may be in the window at `#C000`.
- Interrupts may be enabled in any mode on entry. Preserve the mode, I and the enable state.
- Preserve IX, IY and the shadow registers in the storage entries. Each entry has `StackRoom` (64) bytes below
  its return address for its calls and pushes, including any TR-DOS gateway use. The interrupt handler has its own
  allowance.
- After an error QC may call `Read` with no `Start` before it: it looks first whether the volume it knows is still
  there. A device just put in answers with an error or with the right block.
- Store relocatable addresses as words. The sjasmplus directives `relocate_start`, `relocate_end`, `relocate_table`
  and `relocate_count` mark the resident and build the address table, as in `hello/hello.asm`.
- Look for the device in the installer. Only the resident stays in the memory: QC uses the file's place again, so the
  resident refers to nothing in the file outside itself.
- Keep per-volume state in the byte from `Start`. QC gives it to `Use` when switching volumes or reloading a device's
  entries. On restart QC releases the external slot. A plugin rescan releases tagged storage and can explicitly
  permit replacement of ordinary storage.

The installer runs at startup or on S according to its rules.

- Report an absent controller within 0.1 seconds. Refuse a controller known to have no medium, too.
- The machine's tag is one of `ZX`, `PEN` (Pentagon), `SCO` (Scorpion), `GMX`, `PRO` (Profi), `ATM`, `EBC` (ZX Evolution
  BaseConf) and `ETS` (TS-Conf), padded with spaces to 3 characters. A driver's rule names the machines it is made for.
  The installer itself needs the tag only when it works differently on some of them.
- The installer can write its stack and the load area from `FileAt` up to `FileAt+FileMost` (exclusive). The bytes
  past the file are scratch. Write the installation result into the resident inside the file. On success return
  CF clear and QC copies the resident and adjusts its addresses. Set CF to refuse.
- QC provides at least 360 bytes for the storage resident. Larger residents fit where the configuration leaves room.
  If a resident exceeds the available room, QC leaves the slot free and tries the next matching rule.
- The file is 13 (`FileLeast`) to 8960 bytes (`FileMost`).
- Right after the entries comes the storage row, with a three-byte tag and a six-byte name, both padded with spaces.
  QC shows the full name in the drive list and its first four characters on the panel beside the FAT kind.
- The tag's first two characters and `1` name the first volume. A tag of `HDD` therefore gives `HD1`. To advertise two
  volumes, the installer writes `2` as the tag's third character in the resident. A tag of `HD2` gives `HD1` and `HD2`.
- `Start` and `Use` take A = 0 for the first volume and A <> 0 for the second (3 in QC 4.30). With two volumes,
  block 0 of each is its FAT boot sector. The driver selects the device and adds the volume's start to the block number.
  With one volume A is 0, block 0 is the disk's sector 0, and QC finds the FAT volume.

See [A driver of your own](#a-driver-of-your-own) for a complete example and `nemo/nemo.asm` for ATA. The
built-in `zc/zc.asm` shows how to talk to a storage device.

## The interface of a machine driver

| File | Machine | Source |
|---|---|---|
| `SCO` | Scorpion Turbo+ | `sco/sco.asm` |
| `GMX` | Scorpion with the GMX board | `gmx/gmx.asm` |
| `ATM` | ATM Turbo 2 and ZX Evolution in BaseConf | `atm/atm.asm` |
| `ETS` | TS-Conf | `ets/ets.asm` |

A QCD with byte 4 equal to 1 can replace QC's turbo routine at startup. The installer receives HL with the address
of the routine, C with its 46-byte capacity, B with the startup speed (0 for 3.5 MHz, 1 for 7 MHz, 2 for 14 MHz) and
A with the saved GMX `#7EFD` byte in bits 7–3 (bit 0 means found, other machines get 0 there) and `MaySwitch` in bit 2.
Mask bit 1, it is QC's. DE and IX work as for storage drivers.

`MaySwitch` is 0 when the user has set "Turbo control" off in Quick Setup. The driver is still wanted then, for the
machine's video modes: its entry must keep the startup speed whatever A is, and A = 2 shows the Spectrum's screen as
usual. A driver with nothing but the speed refuses (`sco/sco.asm`).

On success the installer clears carry and provides a single entry. On refusal it sets carry and retains the existing
routine. Refuse an unsupported machine or a missing prerequisite. The entry takes A = 0 for startup speed,
A = 1 for maximum speed and A = 3 for 3.5 MHz, with the current video mode preserved. A = 2 selects startup speed and
the Spectrum's screen for QC's disk error prompt. A machine without video modes of its own may treat A = 2 as A = 0. On
ATM and EBC, update the host's `#77` shadow when writing that port. The shadow is at HL + C, using the address and
capacity given at installation.

`machine.inc` holds two macros for the installer: `match_tag` refuses a machine with another tag, `copy_turbo` copies
the resident to HL and returns success. `sco/sco.asm` uses both, `hellom/hellom.asm` is the smallest machine driver, and
`driver.asm` has the register contract.

The entry may spoil AF, BC and HL and returns nothing. The other registers, the memory page and the interrupt state
must stay as they were.

QC detects the machine, and a driver can't add a new machine tag. A KAY 1024 comes as `SCO`, a machine QC knows nothing
about as `ZX`. A driver written for such a machine checks for itself that the machine is the right one.

## Building

You need:

- sjasmplus 1.24 or newer (https://github.com/z00m128/sjasmplus), in `PATH` or named by `SJASMPLUS`;
- `just` (https://just.systems), checked with versions 1.40 and 1.58. On Windows use Git for Windows' `sh`;
- Go 1.26 or newer (https://go.dev/dl), for the tests alone.

In this folder:

```
just build
```

writes the driver files and the `HELLO` and `HELLOM` examples into `out/` with `MENU.INI`, symbols and listings.
The source and include files are in this tree. Includes are relative to the file containing the directive.
`just clean` removes `out/`.

Without `just`, assemble a driver into `out/` yourself:

```
mkdir -p out
sjasmplus --outprefix=out/ nemo/nemo.asm
```

The driver is `out/NEMO`. It can't be written into this folder on Windows and macOS, where `NEMO` and the folder `nemo`
are the same name.

A driver is a folder with its main `<folder>.asm` file, and the file's name comes from its `savebin`.
The Z-Controller and Gotek drivers are built into QC and make no driver files, so `just build` leaves them out.

## Installing

Driver files need Quick Commander 4.30 or newer (https://ob.zxby.org/quick.html). Use esxDOS 0.8.9 or newer.
Use the system card under esxDOS, a Z-Controller card, or the Gotek stick from which QC started:

1. Open the folder `/SYS/QC/DRIVERS`. Quick Setup makes it together with the kit's drivers. If there is none, create it.
2. Copy the driver there under its own name, with no extension: `out/NEMO` becomes `/SYS/QC/DRIVERS/NEMO`.
3. Give it a rule. For the drivers from this folder copy `out/MENU.INI` there too. For a driver of your own add a line
   to `USER.INI` in the same folder, a plain text file, made if there is none. Quick Setup replaces `MENU.INI` and keeps
   `USER.INI`.
4. Start QC again. Open `..` in a drive's root. Use the arrow keys to select the new row (for example `HD1` for
   `NEMO`) and press Enter. To open files on the device, it must contain a FAT volume that QC can read.

A driver that refuses says nothing. If the device isn't in the list, check that:

- the boot medium supplies the driver installer and the machine has enough RAM for that boot path;
- the rule has the file's name, and your machine is in its list;
- the external storage slot is free and the resident fits.

The rules look like this:

```text
; Name[:machines[,-esx]][|S][;text]; plugins' #TAG = Name
NEMO:ebc,ets,pen,zx|S;NemoIDE
RAMD:ets,-esx;RAM disk D
GS;GS, NeoGS
```

- The file name comes first, up to eight characters, with no extension, path or commas. The name alone is a valid rule.
  A machine driver's name is also the `#TAG` of the plugins that need it: `#ATM` for `ATM:atm,ebc`.
- With `:` at least one of the comma-separated machine tags must match. An empty item or an unknown tag gives no
  match. Omit the whole `:` field for any machine. `-esx` can go anywhere in the list and excludes esxDOS sessions.
  `:-esx` alone suits any machine without esxDOS.
- `|S` marks a storage rule for an extra search on S. At startup QC considers it in its usual order. The extra search
  runs when no card answers and no external storage is installed. It takes only storage rules marked `|S`.

Matching ignores case and skips spaces and tabs before the semicolon. A semicolon starts the description or a comment.
Use plain text. A UTF-8 BOM at the start is ignored. CR, LF and CRLF are accepted, including a final line without a
line break.

QC reads `USER.INI` before `MENU.INI`, each from top to bottom. It opens driver files on the same source as the
rules. Under esxDOS that is the system drive. Otherwise QC tries available storage in this order: the esxDOS card,
Z-Controller and, when QC booted from it, Gotek. If neither INI opens on any candidate, QC tries the boot archive.
Once either INI opens, the search stays on that source.

When loading from the boot archive, QC uses `MENU.INI` from `QDRIVERS.SCL` on its disk. To add
a driver make the archive again with any tool that writes SCL files. `MENU.INI` goes first, a file `MENU` with the type
`I` and the start's two bytes `NI`. A driver's type is a space. The length of each is its exact length in bytes.
Keep the archive within 26 sectors of 256 bytes for the QC 4.30 floppy archive cache.

QC installs the first suitable resident that fits in each of the two slots, external storage and turbo. An absent
file or a refusal lets the search continue. Once the storage slot is taken, further ordinary storage installers are
skipped. Tagged detectors can still publish tags, and one-shot installers still run. A machine installer runs with
Turbo control off too, `MaySwitch` in A tells it.
Under esxDOS the external slot requires QC's own FAT support. A Z-Controller card can
share the driver area with an external disk in that configuration, with room reserved for each resident.

Installers of storage and tagged ones run at the startup speed or with the turbo on: QC turns it on for a card's drivers
once the machine's driver is in, so keep that driver first in `MENU.INI`. Count time in frames, not in loops.

The system archive must contain the installer. A Z-Controller ROM boot with a matching `QC.OVR` can use
`/SYS/QC/DRIVERS` on 128K. A floppy, tape or snapshot can supply the installer on 128K too. Driver installation under
esxDOS and the extra search on S require the extended memory layout. QC on 48K loads no drivers.

## The file's format

QC loads a QCD file at `#DD00`. The 10-byte header begins with `"QCD"` in bytes 0–2 and version 0 in byte 3.
Byte 4 is 0 for storage, 1 for a machine driver, 2 for a one-shot installer or 3 for tagged detection.
Bytes 5–6 give the full file size including the header (little-endian), 8960 bytes at most. In a storage or tagged
driver bytes 7–8 are the resident's offset from the start of the file and byte 9 is the number of address words in it.
The resident begins after the installer and ends at the table. Each table entry is the address, as assembled at
`#DD00`, of a complete word inside the resident that QC must adjust. Include at most 255 entries. Both header and table
words are little-endian. A tag-only file can leave bytes 7–9 zero, as
machine and one-shot files do.

The installer at `#DD0A` receives DE pointing to the three-byte machine tag and IX with the TR-DOS gateway.
To call it, set HL to the ROM routine address and CALL a local stub containing `jp (ix)`. The other registers
reach the ROM routine intact, and it returns after the CALL. IX = 0 means the gateway is unavailable.
The resident may keep this address. Installers may change AF, BC, DE, HL and IX. Preserve SP, IY, the shadow
registers, the mapped page, and the interrupt mode, enable state and I. Only the inputs and results defined for
the driver kind are meaningful.

A one-shot installer runs at startup independently of the resident slots and Turbo control. It gets DE and IX as
above and A with the host's current CMOS paging setting (port #EFF7). It retains no QC memory. On return CF signals
refusal, or with CF clear A = 0 leaves the RAM map as it was and A = 1 asks QC to rediscover the RAM disk. The kit's
`RAMD:ets,-esx;RAM disk D` rule creates a 640 KiB D on TS-Conf with TR-DOS 5.04T and accessible CMOS. An existing vDOS
disk and occupied vDOS banks are left intact. RAMD is the last file in the kit's floppy archive.

### Tagged detection

With CF set the detector refuses. With CF clear HL points to three bytes in the loaded file. Use one to three
uppercase ASCII letters or digits and pad on the right with spaces. Set A = 0 to publish only the tag, or A = 1 to
offer a resident with the same layout as `HELLO`. Use separate labels for the published tag and the storage row when
the names differ. QC publishes the tag even if the storage slot is already occupied or the resident does not fit.
Return BC = #FFFF (C = `NoRow`) for no drive-list row, or C = `OffNumber` (32) and B = the key to add a row for a
device that is off. Key B then runs the plugin that turns the device on, by its rule in the plugins' `MENU.INI` or
`USER.INI`. `GS` returns `OffNumber` and `O` for NeoGS in playback mode.

A tagged driver runs at startup and on a plugin rescan and leaves the device in its current operating mode. The only
exception is another file manager's program in the device: the driver may replace it with its own. QC publishes
the last successful tag in rule order, which can come from a different driver than the installed storage. On a plugin
rescan QC clears the tag and tries the tagged rules again. `ReasonRescanDrivers` frees a tagged resident and keeps
ordinary storage. Adding `RescanStorage` lets the first tagged resident that passes detection and fits replace
ordinary storage. If there is no replacement, the ordinary resident stays installed. The flag also allows the
`|S` rules to restore an ordinary driver if the slot is free after the tagged scan. Use `#TAG` after a
plugin name in its `MENU.INI` or `USER.INI`. `#ATM`, `#ETS`, `#ESX` and `#GMX` have built-in meanings.

`GS` publishes `GS` for General Sound and `NGS` for NeoGS, both in playback mode. A rule with `#GS` matches both.
A responding SD adapter publishes `NSD`, with a storage resident when a card and the external slot are available.
With the installer retained in RAM, NGSD checks the SD card and lets GS replace an ordinary storage driver.
Turning the card off allows the `|S` rules to bring the hard disk back.

## A driver of your own

Create a `mine` folder at the repository root and save this example as `mine/mine.asm`. It installs a small
storage stub and reports `ErrNoDisk` on every read or write. The relocation table adjusts the three jumps
when QC copies the resident.

```asm
        device noslot64k
        include "../driver.asm"
        org driver.FileAt
file
        db "QCD",0,driver.Storage
        dw fileEnd-file,resident-file
        db relocate_count
        assert $ == driver.FileAt+driver.FileHeader
install
        or a
        ret

        relocate_start
resident
        db #C9,0,0             ; Init, reserved
        db #C9,0,0             ; Shutdown
        jp start
        db #C9,0,0             ; Use
        jp noDisk              ; Read
        jp noDisk              ; Write
storageRow
        db "MIN","Mine  "
        assert $-storageRow == driver.RowLength
start
        ld c,0
        or a
        ret
noDisk
        ld a,driver.ErrNoDisk
        scf
        ret
        relocate_end
        relocate_table
fileEnd
        savebin "MINE",file,fileEnd-file
```

1. Run `just build` in the repository root to make `out/MINE`. Save the stub test below as `mine/mine_test.go`
   and run `just test -run '^TestMineStorage$' -v` to check the driver on a PC.
2. To see the drive-list entry in QC, copy `out/MINE` to `/SYS/QC/DRIVERS/MINE` and add `MINE:pen|S;My device`
   to `USER.INI` there. Replace `pen` with your machine tag. Restart QC on a configuration that loads drivers.
   The list shows `MI1 Mine` when the external slot is free. Opening it reports that no disk is available.
3. For a real device, replace the installer with a controller probe and implement the storage entries. `Start`
   can use HL's 512-byte scratch buffer. The resident must keep its own code and state together. Use a FAT
   volume on the device to test the filesystem path in QC.

Remove the rule from `USER.INI` and restart QC to release the external slot for the kit's hard disk driver.

For a machine driver see `hellom/hellom.asm` and `hellom/hellom_test.go`. For a one-shot or tagged driver see
`ramd/ramd.asm` or `gs/gs.asm` and their tests.

## Tests

`just test` builds the drivers and runs their tests. The first run downloads the `go.mod` dependencies unless they
are cached. For the shipped examples, run `just test -run '^Test(Storage|Resident|Machine)$' -v`. This also selects
the storage and machine tests of the kit. Tests here need no ROM files. The test host in `testkit/` models a
Spectrum 128 installing driver files and calling their entries, with models of ATA disks on NemoIDE and SMUC.

This is the complete test of the stub above.

```go
package mine

import (
	"testing"

	"qc/drivers/testkit"
)

func TestMineStorage(t *testing.T) {
	testkit.CheckStorage(t, testkit.Storage{
		File: testkit.File(t, "MINE"),
		Row:  testkit.Row{Tag: "MIN", Name: "Mine  "},
	})
}
```

`testkit.CheckStorage` is one set of checks for any storage driver:

- the header, the file's length and the storage row;
- installation at two addresses, relocation between calls on the stand, and refusal with no
  device, with no medium in it and, by a driver that looks at the tag, on another machine without reaching a port;
- `Use` before the first `Start`;
- `Start`, `Use`, `Read` and `Write` with the buffer in the main memory and in several pages at `#C000`, the blocks
  past the end and the errors of the device;
- the device taken out between two calls and after each access within a call, and a bus stuck at one value: every call
  ends, and none says that a wrong block is right;
- the memory page, the memory outside the driver, the stack's depth, SP, IX, IY, the second set of registers and the
  interrupts after each call.

To test transfers with a model of your controller, extend the stub test with `Plug`, `Blocks` and `Past`:

```go
package mine

import (
	"testing"

	"qc/drivers/testkit"
)

func TestStorage(t *testing.T) {
	testkit.CheckStorage(t, testkit.Storage{
		File: testkit.File(t, "MINE"),
		Row:  testkit.Row{Tag: "MIN", Name: "Mine  "},
		Plug: func(t testing.TB, host testkit.Host) testkit.Medium {
			return newMine(host)
		},
		Blocks: []uint32{0, 1, 255, 256, 0x12345},
		Past:   []uint32{0x12346},
	})
}
```

If the driver checks the machine itself, list its tags in `Machines`, 3 characters each (`"ETS"`). `Row` is the
driver's `storageRow`. `Plug` returns a model of the device, `newMine` here is yours to write: its ports (`In` and
`Out`), its blocks (`Block`), and `Attach`, which takes it out and puts it back. `testkit.NewATA` is a ready one,
and `nemo/nemo_test.go` shows it in use, with the device's errors in `Faults` and the controller left without its
medium in `Empty`. With no `Plug` the installation alone is checked, as in `hello/hello_test.go`. Run `just test
-run TestStorage -v` for the kit's `TestStorage` cases.

Give a driver tests of its own for what the set can't know: a device just powered, a slow one, an old one it doesn't
support.

`testkit.CheckMachine` checks machine installers with matching and foreign tags, short room, the highest startup
speed and any declared prerequisites. Supply the port traces you expect from the resident at both speeds.

Use `testkit.CheckTagged` with `TaggedCase` values for an expected tag, its storage flag and refusal cases. Use
`testkit.CheckOnce` with `OnceCase` values for the expected refusal or RAM-disk rediscovery result. Both check the
header, writes within the loaded file and stack, and preservation of IY, the shadow registers, page and interrupts.
The declared refusal cases have a limit of 350,000 T-states (0.1 seconds at 3.5 MHz). The tagged check also verifies
the three bytes returned through HL. See `gs/gs_test.go` for the mailbox model and `ramd/ramd_test.go` for refusal
cases. Test a one-shot installer's writes to dedicated RAM banks in a model of those banks.

## License

MIT, see `LICENSE`.
