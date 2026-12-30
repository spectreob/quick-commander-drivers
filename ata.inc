; SPDX-License-Identifier: MIT (see LICENSE)
;
; What the drivers of ATA disks have in common: 512-byte sectors, LBA28 and up to two volumes.
; Read and Write take BC:DE = LBA, HL = the caller's buffer (any page mapped now). CF + A report a block's error.
; A board's file gives the ways to its ports:
;   getStatus     A = the status register. Spoils F, BC.
;   putRegister   the task file's register E := A. Keeps DE, HL.
;   getWords      256 words from the data register to HL, HL past them
;   putWords      256 words to it from HL, HL past them

; The installer checks Master first. Only the two-volume build looks for FAT and uses Slave to fill any free slot.
; firstLook is board-specific and goes on to ataUnit. CF means absent. In the two-volume build it returns NC, Z and
; HL past the IDENTIFY buffer after the disk's answer, however long it took, or NC, NZ if the disk stays busy.
        macro ataProbe firstLook
        call firstLook
        ifdef ATA_SINGLE
        ret nc
        ld a,#F0
        ld (drive),a
        jp firstLook
        else
        jr c,probeSlave
        ret nz                  ;the master is still spinning up
        call findVolumes
        jr z,installed
probeSlave
        ld a,#F1
        jr nc,selectSlave
        ld (firstVolume),a      ;the slave is also the fallback if it has no FAT volume
selectSlave
        dec a
        ld (drive),a
        call firstLook
        jr nc,scanSlave
        ld a,(firstVolume)
        bit 4,a
        ret nz                  ;neither unit answered
        jr finishProbe
scanSlave
        call z,findVolumes
finishProbe
        ld a,(secondVolume)
        or a
        jr nz,installed
        sbc hl,hl               ;carry is clear from the zero second unit
        ld (firstVolume+1),hl
        ld (firstVolume+3),hl
installed
        xor a
        jp use
        endif
        endm

; The unit selected is a disk (NC) or not (CF). A status alone doesn't tell: a slave may answer for an absent master, a
; bus with no disk may read as #7F. A disk is what gives its data to IDENTIFY; one busy before the command is taken as
; it is. ATA_SHORT, for a program short of room: the status alone.
        macro ataCommand
        ifdef ATA_NEMO_LBA
        ld c,low status         ;B is #FF from status or the LBA task file
        out (c),a
        else
        ld b,high status        ;C is the status port's low byte
        call ioOut
        endif
        endm

        macro ataUnit
        ifdef ATA_SINGLE
ataUnit
        ifndef ATA_SHORT
        call ataStatus
        ret c
        ret m                   ;(NC)
        ld a,#EC
        ld e,7                  ;the polls of a disk with nothing to say, too: BSY or DRQ comes within one
        call putRegister
        ld hl,20000             ;those of a busy one, 20 s at 3.5 MHz: a disk asleep may start its motor
ataAnswer
        call ataStatus
        ret c
        jp m,ataBusy
        and #29
        jr z,ataSilent
        sub #08
        scf
        ret nz                  ;ERR or DF
        ld e,a                  ;DRQ: the data is read out, else Start would wait for this command's end
ataWord
        ld hl,ataDropped
        ld bc,data
        ld d,1
        call readWord
        dec e
        jr nz,ataWord
        call getStatus
        and #08
        ret z
        scf
        ret
ataSilent
        dec e
        jr nz,ataAnswer
        scf
        ret
ataBusy
        djnz $                  ;B is #FF, the status port's high byte
        dec hl
        ld a,h
        or l
        jr nz,ataAnswer
        ret                     ;(NC) there is a disk, Start tells the rest
ataDropped
        dw 0
        endif
; A = the status, M: busy. CF: nothing on the bus, #FF or 0.
ataStatus
        call getStatus
        inc a
        cp 2
        dec a
        ret
        assert high status == #FF
        else
ataUnit
        ifndef ATA_NEMO_LBA
        call ataStatus
        ret c
        endif
        bit 3,a
        scf
        ret nz                  ;do not issue a command while a data phase is pending
        or a
        ret m
        ld a,#EC
        ataCommand
        ld de,#48F9             ;IDENTIFY during installation: refuse a silent unit immediately
        call await
        jr nc,identifyReady
        call ataStatus
        ret m                   ;timed out while busy, keep the unit for Start
        scf
        ret
identifyReady
        ld a,(drive)
        or 2
        ld h,a
        ld l,0                  ;IDENTIFY for master at #E200, slave at #F200
        call getWords           ;HL now points to the buffer for sector 0
        xor a
        ret
        endif
        endm

        macro ataResident
        db #C9,0,0
        db #C9,0,0
        jp start
        ifdef ATA_SINGLE
        db #C9,0,0              ;Use: one disk, no byte needed
        else
        jp use
        endif
        jp read
        jp write
        assert $-resident == driver.End
        endm

        macro ataDisk
        ifndef ATA_SINGLE
use
        push hl
        ld hl,firstVolume
        or a
        jr z,volumeSelected
        ld hl,secondVolume
volumeSelected
        ld a,(hl)
        and #F0
        ld (drive),a
        inc hl
        ld (offset),hl
        pop hl
        ret
firstVolume
        db #E1
        dd 0
secondVolume
        db 0
        dd 0
volumeEnd
        endif
read
        ld a,#20
        jr exchange
write
        ld a,#30
exchange
        push af
        ifndef ATA_SINGLE
        push hl
offset equ $+1
        ld hl,secondVolume+1   ;zero during the search, set by Use after installation
        ld a,e
        add a,(hl)
        ld e,a
        inc hl
        ld a,d
        adc a,(hl)
        ld d,a
        inc hl
        ld a,c
        adc a,(hl)
        ld c,a
        inc hl
        ld a,b
        adc a,(hl)
        ld b,a
        pop hl
        rra                     ;the carry and high nibble both mean overflow of LBA28
        and #F8
        else
        ld a,b
        and #F0
        endif
        jr nz,badLba
        push hl
        push bc
        push de
        ifdef ATA_NEMO_LBA
        ld a,b                 ;select writes the LBA's head nibble together with the device number
        endif
        call select
        pop de
        pop hl                  ;HL = high word of LBA.
        jr c,exchangeRefused
        ifdef ATA_SINGLE
        push hl
        ex de,hl
        ld e,3
        ld a,l
        call putRegister
        inc e
        ld a,h
        call putRegister
        pop hl
        inc e
        ld a,l
        call putRegister
        ; Select already wrote the drive/head register. Update its LBA nibble.
        ld a,(drive)
        or h
        inc e
        call putRegister
        ld e,2
        ld a,1
        call putRegister
        else
        ifdef ATA_NEMO_LBA
        ld c,#70                ;B is #FF from status, LBA28's high nibble is already in Device
        out (c),e
        ld c,#90
        out (c),d
        ld c,#B0
        out (c),l
        ld c,#50
        ld a,1
        out (c),a
        else
        ld b,#FA                ;C is status's: one block, its number, the head with the unit
        ld a,1
        call ioOut
        ld a,e
        call ioOutNext
        ld a,d
        call ioOutNext
        ld a,l
        call ioOutNext
        ld a,(drive)
        or h
        call ioOutNext
        endif
        endif
        pop hl                  ;data buffer
        pop af
        push af
        call beginData
        ifdef ATA_SINGLE
        jr c,dataRefused
        pop af
        bit 4,a
        jr nz,writeData
        call getWords
        jr complete
writeData
        call putWords
        else
        pop de
        ret c
        bit 4,d                 ;C stays the status port's low byte
        jr z,receive
        call putWords
        jr complete
receive
        call getWords
        endif
complete
        ifdef ATA_SINGLE
        ld d,#40                ;command complete: DRDY, no DRQ, no ERR/DF
        else
        ld de,#40E9
        endif
        jr await
exchangeRefused
        pop hl
dataRefused
        pop de                  ;saved command, keep the error
        ret
badLba
        pop af
cardError
        ld a,driver.ErrCard
        db #01                  ;LD BC,nn over the next instruction
noDisk
        ld a,driver.ErrNoDisk
        scf
        ret

        ifdef ATA_SINGLE
select
        ld d,#A0                ;previous device may be absent, or retain ERR/DF from a command
        call await
        ret c
        call putHead
        ld d,#60                ;new device ready, previous command's error bits may still be set
        jr await
        endif
putHead
        ifdef ATA_NEMO_LBA
        xor a
putLbaHead
        endif
drive equ $+1
        ifdef ATA_NEMO_LBA
        or #E0                  ;the master, #F0 the slave: the installer's
        ld c,low headPort       ;B is #FF from the status port
        out (c),a
        ret
        else
        ld a,#E0
        ifdef ATA_SINGLE
        ld e,6
        jp putRegister
        else
        ld b,high headPort      ;C is the status port's low byte
        jp ioOut
        endif
        endif

beginData
        ifdef ATA_SINGLE
        ld e,7
        call putRegister
        else
        ataCommand
        endif
        push hl
        ifdef ATA_SINGLE
        ld d,#48                ;DRDY and DRQ, or the new command's error
        else
        ld de,#48C8
        endif
        call await
        pop hl
        ret

        ifndef ATA_SINGLE
ataStatus
getStatus
        ld bc,status
        ifdef ATA_NEMO_LBA
        in a,(c)
        else
        call ioIn
        endif
        cp #7F                  ;also seen on an empty ATA bus
        scf
        ret z
        inc a
        cp 2
        dec a
        ret
        endif

; D: wanted DRDY and DRQ, bit 5 allows old ERR/DF, bit 7 allows a floating bus before device selection.
; Bounded even if BSY never drops: 26 to 29 s at 3.5 MHz, 7 s at 14. As long as a driver may take: a sleeping disk that
; answers later keeps its DRQ, and select waits for that in vain till a reset.
; A zero or all-ones status during a command loses the device.
        ifdef ATA_SINGLE
await
        ld hl,0
poll
        call getStatus
        inc a
        jr z,floating
        dec a
        jr z,floating
        bit 7,a
        jr nz,again
        ld e,a
        and d
        and #08
        ret nz                  ;the data is due, with an error too: complete tells it once they are moved
        ld a,e
        bit 5,d
        jr nz,checkPhase
        and #21
        jr nz,cardError
        ld a,e
checkPhase
        bit 7,d
        jr z,checkReady
        and #08
        jr phase
checkReady
        xor d
        and #48
phase
        ret z
again
        dec hl
        ld a,h
        cp #24
        jr c,noDisk
        cpl
        ld b,a                  ;0 at first: a pause that grows, a sleeping disk takes seconds to spin up
        inc b
        djnz $
        jr poll
floating
        bit 7,d
        jr z,noDisk
        or a
        ret

        else
select
        ifdef ATA_NEMO_LBA
        push af
        endif
        ld de,#0088             ;before selection even a floating bus is allowed
        call await
        ifdef ATA_NEMO_LBA
        pop hl
        ret c
        ld a,h
        call putLbaHead
        else
        ret c
        call putHead
        endif
        ld de,#40C8             ;ready, ignoring the previous command's error bits
        ; and on into await
        assert $ == await

; D is the wanted status, E the mask: bit 4 stops on a silent unit during installation.
; A status mask without DRDY allows a floating bus before device selection.
await
        ld hl,#FFFF
poll
        call ataStatus
        jr c,floating
        ifndef ATA_NEMO_LBA
        ld b,a
        endif
        and e
        xor d
        and #EF                 ;ignore DSC, including during installation
        ret z
        jp m,again              ;BSY makes the other status bits undefined
        ifdef ATA_NEMO_LBA      ;An error with the data due (ERR and DRQ) is told by complete, once they are moved:
        in a,(c)                ;the disk takes no command before. One with no data is told here.
        else
        ld a,b
        endif
        and #21
        jr nz,cardError
        bit 4,e
        jr nz,noDisk
again
        dec hl
        ld a,h
        cp #24
        jr c,noDisk
        cpl
        ld b,a
        inc b
        djnz $
        jr poll
floating
        bit 6,e
        jr nz,noDisk
        or a
        ret
        endif

; HL = 512-byte scratch. Wait for readiness and verify LBA and sectors.
start
        ifndef ATA_SINGLE
        call use
        endif
        push hl
        ifdef ATA_NEMO_LBA
        xor a
        endif
        call select
        pop hl                  ;(await spoils it)
        ret c
        push hl
        ld a,#EC
        call beginData
        jr c,startDone
        ifdef ATA_SINGLE
        call getWords
        call complete
        else
        call receive
        endif
startDone
        pop hl
        ret c
        ld de,2*49+1
        add hl,de
        bit 1,(hl)              ;word 49: LBA supported
        jr z,unsupported
        ld de,2*(106-49)
        add hl,de
        ld a,(hl)               ;word 106's high byte: valid (01b) and logical sector > 256 words
        and #D0
        xor #50
        ret nz                  ;(NC)
unsupported
        ld a,driver.ErrMedia
        scf
        ret
        endm
