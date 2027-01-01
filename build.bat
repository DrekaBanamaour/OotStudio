@echo off
rem Builds the studio with the window of before (in Edge). The native window is built by build.sh. Needs Node and Go 1.24 or newer.
cd /d "%~dp0"
if not exist web\dist mkdir web\dist
copy /y web\src\index.html web\dist >nul && copy /y web\src\app.css web\dist >nul && copy /y web\src\icon.svg web\dist >nul
pushd web && call npx esbuild src/app.js --bundle --minify --format=iife --target=chrome110 --legal-comments=linked --outfile=dist/app.js || exit /b 1
popd
go build -trimpath -ldflags "-H windowsgui -s -w" -o "OOT Studio.exe" . || exit /b 1
echo Built "OOT Studio.exe"
