#pragma once
// (a slip in the window's own code is written down; it never ends the program)
void studioSlip(const char* what, const char* file, int line);
#define IM_ASSERT(_E) do { if (!(_E)) studioSlip(#_E, __FILE__, __LINE__); } while (0)
#define IMGUI_DISABLE_OBSOLETE_FUNCTIONS
