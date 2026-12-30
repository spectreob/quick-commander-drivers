; SPDX-License-Identifier: MIT (see LICENSE)
;
; Read the boot sector and, for a partitioned disk, its four primary entries in order.
        macro ataVolumes
findVolumes
        ld bc,0
        ld d,b
        ld e,c
        ; HL is the sector after this unit's IDENTIFY buffer.
        call readSigned
        jr c,searchDone
        ret nz
        call bootFields
        jr nz,wholeDisk
        inc h
        ld l,#C6                ;first primary entry's LBA at offset 454
        push hl
        pop ix
nextPart
        ld a,(ix-4)
        or a
        jr z,skipPart
        ld e,(ix+0)
        ld d,(ix+1)
        ld c,(ix+2)
        ld b,(ix+3)
        ld hl,bootSector
        call readSigned
        jr nc,partSigned
        cp driver.ErrNoDisk
        jr z,searchDone        ;the unit stopped answering
partSigned
        jr nz,skipPart
        call bootFields
        jr z,skipPart
        ld l,(ix+4)
        ld h,(ix+5)
        sbc hl,de
        ld l,(ix+6)
        ld h,(ix+7)
        sbc hl,bc
        jr c,skipPart           ;the BPB's sector count exceeds the MBR entry's length
        push ix
        pop hl
        call recordVolume
        ret z                   ;both volumes found, or the slave is a mirror of the master
skipPart
        ld a,ixl
        add a,16
        ld ixl,a
        jr nc,nextPart
searchDone
        or 1
        ret
wholeDisk
        ld hl,secondVolume+1    ;LBA 0
        ; and on into recordVolume, without looking for partitions
        assert $ == recordVolume

; HL points to the volume's LBA. Z stops this disk's scan.
recordVolume
        ld de,firstVolume
        ld a,(de)
        rrca                    ;bit 0 of the first unit marks an unused entry
        jr c,saveVolume
        push hl
        inc de
        ld bc,4
        call equalBytes
        pop hl
        jr nz,saveSecond
        ld a,(firstVolume)
        ld c,a
        ld a,(drive)
        cp c
        jr z,searchDone         ;two entries on one disk point to the same partition
        push hl
        ld hl,masterID
        ld de,slaveID
        ld bc,1024              ;IDENTIFY followed by sector 0
        call equalBytes
        pop hl
        ret z
saveSecond
        ld de,secondVolume
saveVolume
        ld a,(drive)
        ld (de),a
        inc de
        ld bc,4
        ldir
        ld a,e
        xor low volumeEnd
        ret nz
        ld a,'2'
        ld (storageRow+2),a
        ret

equalBytes
        ld a,(de)
        cpi
        ret nz
        inc de
        jp pe,equalBytes
        ret

; Read a sector and test its signature. CF is reserved for an I/O failure.
readSigned
        push hl
        call read
        pop hl
        ret c
        inc h
        ld l,#FE
        ld a,(hl)
        xor #55
        ret nz
        inc l
        ld a,(hl)
        dec h
        xor #AA
        ret

; NZ: a FAT boot sector, with its size in BC:DE and carry clear.
bootFields
        ld l,12
        ld a,(hl)
        sub 2
        dec l
        or (hl)
        jr nz,rejectBoot
        ld l,13
        cp (hl)                 ;A is zero after checking the sector size
        ret z
        inc l
        ld a,(hl)
        inc l
        or (hl)
        ret z
        inc l
        ld a,(hl)
        dec a
        cp 2
        jr nc,rejectBoot
        ld bc,0
        ld l,19
        ld e,(hl)
        inc l
        ld d,(hl)
        ld a,d
        or e
        ret nz
        ld l,32
        ld e,(hl)
        inc l
        ld d,(hl)
        inc l
        ld c,(hl)
        inc l
        ld b,(hl)
        ld a,b
        or c
        or d
        or e
        ret
rejectBoot
        xor a
        ret
        endm

        macro ataScratch
masterID        equ #E200
slaveID         equ #F200
bootSector      equ #E600
        assert fileEnd <= masterID
        assert slaveID+1024 <= driver.FileAt+driver.FileMost
        endm
