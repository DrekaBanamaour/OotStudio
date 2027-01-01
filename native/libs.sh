#!/bin/sh
# Builds the libraries the native window stands on, for Linux (tests) and Windows. Usage: libs.sh [folder of the sources [target...]]
set -e
H=$(cd "$(dirname "$0")" && pwd); L=$(cd "${1:-$H/third_party}" && pwd); [ $# -gt 0 ] && shift
# (the view is an item of its own, which the gizmo lies in: it may be pulled there)
sed -i "s/IsMouseClicked(0) \&\& !ImGui::IsAnyItemHovered() \&\& !ImGui::IsAnyItemActive()/IsMouseClicked(0)/" "$L/ImGuizmo/src/ImGuizmo.cpp"
cp "$H/cfg/studio_imconfig.h" "$L/imgui/imconfig.h"
for T in ${@:-linux windows}; do
  O=$L/../build/$T; mkdir -p "$O"; rm -f "$O"/*.o
  if [ $T = windows ]; then P=x86_64-w64-mingw32-; D="-D_GLFW_WIN32 -DUNICODE -D_UNICODE"; W="context init input monitor platform vulkan window egl_context osmesa_context null_init null_joystick null_monitor null_window win32_init win32_joystick win32_module win32_monitor win32_time win32_thread win32_window wgl_context"
  else P=; D="-D_GLFW_X11 -D_DEFAULT_SOURCE -fPIC"; W="context init input monitor platform vulkan window egl_context osmesa_context null_init null_joystick null_monitor null_window x11_init x11_monitor x11_window xkb_unicode posix_module posix_time posix_thread posix_poll glx_context linux_joystick"; fi
  F="-O2 -I$L/glfw/include -I$L/glfw/deps -I$L/ogg/include -I$L/vorbis/include -I$L/vorbis/lib -I$L/imgui -I$L/imgui/backends -I$L/ImGuizmo/src -I$H/cfg -w"
  for f in $W; do echo "${P}gcc $D $F -c $L/glfw/src/$f.c -o $O/glfw_$f.o"; done > $O/cmds
  for f in bitwise framing; do echo "${P}gcc $D $F -c $L/ogg/src/$f.c -o $O/ogg_$f.o"; done >> $O/cmds
  for f in mdct smallft block envelope window lsp lpc analysis synthesis psy info floor1 floor0 res0 mapping0 registry codebook sharedbook lookup bitrate vorbisenc; do echo "${P}gcc $D $F -c $L/vorbis/lib/$f.c -o $O/vorbis_$f.o"; done >> $O/cmds
  for f in imgui imgui_draw imgui_tables imgui_widgets backends/imgui_impl_glfw backends/imgui_impl_opengl3; do echo "${P}g++ $D $F -c $L/imgui/$f.cpp -o $O/imgui_$(basename $f).o"; done >> $O/cmds
  echo "${P}g++ $D $F -DIMGUI_DEFINE_MATH_OPERATORS -c $L/ImGuizmo/src/ImGuizmo.cpp -o $O/imguizmo.o" >> $O/cmds
  xargs -P 4 -I{} sh -c "{}" < $O/cmds
  rm -f $O/libdeps.a; ${P}ar rcs $O/libdeps.a $O/*.o; ls -la $O/libdeps.a
done
