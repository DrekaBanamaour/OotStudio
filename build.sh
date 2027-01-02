#!/bin/sh
# Builds the studio with its own window, for Windows, on Linux. Needs Go 1.24 or newer, Node (the title's video page),
# mingw-w64 (x86_64-w64-mingw32-g++); nothing else: the libraries are in native/third_party.
set -e
cd "$(dirname "$0")"
LIBS=${LIBS:-$PWD/native/third_party}
[ -f "$LIBS/../build/windows/libdeps.a" ] || native/libs.sh "$LIBS" windows
web/build.sh
native/comp.sh windows "$LIBS"
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ go build -tags native -trimpath -ldflags "-H windowsgui -s -w -X main.window=$(cksum < native/build/windows/libstudio.a | cut -d" " -f1)" -o "OOT Studio.exe" .
