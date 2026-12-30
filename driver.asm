; SPDX-License-Identifier: MIT (see LICENSE)
;
; Quick Commander's storage, machine, one-shot and tagged drivers.
;
; A storage driver gives QC a device of blocks of 512 bytes: an SD card, a USB stick, a hard disk. It knows the device
; and its blocks: ports, commands, errors and any offsets for two volumes. QC reads the FAT, folders and files.
;
; The storage resident begins with six entry slots of three bytes each. A slot contains a JP into the resident, or a
; RET with two padding bytes where nothing is done. QC can copy the slots before using them.
;
;   Init    kept for the driver put in memory: a RET, QC 4.30 doesn't call it
;   Shutdown QC is about to start a program or to leave for TR-DOS: the device goes back to what other programs expect
;           of it (a sound board to its firmware). No parameters, nothing returned. It takes a tenth of a second at most
;           and does not wait for the device to be ready. The device may stop answering the other entries until it is
;           installed again. A RET where nothing is to be done
;   Start   starts the volume selected by A. HL points to a 512-byte scratch buffer.
;           Out: C is the volume's byte, passed back to Use (for example the SD card's addressing mode).
;   Use     selects the volume by A and receives its byte from Start in C. QC calls it before reading or writing a
;           different volume. Before the first Start, A still selects the volume and C may be any value.
;           Use only remembers the selection. A driver that needs neither A nor C has a RET here.
;   Read    block BC:DE (B the top byte) read to HL, 512 bytes
;   Write   block BC:DE written from HL, 512 bytes
;
; Start, Read and Write return CF = 0, or CF = 1 and one error in A (Err*).
; They and Shutdown may spoil AF, BC, DE and HL; Use keeps all but AF. IX, IY and the second set of registers stay as
; they are.
; Interrupts may be enabled in any mode on entry. Keep their mode, I and enable state. A call may turn them off
; meanwhile.
;
; A storage entry has StackRoom bytes under its return address, including its own calls and any TR-DOS gateway use.
; The interrupt handler's stack is separate from this allowance.
;
; HL may be anywhere in the memory as it is at the call, #C000-#FFFF included: the driver moves the bytes and changes no
; memory page. A driver may be started again at any time. Its device may be taken out, and another one put in, between
; any two calls or within one, so every wait has an end: a call returns within 30 seconds whatever the device does.
;
; After an error QC may go on with no Start: with a volume found before, it reads that volume's first block as the
; device is, and calls Start only if that fails. So Read and Write on a device just put in, not started yet, return an
; error or do their work, never CF = 0 with wrong bytes.
;
; The driver's resident lies in the main memory below #C000, at an address QC chooses. QC copies it there from the
; loaded file and adjusts up to 255 address words in its code and data. Each table entry is the address of a word in
; the resident as assembled at FileAt. The word at that address is adjusted by the resident's move. Use sjasmplus's
; relocate_start, relocate_end, relocate_table and relocate_count as in hello. Startup work stays in the installer.
; QC reuses the loaded file's memory. Each word to adjust belongs entirely to the resident. Keep all resident
; code and data independent of the installer.
;
; Keep per-volume state in Start's byte. Use gets it back when QC switches volumes or reloads a device's entries.
; QC 4.30 keeps an external resident in its slot until restart or, for tagged storage, a tagged rescan.
        module driver

; QCD v0 is loaded at FileAt. Bytes 0–2 are "QCD" and byte 3 is the version. Byte 4 gives the kind: 0 storage,
; 1 machine, 2 one-shot, 3 tagged. Bytes 5–6 give the full file size, from FileLeast to FileMost with the header. In a
; storage and a tagged driver with storage, bytes 7–8 are the resident's offset in the file and byte 9 the number of
; words to adjust. The resident ends at the address table. The table uses two bytes per entry and ends the file.
; Header words and table entries are little-endian. A tag-only file can leave bytes 7–9 zero, as machine and one-shot
; files do. A tagged driver that sometimes offers storage includes its resident even on a call that only returns a tag.
; The entry at FileAt+FileHeader receives DE = pointer to the machine's three-byte tag and IX = TR-DOS ROM gateway. If
; IX is nonzero, CALL the routine at IX with HL = the ROM routine address. The ROM receives the registers as supplied
; and returns to the instruction after the CALL. IX = 0 means the TR-DOS ROM is unavailable. The resident may keep IX's
; address and call it.
; The tags, padded with spaces: ZX (48K, 128K and others with nothing known about them), PEN (Pentagon), SCO (Scorpion),
; GMX (Scorpion with the GMX board), PRO (Profi), ATM (ATM Turbo), EBC (ZX Evolution, BaseConf), ETS (TS-Conf).
; Installers may clobber AF, BC, DE, HL and IX. Preserve SP, IY, the shadow registers, the mapped page and
; the interrupt mode, I and enable state. Only use the declared inputs and results for each installer kind.
; A storage installer runs at the start of QC or when requested by a rule for S. Report an absent controller within a
; tenth of a second. A controller known to have no medium is refused too. The rule names the supported machines.
; Use the tag in the installer if the probe differs between them.
; The installer may write its stack and the load area from FileAt to FileAt+FileMost (exclusive). The bytes past the
; file are scratch. It records the result in the resident inside the file before QC copies it.
; CF clear: install the resident. CF set: no device.
; QC skips storage installers while the external slot is occupied or unavailable. It refuses a resident that does not
; fit and continues with subsequent rules. The room depends on the loaded system, 360 bytes at least.
; The storage row lies right after the six entries: a three-byte tag and a six-byte name, both padded with spaces. The
; tag's first two characters and 1 name the first volume (HDD gives HD1). A third character of '2' advertises two
; volumes (HD2 gives HD1 and HD2). The installer sets this character in the resident inside the file.
; For external storage, Start and Use take A = 0 for the first volume and A <> 0 for the second (3 in QC 4.30).
; On a two-volume device block 0 of each volume is its FAT boot sector. The driver selects the device and adds the
; volume's start to each block number. On a one-volume device, A is 0 and block 0 is the device's sector 0.
; The list shows the whole name, the panel its first four characters beside the volume's FAT kind.
;
; A machine installer puts its resident in its place itself: HL is the place, always the same one. DE and IX are as
; above. C is the room (MachineRoom), B the startup speed (0 = 3.5 MHz,
; 1 = 7 MHz, 2 = 14 MHz). A holds the saved GMX #7EFD value in bits 7-3 and bit 0 (1 = detected), 0 there on other
; machines, and MaySwitch: 1 if the user lets QC change the speed (Quick Setup's "Turbo control"), 0 if not. With 0
; the driver is still wanted for A = 2: its entry keeps the startup speed whatever A is. A driver with nothing but the
; speed refuses then. Bit 1 is QC's.
; It is called at the startup speed. On success (CF clear), HL's destination holds one entry with no storage row.
; On refusal (CF set), the destination stays as it was. Refuse an unsupported tag before touching any ports, then a
; missing prerequisite. The entry takes A = 0 for startup speed and A = 1 for highest speed, both preserving the
; current video mode, and A = 2 for startup speed with
; the Spectrum's screen: QC calls it before a question on a disk error, when a plugin may have its graphics on. GMX,
; TS-Conf and BaseConf need a separate A = 2 when QC can use their extended video. A speed-only entry may do the same
; as A = 0.
; A = 3 selects 3.5 MHz and preserves the current video mode.
; The entry may spoil AF, BC and HL. Preserve DE, IX, IY, SP, the shadow registers, paging, IM, I and interrupt state.
; For ATM/EBC video the host's live #77 shadow is one byte at destination + C. Update it when writing #77.
; A one-shot installer runs at startup independently of Turbo control and the resident slots. It gets DE and IX
; as above and A = the host's current #EFF7 setting for CMOS. On return
; CF set means refusal. CF clear and A = 0 mean no RAM ownership change. CF clear and A = 1 ask the host to
; rediscover the RAM disk and refresh its page map. RAMD initializes TS-Conf's firmware RAM disk with TR-DOS 5.04T.
;
; A tagged installer runs at startup or on a plugin rescan. DE and IX are as for storage. CF clear: HL points to a
; three-byte tag in the file, padded with trailing spaces, and A tells whether there is a storage too: 0 no, 1 offer
; the resident. QC publishes either result even if the storage slot is occupied or the resident does not fit.
; Return BC = #FFFF (C = NoRow) for no drive-list row, or C = OffNumber for a device that is off. Key B then runs
; the plugin that turns it on, by its rule in the plugins' INI.
; Tag detection must not reset or change the device's operating mode. The one exception: a program of another file
; manager left in the device may be replaced by the driver's own, as GS does with an SD adapter that cannot confirm a
; write. If that fails, put the device back into its usual mode. QC publishes one tag, from the last successful
; tagged installer. This can be different from the driver that owns the storage slot. On a plugin rescan QC clears the
; tag and releases the previous tagged storage before running the tagged rules again. Tags contain one to three
; uppercase ASCII letters or digits. Plugin rule tags ATM, ETS, ESX and GMX have built-in meanings.
Storage         equ 0
Machine         equ 1
Once            equ 2
Tagged          equ 3
MachineRoom     equ 46
MaySwitch       equ 4               ;a machine installer's A: the speed may be changed
TurboExact      equ 3
NoRow           equ #FF             ;a tagged installer's C, and B with it: BC = #FFFF
OffNumber       equ 32
FileAt          equ #DD00
FileLength      equ 5               ;the file's bytes, a word
FileResident    equ 7               ;the resident's offset in the file, a word
FileWords       equ 9               ;the words to adjust in it, a byte
FileHeader      equ 10
FileLeast       equ 13              ;the file's bytes: QC reads so many first
FileMost        equ #2300           ;the file ends in the memory

StackRoom       equ 64              ;for a call, under its return address

; The entries' places
Init            equ 0
Shutdown        equ 3
Start           equ 6
Use             equ 9
Read            equ 12
Write           equ 15
End             equ 18              ;past them: what the driver adds of its own

; The storage row's display name: QC shows it on the panel with the volume's FAT kind.
RowName         equ 3
RowNameLength   equ 6
RowLength       equ 9
        assert RowLength == RowName+RowNameLength

; The errors
ErrMedia        equ 1               ;Start: the device answers, but QC can't use it: no 512-byte blocks
ErrNoDisk       equ 2               ;no device, or no answer in time: "No Disk."
ErrCard         equ 4               ;the device answers with an error, a block past its end among them: "Card error."
ErrProtected    equ #40             ;Write: the device is write protected

BlockSize       equ 512

        endmodule
