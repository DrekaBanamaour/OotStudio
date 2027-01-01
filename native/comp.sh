#!/bin/sh
# Compiles the window's own files. Usage: comp.sh linux|windows <libraries' sources> [file...]
cd "$(dirname "$0")"; T=$1; L=$2; shift 2; O=$L/../build/$T; mkdir -p "$O"; P=; [ $T = windows ] && P=x86_64-w64-mingw32-
I="-Iinc -Icfg -I$L -I$L/imgui -I$L/imgui/backends -I$L/ImGuizmo/src -I$L/cgltf -I$L/stb -I$L/miniaudio -I$L/ogg/include -I$L/vorbis/include -I$L/glfw/include -I$L/glfw/deps/glad"
F=${@:-"kit view main panels tabs story music menu"}; for f in $F; do echo $f; done | xargs -P 2 -I{} ${P}g++ -std=c++17 -O2 -fPIC -w $I -c {}.cpp -o $L/../build/$T/my_{}.o && rm -f $L/../build/$T/libstudio.a && ${P}ar rcs $L/../build/$T/libstudio.a $L/../build/$T/my_*.o
