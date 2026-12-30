; SPDX-License-Identifier: MIT

        device noslot64k
        include "../driver.asm"
        include "../machine.inc"
        org driver.FileAt
        module ramd

file
        db "QCD",0,driver.Once
        dw fileEnd-file
        db 0,0,0
        assert $ == driver.FileAt+driver.FileHeader

descriptor      equ #5CDD
romEntry        equ #3D13
romRead         equ #13
romVersionAt    equ #0370
cmosLock        equ #EFF7
cmosSelect      equ #DFF7
cmosData        equ #BFF7
virtualPort     equ #29AF
pagePort        equ #12AF       ;map W2 while executing the installer in W3
window          equ #8000
descriptorBank  equ #FE
residentBank    equ #FF
driveBit        equ 8
driveType       equ 5
ramFirst        equ #C0
romChecksum     equ #5190
trapRestart     equ #E7
sectorOut       equ #3FD1
sectorIn        equ #3FEC
writeDone       equ #3FCE
readDone        equ #3FE9
escape          equ #104F
markerOffset    equ #40

install
        ld (cmosClosed),a
        match_tag "E", "T", "S", refuse
        push ix
        pop hl
        ld a,h
        or l
        jr z,refuse
        ld a,i
        jp pe,interruptsKnown
        ld a,i
interruptsKnown
        di
        push af
        ex af,af'
        push af
        ex af,af'
        exx
        push bc
        push de
        push hl
        exx
        call run
        exx
        pop hl
        pop de
        pop bc
        exx
        pop hl
        ex af,af'
        push hl
        pop af
        ex af,af'
        push af
        pop hl
        pop af
        jp po,interruptsBack
        ei
interruptsBack
        push hl
        pop af
        ret
refuse
        scf
        ret

run
        call cmosRead
        ld (previousCmos),a
        cp #FF
        jr z,refuse
        ld bc,pagePort
        in a,(c)
        ld (savedPage),a
        ld a,descriptorBank
        out (c),a
        ld hl,window+#10
        ld de,signature
        ld b,signatureEnd-signature
        call matches
        jr nz,checkEmpty
        ld a,(window+11)
        cp driveType
        jr nz,checkWc
        ld a,(previousCmos)
        and driveBit
        jr z,occupied
        call restorePage
        xor a                   ;the existing disk is already visible to the host
        ret
; Wild Commander's virtual drives without a RAM disk: its handler serves a drive of type 5 from the same banks, so D
; is added to them. A RAM disk on another letter would share these banks.
checkWc
        inc a
        jr nz,occupied          ;D is another image's
        ld hl,window+8
        ld a,driveType
        ld b,3
wcDrive
        cp (hl)
        jr z,occupied
        inc hl
        djnz wcDrive
        ld a,(previousCmos)
        and driveBit
        jr nz,occupied
        ld bc,pagePort
        ld a,residentBank
        out (c),a
        ld hl,(window+1)
        ld de,#0890
        call wcSame
        ld hl,(window+9)
        ld de,#0C8B
        call z,wcSame
        ld hl,(window+#21)
        ld de,#0897
        call z,wcSame
        jr nz,occupied
        call restorePage
        call checkRom
        scf
        ret nz
        call formatDisk
        ld a,descriptorBank
        out (c),a
        ld a,driveType
        ld (window+11),a
        call restorePage
        jr publish
wcSame
        or a
        sbc hl,de
        ret
occupied
        call restorePage
        scf
        ret
checkEmpty
        ld a,(previousCmos)
        and #0F
        jr nz,occupied
        call emptyBank
        jr nz,occupied
        ld bc,pagePort
        ld a,residentBank
        out (c),a
        call emptyBank
        jr nz,occupied
        call restorePage
        call checkRom
        scf
        ret nz
        call makeDisk
publish
        ld a,(previousCmos)
        or driveBit
        push af
        call cmosWrite
        pop af
        and #0F                 ;the virtual drives, those that were there too
        ld bc,virtualPort
        out (c),a
        ld a,1                   ;the host should refresh the RAM disk and its page map
        or a
        ret
restorePage
        ld bc,pagePort
        ld a,(savedPage)
        out (c),a
        ret

; formatDisk writes D's empty catalogue. Out: BC = pagePort.
formatDisk
        ld bc,pagePort
        ld a,ramFirst
        out (c),a
        ld bc,#1000-1
        call clear
        ld hl,systemSector
        ld de,window+#8E1
        ld bc,systemSectorEnd-systemSector
        ldir
        ld bc,pagePort
        ret

makeDisk
        call formatDisk
        ld a,residentBank
        out (c),a
        ld a,#C3                ;JP dispatch at the vDOS restart
        ld (window+#20),a
        ld hl,dispatch
        ld (window+#21),hl
        ld hl,#EDFB             ;EI; RETI at the standard interrupt vector
        ld (window+#38),hl
        ld a,#4D
        ld (window+#3A),a
        ld hl,residentImage
        ld de,window+dispatch
        ld bc,residentSize
        ldir
        ld hl,sitesImage
        ld b,siteCount
trapNext
        ld e,(hl)
        inc hl
        ld d,(hl)
        inc hl
        inc hl
        inc hl
        inc de
        inc de
        set 7,d
        ld a,trapRestart
        ld (de),a
        djnz trapNext
        ld hl,escapeImage
        ld de,window+escape-1
        ld bc,4
        ldir
        ld hl,marker
        ld de,window+markerOffset
        ld bc,markerEnd-marker
        ldir
        ld bc,pagePort
        ld a,descriptorBank
        out (c),a
        ld bc,#4000-1
        call clear
        ld hl,window+8
        ld (hl),#FF
        inc hl
        ld (hl),#FF
        inc hl
        ld (hl),#FF
        inc hl
        ld (hl),driveType
        ld hl,signature
        ld de,window+#10
        ld bc,signatureEnd-signature
        ldir
        jp restorePage

systemSector
        db 0,1,#16,0
        dw 159*16
        db #10,0,0
        ds 9," "
        db 0,0,"RAM     "
systemSectorEnd
signature
        db 0,"vTR-DOS MDLn2!",0
signatureEnd
marker
        db "TS-RAMD",1
markerEnd
savedPage
        db 0
previousCmos
        db 0
cmosClosed
        db 0
savedDescriptor
        ds 16,0
escapeImage
        ei
        out (#1F),a
        ret

matches
        ld a,(de)
        cp (hl)
        ret nz
        inc de
        inc hl
        djnz matches
        ret

; Refuse a bank that holds anything other than all zeros or all #FF.
emptyBank
        ld hl,window
        ld d,(hl)
        ld a,d
        inc a
        jr z,emptyNext
        dec a
        ret nz
emptyNext
        ld a,(hl)
        cp d
        ret nz
        inc hl
        bit 6,h
        jr z,emptyNext
        xor a
        ret

clear
        ld hl,window
        ld de,window+1
        ld (hl),0
        ldir
        ret

; checkRom validates the full ROM, including all intervening instructions: Z it is TR-DOS 5.04T. Its version text is
; compared first, so another one is refused at once.
checkRom
        di
        ld hl,descriptor
        ld de,savedDescriptor
        ld bc,16
        ldir
        ld hl,romVersionAt
        call romBlock
        ld hl,descriptor
        ld de,romVersion
        ld b,romVersionEnd-romVersion
        call matches
        jr nz,romChecked
        call buildCrcTables
        ld hl,0
        ld de,#FFFF
checksumBlock
        push de
        call romBlock
        pop de
        push hl
        ld hl,descriptor
        ld b,16
checksumByte
        ld a,(hl)
        inc hl
        push hl
        xor d
        ld l,a
        ld h,high crcHigh
        ld a,(hl)
        xor e
        ld d,a
        inc h
        ld e,(hl)
        pop hl
        djnz checksumByte
        pop hl
        ld bc,16
        add hl,bc
        bit 6,h
        jr z,checksumBlock
        ld hl,romChecksum
        or a
        sbc hl,de
romChecked
        ld hl,savedDescriptor
        ld de,descriptor
        ld bc,16
        ldir                    ;(Z kept)
        ret
romVersion
        db "5.04T"
romVersionEnd

; romBlock copies 16 bytes of the ROM from HL to descriptor. The standard ROM does it without a disk-controller access.
; Keeps HL.
romBlock
        push hl
        push ix
        push iy
        ld c,romRead
        call romEntry
        di
        pop iy
        pop ix
        pop hl
        ret

cmosRead
        call cmosOpen
        ld bc,cmosData
        in a,(c)
        push af
        call cmosClose
        pop af
        ret
cmosWrite
        push af
        call cmosOpen
        ld bc,cmosData
        pop af
        out (c),a
cmosClose
        ld bc,cmosLock
        ld a,(cmosClosed)
        out (c),a
        ret
cmosOpen
        ld bc,cmosLock
        ld a,(cmosClosed)
        set 7,a
        out (c),a
        ld bc,cmosSelect
        ld a,#B0
        out (c),a
        ret

        include "resident.asm"
sitesImage equ residentImage+romSites-dispatch


; Build the two lookup tables in the rest of the installer's staging area.
buildCrcTables
        ld hl,crcHigh
crcIndex
        ld d,l
        ld e,0
        ld b,8
crcBit
        sla e
        rl d
        jr nc,crcNextBit
        ld a,e
        xor #21
        ld e,a
        ld a,d
        xor #10
        ld d,a
crcNextBit
        djnz crcBit
        ld (hl),d
        inc h
        ld (hl),e
        dec h
        inc l
        jr nz,crcIndex
        ret

crcHigh equ (fileEnd+#FF)&#FF00
crcLow  equ crcHigh+#100
        assert crcLow+#100 <= driver.FileAt+driver.FileMost

fileEnd
        assert fileEnd-file <= 10*256
        savebin "RAMD",file,fileEnd-file
        endmodule
