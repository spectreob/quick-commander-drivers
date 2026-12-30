# Quick Commander's drivers: build them, run their tests.

set positional-arguments

export GOFLAGS := env("GOFLAGS", "") + " -trimpath"

# sjasmplus (1.24 or newer): the one given in SJASMPLUS, else from PATH
sjasmplus := env("SJASMPLUS", `command -v sjasmplus || true`)

# build the drivers that are files of their own into out/, made anew, their symbols and listings beside: each folder
# with a <folder>.asm that saves its file (zc and gtk don't: they are built into QC); MENU.INI is the kit's rules
build:
    #!/usr/bin/env sh
    set -e
    if [ -z "{{sjasmplus}}" ]; then
        echo "sjasmplus 1.24 or newer: put it in PATH or set SJASMPLUS" >&2
        exit 1
    fi
    rm -rf out
    mkdir out
    for d in */; do
        p=${d%/}
        [ -f "$p/$p.asm" ] && grep -Eqi '^[[:space:]]+savebin[[:space:]]' "$p/$p.asm" || continue
        "{{sjasmplus}}" --nologo --msg=war --outprefix=out/ --sym="out/$p.sym" --lst="out/$p.lst" "$p/$p.asm"
    done
    cp MENU.INI out/
    ls -l out

# run the drivers' tests: the drivers built (just build), then go test (Go 1.26 or newer) on the stand (testkit), with
# no QC and nothing outside this folder; ARGS go to go test (just test -run Storage -v)
test *ARGS:
    #!/usr/bin/env sh
    set -e
    just build > /dev/null
    DRIVERS_OUT="$(pwd)/out" go test -count=1 "$@" ./...

# remove out/
clean:
    rm -rf out
