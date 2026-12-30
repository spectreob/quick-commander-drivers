; SPDX-License-Identifier: MIT (see LICENSE)
;
; The USB stick of a Gotek with the FlashFloppy firmware, a block device of driver.asm. The Gotek is a drive on the
; Beta Disk controller; the stick is read and written by FlashFloppy's Direct Access:
;
; - with an image mounted, a step to cylinder 255 finds a track of sectors 0..8, 512 bytes each;
; - sector 0 read is the state: the signature "HxCFEDA" and a 0, the version, the window's first block. Written, it is
;   a command: the signature, the command's number, its parameters;
; - sectors 1..8 are the window, up to 8 blocks of the stick in a row. CMD_SET_LBA moves it;
; - CMD_SET_CYL 0 leaves Direct Access, and the firmware mounts the image anew.
;
; So the drive has two media, and QC keeps the one it is now in disk.GotekIn: 0 the image, a TR-DOS disk; else the
; stick, the head on cylinder 255 (DaCylinder: nothing written there in this visit, 1..8: a block was). Enter goes to
; the stick before a block. Out comes back, called by QC before its own work on that drive.
;
; The controller is worked by pieces of the TR-DOS ROM, which has its ports open: OutC, WaitEnd, ReadData, WriteData,
; StatusAndSeek; ReadTimed and WriteTimed are the last two with a time-out for the first byte.
        module gotek

DaCylinder      equ 255
daWindow        equ 8           ;the window's most blocks
daSetLba        equ 1           ;the commands
daSetCyl        equ 2
daSelectName    equ 10
turns           equ 3*ResetTries ;Turning's rounds: the firmware mounts an image for a second and more

; The device's entries (driver.asm) and one more, Out. Start looks for the Gotek in drive disk.Gotek: driver.ErrNoDisk
; with a drive of another kind or with no image mounted. There is one Gotek, so A is not looked at and Use is nothing.
Device
DeviceOut       equ driver.End
        db z80.Ret,0,0          ;Init
        db z80.Ret,0,0          ;(reserved)
        jp start
        db z80.Ret,0,0          ;Use
        jp Read
        jp Write
        jp Out
        assert $-Device == DeviceOut+3

; A command's sector. The firmware takes its first 17 bytes, the 495 after them are whatever lies here.
Record
        db "HxCFEDA",0
recordCommand
        db 0
RecordLba                       ;CMD_SET_LBA: the window's first block, 4 bytes; recordCount its blocks. CMD_SET_CYL:
        ds 8                    ;the cylinder
recordCount     equ RecordLba+5
SignatureSize   equ recordCommand-Record

; start: Direct Access's state there tells the Gotek. The next exchange, the window's command, has a time-out: with
; no image any more no disk turns. The window is anew: another stick may be there.
start
        call Enter
        jp c,startNone
        ld a,trdos.ReadData-trdos.ReadTimed
        ld (timedNext),a
        xor a
        ld (windowKnown),a
        ld c,a                  ;the device's byte: any (NC)
        ret

; Read, Write: the window is moved to the block unless the block is in it, then the block's sector is moved.
Write
        ld ix,SectorWrite
        jr BlockAsked
Read
        ld ix,SectorRead
BlockAsked
        ld (blockSector),ix
        push hl
        push bc
        push de
        call Enter
        pop de
        pop bc
        jp c,readNone
        ld hl,(RecordLba+2)
        sbc hl,bc               ;(NC: Enter's)
        jr nz,readMove          ;another 64K of blocks
        ld h,d
        ld l,e
        push de
        ld de,(RecordLba)
        sbc hl,de               ;the block's place in the window
        pop de
        jr c,readMove           ;before it
        ld a,h
        or a
        jr nz,readMove
        ld a,l
; windowKnown: the window's blocks from recordLba on; 0: no window is known.
windowKnown equ $+1
        cp 0
        jr nc,readMove
        ld c,a                  ;the window has it
        ld b,2                  ;tries: see readWindow
        jr blockRun
readMove
        pop hl                  ;A block for the FAT's own buffer (a FAT's sector, a folder's) comes alone: a window of
        push hl                 ;one block. The firmware's track is as long as its window: 2 sectors turn in 53 ms, 9
        ld a,h                  ;in 200, so the next command's sector 0 comes sooner.
        xor high fat.Buffer
        jr nz,readWhole
        ld a,l
        xor low fat.Buffer
readWhole
        ld hl,recordCount
        ld (hl),1
        jr z,readFirst          ;(A 0: the block's place)
        ld (hl),daWindow        ;A file's sector: a window of the file's next blocks. The firmware reads the window's
        ld hl,(disk.GotekTop)   ;every sector as the track turns, and a block past the stick's end stops it: the last
        or a                    ;window begins at disk.GotekTop.
        sbc hl,de
        ld a,l
        ld hl,(disk.GotekTop+2)
        sbc hl,bc
        jr c,readLast
        ld a,(fat.PartLeft+1)   ;The window is as long as the run, the whole sectors the FAT has yet to move: the
        rra                     ;track is shorter, the next command waits less. None told: 8.
        dec a
        cp daWindow-1
        jr nc,readRun
        inc a
        ld (recordCount),a
readRun
        xor a                   ;the block's place
        jr readFirst
readLast
        neg                     ;the block's place in the last window, 1..7
        ld de,(disk.GotekTop)
        ld bc,(disk.GotekTop+2)
readFirst
        ld (RecordLba),de
        ld (RecordLba+2),bc
        ld c,a
        ld b,2
; readWindow: the window's command, then the block's sector. What failed (the command not taken, fewer than 512 bytes)
; is tried once more with a new command. No more tries when a timed exchange failed: no disk turns there. A command
; refused with the disk turning and the controller's "write protected": the stick is protected, and the firmware takes
; no command at all. In: C the block's place, B the tries; the stack: the buffer.
readWindow
        push bc
        ld a,daSetLba
        call Command
        pop bc
        jr nc,readCommanded
        push af
        push bc
        ld d,DaCylinder
        ld bc,ResetTries        ;1.1 s at 3.5 MHz, 0.28 at 14: the window's track turns in 200 ms
        call turningFor
        pop bc
        jr c,readTurnless       ;no image: the firmware shows the protection then too
        ld a,(sysvars.FdcStatus)
        and trdos.StatusProtect
        jr nz,readProtected
readTurnless
        pop af
        or a                    ;(sectorData's A: not 0, timed)
        jr nz,startRead
        djnz readWindow
        jr readNone
readCommanded
        ld a,(recordCount)
        ld (windowKnown),a
blockRun
        pop hl
        push hl
        push bc
        ld a,c
        inc a                   ;the block's sector
blockSector equ $+1
        call SectorRead
        pop bc
        jr nc,blockDone
        djnz readWindow
        ld a,driver.ErrCard
        scf
blockDone
        pop hl
        ret

; readProtected: the stick is write protected. The stack: AF, the buffer.
readProtected
        pop af
        pop hl
        ld a,driver.ErrProtected
        jr startOff
startRead
        pop hl
; startNone: no Direct Access there, or it answers no more. The head goes back to cylinder 0 by the controller's own
; command, the drive is the image's again, and the FAT's buffer holds no block: another stick may be there next time.
startNone
        ld a,driver.ErrNoDisk
startOff
        push af
        ld a,#FF
        ld (fat.BufferNone),a
        xor a
        ld (disk.GotekIn),a
        ld (disk.Cylinder),a
        ld a,trdos.CmdRestore
        call CommandWait
        pop af
        jr failed
readNone
        pop hl
        ld a,driver.ErrNoDisk
failed
        scf
        ret

; Enter: the drive is the stick's: it is selected and, unless the head is there, the head goes to cylinder 255. The
; seek is the controller's, 6 ms a step: with faster steps some boards lose them. Out: interrupts off; CF: no Direct
; Access there; NC: Z entered now, NZ it was there. Spoils AF, BC, DE, HL, IX.
Enter
        call Selected
        ld a,(disk.GotekIn)
        or a
        ret nz                  ;there (NC): no wait for the disk at each block
        ld (windowKnown),a
        ld hl,disk.Cylinder
        ld a,(hl)               ;the cylinder the head is on
        ld (hl),DaCylinder
        call trackOut
        ld a,(hl)
        ld (disk.GotekIn),a
        call enterSeek
        ret z                   ;(NC; CF: no disk turning)
        ld a,DaCylinder-8       ;the disk turns but gives no state: steps were lost on the way, so 8 more. The
        call trackOut           ;firmware takes none past 255
        call enterSeek
        ret z
        scf
        ret
enterSeek
        ld a,DaCylinder
        call SeekTo
; arrived: is the track Direct Access's? Its sector 0 begins with the signature; no other track has a sector of
; cylinder 255. The first byte has a time-out: none comes with no disk turning. The state is read to the FAT's buffer,
; which holds no block now. Out: CF no disk turning; NC: Z there, NZ not. Spoils AF, BC, DE, HL, IX.
arrived
        ld hl,fat.Buffer
        ld (hl),h               ;(not "H": the assert below)
        ld a,trdos.ReadData-trdos.ReadTimed
        ld (timedNext),a
        xor a
        call SectorRead
        jr nc,arrivedRead
        ld a,l
        or a                    ;(Z: no byte)
        scf
        ret z
arrivedRead
        ld a,(fat.Buffer)
        xor "H"                 ;(NC)
        ret
        assert high fat.Buffer != "H"

; Out: the drive is the image's again. CMD_SET_CYL 0: the firmware takes the head to be on cylinder 0 and mounts the
; image anew. Not taken (a stick protected since): the head goes there by the controller's command. Then the disk is
; waited for: it gives no index pulses while it mounts. The FAT's buffer holds no block from here on: the firmware
; writes the stick itself. Out: CF no disk turns. Spoils AF, BC, DE, HL, IX.
Out
        call Selected
        ld a,#FF
        ld (fat.BufferNone),a
        ld a,(disk.GotekIn)     ;1..8: a block written in this visit
        inc a                   ;DaCylinder: none
        call nz,named
        xor a
        ld (RecordLba),a
        ld a,daSetCyl
        call Command
        ld a,trdos.CmdRestore
        call c,CommandWait
        xor a
        ld (disk.GotekIn),a
        ld (disk.Cylinder),a
        call trackOut
        ld d,a                  ;(0; on into Turning)
; Turning: does the disk turn? The index bit of the status changes within turns rounds of trdos.StatusAndSeek, a seek
; of cylinder D, the head's own. turningFor: within BC rounds. Out: CF no; sysvars.FdcStatus the last round's. Keeps D.
; Spoils AF, BC, E, HL, IX.
Turning
        ld bc,turns
turningFor
        ifdef GOTEK_SETUP_WAIT
        ; Quick Setup enters with a RET in DosHook. Suppress BASIC's Break report during this raw seek.
        ld hl,z80.Ret*256+z80.PopAf
        ld (sysvars.DosHook),hl
        endif
        push bc
        ld a,d
        call SeekTo
        pop bc
        ld ix,trdos.StatusAndSeek ;(QC keeps sysvars.NoVerify not 0)
        ld e,#FF                ;no round's bit yet
turnNext
        push bc
        push de
        call RunRom
        di
        pop de
        pop bc
        ld a,(sysvars.FdcStatus)
        and trdos.StatusIndex
        ld l,e                  ;the round before's
        ld e,a
        cp l
        jr z,turnSame
        inc l                   ;(#FF: the first round)
        jr nz,turnsDone         ;changed: it turns
turnSame
        dec bc
        ld a,b
        or c
        jr nz,turnNext
        scf
        ifdef GOTEK_SETUP_WAIT
        jr turnBack
        else
        ret
        endif
turnsDone
        or a
        ifdef GOTEK_SETUP_WAIT
turnBack
        ld a,z80.Ret
        ld (sysvars.DosHook),a
        endif
        ret

; Selected: the Gotek's drive (disk.Gotek) selected, side 0. QC keeps the last selected drive's cylinder in
; disk.Cylinder, the others' in disk.Cylinders. Out: interrupts off. Spoils AF, C, HL, IX.
Selected
        di
        ld a,(disk.Gotek)
        or trdos.SystemLower
        ld c,a
        ld a,(disk.System)
        xor c
        and trdos.SystemDrive
        jr z,selectedSame
        xor c                   ;(that drive's bits)
        call cylinderAt
        ld a,(disk.Cylinder)
        ld (hl),a
        ld a,c
        call cylinderAt
        ld a,(hl)
        ld (disk.Cylinder),a
selectedSame
        ld a,c
        ld (disk.System),a
        ld c,trdos.PortSystem
        jp OutPort

; command: command A written to sector 0 from record; CommandAt: from HL. No window is known till CMD_SET_LBA is taken.
; Out: CF not taken. Spoils AF, BC, DE, HL, IX.
Command
        ld (recordCommand),a
        ld hl,Record
CommandAt
        xor a
        ld (windowKnown),a
        jr sectorPut            ;(A 0: sector 0)

; named: a visit that wrote the stick ends by choosing the image by its name (CMD_SELECT_NAME). Else the firmware
; mounts the first cluster and the length it remembers, whatever the folder holds now. The name is the one the
; firmware gives in sector 1 after CMD_SET_LBA #FFFFFFFF, with no extension; a dot is put after it, as the command looks
; for a name that begins so. The command's sector is made in the FAT's buffer. Any failure: no choice. Spoils AF, BC,
; DE, HL, IX.
named
        ld hl,#FFFF
        ld (RecordLba),hl
        ld (RecordLba+2),hl
        ld a,daSetLba
        call Command
        ret c
        ld hl,fat.Buffer
        ld a,1
        call SectorRead
        ret c
        ld hl,fat.Buffer+254    ;the name 9 bytes on: past the signature and the command
        ld de,fat.Buffer+254+SignatureSize+1
        ld bc,255
        lddr
        ld hl,Record
        ld de,fat.Buffer
        ld c,SignatureSize      ;(B 0)
        ldir
        ex de,hl
        ld (hl),daSelectName
        xor a
namedEnd
        inc hl
        cp (hl)
        jr nz,namedEnd
        ld (hl),"."
        inc hl
        ld (hl),a
        ld hl,fat.Buffer
        jr CommandAt

; SectorWrite: Direct Access's sector A from HL; sectorPut the same with no mark of a block written. Out: CF fewer than
; 512 bytes of it taken. Spoils AF, BC, DE, HL, IX.
SectorWrite
        ld (disk.GotekIn),a
sectorPut
        call sectorSet
        ld a,trdos.CmdWriteSector
        ld ix,trdos.WriteData
        jr sectorData
; SectorRead: Direct Access's sector A to HL. Out: CF fewer than 512 bytes of it; A as sectorData's. Spoils AF, BC, DE,
; HL, IX.
SectorRead
        call sectorSet
        ld a,trdos.CmdReadSector
        ld ix,trdos.ReadData
; sectorData: a sector's command A, its bytes by the ROM's piece IX. The exchange after timedNext is set goes by the
; piece's timed twin, 16 bytes before it: up to 3.8 s for the first byte. The others have no time-out: a slow stick's
; write is no error. Fewer bytes: the command is stopped, as one still waiting for the disk takes no other. More is no
; error: some controllers ask for one byte past a write's last. In: DE the sector's end. Out: CF fewer than 512 bytes,
; A not 0: the exchange was timed. Spoils AF, BC, HL, IX.
sectorData
        ld c,a                  ;(the command)
        ld a,ixl
timedNext equ $+1
        ld b,0                  ;ReadData-ReadTimed: this exchange is timed
        sub b
        ld ixl,a
        xor a
        ld (timedNext),a
        ld a,c
        push bc
        call sectorMove
        pop bc
        sbc hl,de               ;(NC: the ROM's pieces end by RET M after AND)
        add hl,hl               ;the sign of the difference, -512..1: a buffer that ends at #10000 has DE 0
        ret nc
        ld a,trdos.CmdInterrupt
        ld c,trdos.PortCommand
        call OutPort
        ld a,b
        scf
        ret
        assert trdos.ReadData-trdos.ReadTimed == trdos.WriteData-trdos.WriteTimed
        assert low trdos.ReadData >= trdos.ReadData-trdos.ReadTimed ;(IXL's SUB: no borrow)
        assert low trdos.WriteData >= trdos.ReadData-trdos.ReadTimed
; sectorMove: command A given, its bytes moved by the piece IX from or to HL up to the command's end. Out: interrupts
; off, HL past the bytes. Keeps DE. Spoils AF, BC, IX.
sectorMove
        push de
        ld c,trdos.PortCommand
        push ix
        call OutPort
        pop ix
        ld c,trdos.PortData
        ld d,1                  ;(the timed pieces' count, from #01xx up)
        call RunRom
        di
        pop de
        ret
; sectorSet: the sector register A, the track register 255, the head down (SeekTo); DE the sector's end. Keeps HL.
; Spoils AF, BC, IX.
sectorSet
        ld d,h
        ld e,l
        inc d
        inc d
        ld c,trdos.PortSector
        call OutPort
        call TrackThere         ;(A DaCylinder past it)
; SeekTo: a seek of cylinder A. With no step to make it still puts the head down (HLD), and on some boards READY goes
; with it. The controller lifts the head after 15 index pulses with no command, 0.8 s on a track of one block, and a
; sector's command ends at once then. So the head is put down before each sector. Keeps DE. Spoils AF, BC, IX.
SeekTo
        ld c,trdos.PortData
        call OutPort
        ld a,trdos.CmdSeek
; CommandWait: command A of the head's (a restore, a seek) and its end waited for. Out: interrupts off. Keeps DE.
; Spoils AF, BC, IX.
CommandWait
        ld ix,trdos.WaitEnd
        jr sectorMove
TrackThere
        ld a,DaCylinder
trackOut                        ;the track register A
        ld c,trdos.PortTrack
; OutPort: A to port C. Spoils IX.
OutPort
        ld ix,trdos.OutC
; RunRom: the piece of the TR-DOS ROM at IX.
RunRom
        push ix
        jp trdos.RetInRom

; cylinderAt: HL the place of A's drive in disk.Cylinders. Spoils AF.
cylinderAt
        and trdos.SystemDrive
        add a,low disk.Cylinders
        ld l,a
        ld h,high disk.Cylinders
        ret

End
        endmodule
