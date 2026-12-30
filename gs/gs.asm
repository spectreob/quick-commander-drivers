; SPDX-License-Identifier: MIT (see LICENSE)

        device noslot64k
        include "../driver.asm"
        org driver.FileAt
        module gs
file
        db "QCD",0,driver.Tagged
        dw fileEnd-file,resident-file
        db relocate_count

commandPort     equ #BB
dataPort        equ #B3
boardControl    equ #33
configPort      equ #0F         ;NeoGS's own, seen by its processor alone
frames          equ #5C78       ;the ROM's count of the interrupts, its low byte
longPoll        equ #C000
startPoll       equ #C000       ;a board just switched on answers in 160 ms: a shorter wait at 14 MHz takes it for the
                                ;SD adapter
bytePoll        equ #0100
ownSign         equ "Q"         ;adapter.asm's
swapFrames      equ 110         ;the card's search, the adapter's replacement: 2.2 s each, a card may start in 1.4 s
swapPolls       equ 5           ;and with no interrupts, in 65536 polls: as long at 14 MHz
noDisk          equ driver.ErrNoDisk
cardError       equ driver.ErrCard

install
        ld hl,#0610
quiet
        in a,(commandPort)
        rrca
        ret c
        dec hl
        ld a,h
        or l
        jr nz,quiet
        in a,(dataPort)
        ld e,2
ask
        ld a,#23                ;the firmware tells its 32K pages
        out (commandPort),a
        ld bc,startPoll
        call answerWait
        jr c,silent
        dec a
        cp 127
        jr c,firmware
        inc a
        scf
        ret nz
        ld b,a                  ;0: QC's adapter, its sign follows, or a board that has not counted them yet
signWait
        in a,(commandPort)
        rlca
        jr c,signed
        djnz signWait
        jr askAgain
signed
        in a,(dataPort)
        cp ownSign
        jr z,ownCard
askAgain
        dec e
        jr nz,ask
        scf
        ret
; Another program's SD adapter leaves #23 pending.
silent
        in a,(commandPort)
        rrca
        ccf
        ret c
        jr findIt
firmware
        ld hl,gsTag
        cp 15                   ;original reply <= 15 (512 KiB) means classic GS
        jr c,tagOnly
; A General Sound with 2 MB, a PiCard's too, tells as many pages as a NeoGS. NGSD needs the firmware's byte at #2000;
; the board's own configuration port reads #FF where there is none.
        xor a
        ld c,#1D                ;read the byte at #2000
        call boardByte
        cp #8B
        jr nz,tagOnly
        ld a,configPort
        ld c,#11                ;read a port of the board
        call boardByte
        inc a
        jr z,tagOnly
soundTag
        ld hl,ngsTag
        ld bc,"O"<<8|driver.OffNumber ;the SD card's row: O turns it on
        xor a
        ret
tagOnly
        ld bc,driver.NoRow<<8|driver.NoRow
        xor a
        ret
; The board's answer to the command C with the operand A, a driver's error if it keeps silent.
boardByte
        out (dataPort),a
        ld a,c
        out (commandPort),a
        ld bc,startPoll
        jp answerWait
ownCard
        ld a,1
        ld (ownAdapter),a
findIt
        ld hl,storageRow
        ifdef GS_SHORT
        call findCard
        jr nc,cardReady
        cp noDisk
        jr z,tagOnly
        cp driver.ErrMedia
        jr z,tagOnly
        scf
        ret
        else
        call swapStart
        call swapFind
        ret c
        jr nz,tagOnly           ;an adapter with no card, or with one it has not started
        ld a,(ownAdapter)
        or a
        jr nz,cardReady
        call replace
        ld a,#80                ;the board restarts with its firmware
        jr nc,ownReady
        out (boardControl),a
        jr soundTag
ownReady
        ld (ownAdapter),a
        ld hl,storageRow
        endif
cardReady
        ld bc,driver.NoRow<<8|driver.NoRow
        ld a,1
        or a                    ;CF clear: the resident too
        ret

        ifndef GS_SHORT
; Another program's adapter has found the card. It does not confirm a write, so QC's own takes its place.
; CF set: the board or the card did not start in time.
replace
        call swapStart
        ld a,#F3
        out (commandPort),a
leaving
        djnz leaving            ;the adapter may leave the command as it is: the next one follows once it is gone
        ld e,b                  ;0: 256 times
starting
        ld a,#23
        out (commandPort),a
        call swapWait
        ret c
        or a
        jr nz,started
        dec e                   ;the memory is not counted yet
        jr nz,starting
        scf
        ret
started
        xor a
        out (dataPort),a
        ld a,#1D
        out (commandPort),a
        call swapWait
        ret c
        cp #8B                  ;NeoGS
        scf
        ret nz
        push de
        call upload
        pop de
        ret c
        call swapFind
        ret z
        scf
        ret

; ZF set: the card is found. CF set: no answer. Another adapter takes the command only when the card has started.
swapFind
        ld a,#20
        out (commandPort),a
        call swapWait
        ret c
        or a
        ret

; The time swapWait counts begins: the search of the card, the whole replacement.
swapStart
        ld a,(frames)
        ld (swapFrom),a
        ld bc,0
        ld d,swapPolls
        ret

; An answer in A, or CF set past that time: BC and D the polls left.
swapWait
        ld a,(frames)
swapFrom equ $+1
        sub 0
        cp swapFrames
        ccf
        ret c
        dec bc
        ld a,b
        or c
        jr nz,swapPoll
        dec d
        scf
        ret z
swapPoll
        in a,(commandPort)
        and #81
        cp #80
        jr nz,swapWait
        jp answer

upload
        ld a,#32
        call command
        ret c
        ld a,#3A
        call command
        ret c
        xor a
        out (dataPort),a
        ld a,#14                ;1024 bytes to #4000
        call command
        ret c
        ld a,4
        call send
        ret c
        xor a
        call send
        ret c
        ld a,#40
        call send
        ret c
        ld hl,image
        ld de,1024
uploadByte
        ld a,(hl)
        call send
        ret c
        inc hl
        dec de
        ld a,d
        or e
        jr nz,uploadByte
        xor a
        out (dataPort),a
        ld a,#13                ;run it
        call command
        ret c
        ld a,#40
        call send
        ret c
        xor a
        jp command

image
        include "adapter.asm"
        assert adapter.sign == ownSign
        org image+adapter.codeEnd-adapter.entry ;the bytes up to 1024 are not used: the resident is sent in their place
        endif
gsTag
        db "GS "
ngsTag
        db "NGS"
        relocate_start
resident
        db #C9,0,0
        jp shutdown
        jp start
        db #C9,0,0
        jp read
        jp write
storageRow
        db "NSDNGS SD"

; The firmware back, so a program finds the board playing: it answers in 0.17 s. WC's adapter obeys the command and does
; not confirm it: no wait for that.
shutdown
        ld a,#F3
        out (commandPort),a
        ret

start
findCard
        ld a,#20
        call command
        ret c
        call cardWait
        ret c
        ld c,a
        or a
        ret z                   ;C = 0
        dec a
        jr z,noCard
        ld a,driver.ErrMedia
        scf
        ret
noCard
        ld a,noDisk
        scf
        ret

; BC:DE little-endian LBA, HL 512-byte buffer.
read
        ld a,#10
        call parameters
        ret c
        ld de,512
        ld bc,longPoll
readFirst
        call streamWait
        ret c
        ld (hl),a
        inc hl
        dec de
        ld a,d
        or e
        jr z,done
        ld bc,bytePoll
        jr readFirst
done
        xor a
        jp command
; The QC extension confirms the write reached the card. Other adapters are read-only.
write
        ld a,(ownAdapter)
        or a
        ld a,driver.ErrProtected
        scf
        ret z
        call writeBlock
        ret c
        jp ownResult
writeBlock
        ld a,#12
        call parameters
        ret c
        ld de,512
writeByte
        ld a,(hl)
        call send
        ret c
        inc hl
        dec de
        ld a,d
        or e
        jr nz,writeByte
        ld d,4                  ;a card may program a block for 250 ms: four waits last longer at 14 MHz too
writeEnd
        xor a
        call command
        ret nc
        dec d
        jr nz,writeEnd
        ret                     ;CF from the last wait

parameters
        push af
        ld a,1                  ;one block
        out (dataPort),a
        pop af
        call command
        ret c
        ld a,e
        call send
        ret c
        ld a,d
        call send
        ret c
        ld a,c
        call send
        ret c
        ld a,b
        call send
        ret c
        xor a
        out (commandPort),a
        jp send

; Extra command for the QC adapter. Also acts as a completion fence for writes.
ownResult
        ld a,#21
        call command
        ret c
        ld bc,longPoll
        call answerWait
        ret c
        cp #A0
        jr nz,ioError
        or a
        ret

command
        out (commandPort),a
        push bc
        ld bc,longPoll
commandWait
        in a,(commandPort)
        rrca
        jr nc,mailTaken
        dec bc
        ld a,b
        or c
        jr nz,commandWait
        jr mailTimeout

send
        out (dataPort),a
        push bc
        ld bc,bytePoll
sendWait
        in a,(commandPort)
        rlca
        jr nc,mailTaken
        dec bc
        ld a,b
        or c
        jr nz,sendWait
mailTimeout
        pop bc
ioError
        ld a,cardError
        scf
        ret
mailTaken
        pop bc
        ret

; The WC adapter leaves the dummy command pending until the entire transfer has finished.
streamWait
        in a,(commandPort)
        rlca
        jr c,answer
        dec bc
        ld a,b
        or c
        jr nz,streamWait
        jr ioError

; A card may take a second to start: six waits last longer at 14 MHz too.
cardWait
        ld d,6
cardWaitMore
        ld bc,0
        call answerWait
        ret nc
        dec d
        jr nz,cardWaitMore
        ret                     ;CF from the last wait
answerWait
        in a,(commandPort)
        and #81
        cp #80
        jr z,answer
        dec bc
        ld a,b
        or c
        jr nz,answerWait
        jr ioError
answer
        in a,(dataPort)
        or a
        ret
ownAdapter
        db 0
residentEnd
        relocate_end
        relocate_table
        assert relocate_count < 256
fileEnd
        ifdef GS_SHORT
        assert fileEnd-file <= 2*256 ;its sectors in the archive of drivers
        else
        assert fileEnd-file <= 6*256
        assert fileEnd-image >= 1024
        endif
        display "GS driver: ", /d, fileEnd-file, " bytes, resident ", /d, residentEnd-resident
        savebin "GS",file,fileEnd-file
        endmodule
