@echo off
title OOT Studio: connect Claude
echo Adds OOT Studio's tools to the Claude desktop app on this PC.
echo Your other tools there stay as they are, and the old settings file is kept beside the new one.
echo.
start "" /b /wait "%~dp0OOT Studio.exe" --connect-claude
type "%~dp0data\connect-claude.txt"
echo.
echo If it says RESULT: quit Claude fully (right click its icon by the clock, Quit) and open it again.
echo.
pause
