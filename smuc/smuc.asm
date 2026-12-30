; SPDX-License-Identifier: MIT (see LICENSE)
;
; A hard disk on SMUC, a board of Scorpion's bus. Its ports are reached from the TR-DOS ROM alone.
        device noslot64k
        include "../driver.asm"
        ifdef ATA_SHORT
        define ATA_SINGLE
        endif
        include "../ata.inc"
        ifndef ATA_SINGLE
        include "../ata-volumes.inc"
        endif
        org driver.FileAt

        module smuc

data            equ #F8BE
dataHigh        equ #D8BE
headPort        equ #FEBE
status          equ #FFBE
version         equ #5FBA
romOut          equ #3FF0               ;the ROM's OUT (C),A: RET
romIn           equ #3FF3               ;its IN A,(C): RET

file
        db "QCD",0,driver.Storage
        dw fileEnd-file,resident-file
        db relocate_count
        assert $ == driver.FileAt+driver.FileHeader
; IX is the gateway to the TR-DOS ROM. The board's ports are touched only after checking that the ROM has the two pieces
; they need. CF: it has not, no board, or no disk on it.
install
        ld (romGate),ix
        ld hl,(romGate)
        ld a,h
        or l
        jr z,refused
        ld de,romBytes
        ld bc,6
        push de
        call copyRom
        pop de
        ld hl,wanted
        ld b,6
compareRom
        ld a,(de)
        inc de
        cp (hl)
        jr nz,refused
        inc hl
        djnz compareRom
        ld bc,version
        call ioIn
        ; ProfROM decodes D7:D5 as the version, with D3 wired as another low bit.
        and #E8
        cp #40
        jr z,board
        or a
        jr z,refused
        and #C0
        jr nz,refused
board
        ataProbe look
refused
        scf
        ret
copyRom
        ld hl,#28EF             ;LDIR; RET
        push hl
        ld hl,romOut
        push hl
        ld hl,#1D79             ;POP HL; RET
        jp (ix)
romBytes
        ds 6
wanted
        db #ED,#79,#C9,#ED,#78,#C9
look
        call ataStatus
        jr c,selectUnit            ;an empty master must not hide a connected slave
        ret m                   ;(NC) busy with the disk selected before: Start sees which one it is
selectUnit
        call putHead
        ataUnit
        ifndef ATA_SINGLE
        ataVolumes
        endif

        relocate_start
resident
        ataResident
storageRow
        db "HDD","SMUC  "
        assert $-storageRow == driver.RowLength
        ataDisk

        ifdef ATA_SINGLE
getStatus
        ld bc,status
        jr ioIn
putRegister
        push af
        ld a,e
        or high data
        ld b,a
        ld c,low data
        pop af
        jr ioOut
        endif
ioOutNext
        inc b
ioOut
        push hl
        ld hl,romOut
        jr romCall
ioIn
        push hl
        ld hl,romIn
romCall
romGate equ $+1
        call 0
        pop hl
        ret
; The data's and the registers' ports have one low byte: C has it after a status read.
        assert low data == low status && low dataHigh == low status && low headPort == low status
getWords
        ld d,0
readWord
        ld b,high data
        call ioIn
        ld (hl),a
        inc hl
        ld b,high dataHigh
        call ioIn
        ld (hl),a
        inc hl
        dec d
        jr nz,readWord
        ret
putWords
        ld d,0
writeWord
        inc hl
        ld a,(hl)
        ld b,high dataHigh
        call ioOut
        dec hl
        ld a,(hl)
        ld b,high data
        call ioOut
        inc hl
        inc hl
        dec d
        jr nz,writeWord
        ret
residentEnd
        relocate_end
        relocate_table
        assert relocate_count < 256
fileEnd
        ifndef ATA_SINGLE
        assert residentEnd-resident <= 360 ;the room QC keeps at least
        assert fileEnd-file <= 1024
        ataScratch
        endif

        endmodule
        savebin "SMUC",smuc.file,smuc.fileEnd-smuc.file
