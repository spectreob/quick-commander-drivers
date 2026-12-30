; SPDX-License-Identifier: MIT (see LICENSE)
;
; A hard disk on NemoIDE.
        device noslot64k
        include "../driver.asm"
        ifdef ATA_SHORT
        define ATA_SINGLE
        endif
        include "../ata.inc"
        ifndef ATA_SINGLE
        define ATA_NEMO_LBA
        include "../ata-volumes.inc"
        endif
        org driver.FileAt

        module nemo

data            equ #FF10
headPort        equ #FFD0
status          equ #FFF0

file
        db "QCD",0,driver.Storage
        dw fileEnd-file,resident-file
        db relocate_count
        assert $ == driver.FileAt+driver.FileHeader
; The rules name the machines the board is made for. CF: no board, or no disk on it.
install
        ataProbe guarded
; On some of them the ULA answers on the board's even ports without it. The ports' high byte selects no row of keys, so
; D4:D0 are all ones on an idle keyboard. Check an address latch before issuing IDENTIFY. The one-volume
; build checks two address latches.
guarded
        ifdef ATA_SINGLE
        call getStatus
        and #8F
        cp #80
        ret z                   ;(NC) busy, a disk spinning up
        call putHead
        call getStatus
        cpl
        and #1F
        jr z,notBoard
        ld bc,#FF70             ;LBA low
        ld a,#55
        out (c),a
        ld c,#90                ;LBA mid
        cpl
        out (c),a
        in a,(c)
        cp #AA
        jr nz,notBoard
        ld c,#70
        in a,(c)
        cp #55
        jr z,ataUnit
        else
        call getStatus
        and #8F
        cp #80
        jr nz,guardSelect
        or a                    ;(NC, NZ) busy
        ret
guardSelect
        call putHead
        call getStatus
        ld d,a                  ;keep the selected unit's status across the latch check
        inc a
        and #1F
        jr z,notBoard           ;the ULA responds on these ports with bits 4..0 set
        ld c,#70
        out (c),c
        in a,(c)
        cp c
        ld a,d
        jr z,ataUnit
        endif
notBoard
        xor a
        out (#FE),a             ;the host's black border and the quiet speaker again
        scf
        ret
        ataUnit
        ifndef ATA_SINGLE
        ataVolumes
        endif

        relocate_start
resident
        ataResident
storageRow
        db "HDD","Nemo  "
        assert $-storageRow == driver.RowLength
        ataDisk

        ifdef ATA_SINGLE
getStatus
        ld bc,status
        in a,(c)
        ret
        ifdef ATA_SINGLE
putRegister
        ld b,high data
        ld c,e
        rrc c
        rrc c
        rrc c
        set 4,c
        out (c),a
        ret
        endif
        endif
getWords
        ld bc,data
        ld d,0
        ifdef ATA_SINGLE
readWord
        in a,(c)
        ld (hl),a
        inc hl
        inc c
        in a,(c)
        ld (hl),a
        inc hl
        dec c
        dec d
        jr nz,readWord
        ret
        else
readWord
        ini
        inc b
        inc c
        ini
        inc b
        dec c
        dec d
        jr nz,readWord
        ret
        endif
putWords
        ld bc,data+1
        ld d,0
writeWord
        inc hl
        ld a,(hl)
        out (c),a
        dec hl
        dec c
        ld a,(hl)
        out (c),a
        inc c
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
        assert fileEnd-file <= 768
        ataScratch
        endif

        endmodule
        savebin "NEMO",nemo.file,nemo.fileEnd-nemo.file
