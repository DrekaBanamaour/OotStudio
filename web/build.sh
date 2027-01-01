#!/bin/sh
# The editor's page, bundled into web/dist, which the program carries. Needs Node: npm install once in web/.
set -e
cd "$(dirname "$0")"
mkdir -p dist
cp src/index.html src/app.css src/themes.css src/icon.svg dist/
npx esbuild src/app.js --bundle --minify --format=iife --target=chrome110 --legal-comments=linked --loader:.wasm=binary --outfile=dist/app.js
npx esbuild src/codec.js --bundle --minify --format=iife --target=chrome110 --outfile=dist/codec.js
echo '<!doctype html><meta charset="utf-8"><title>OOT Studio video</title><script src="codec.js"></script>' > dist/codec.html
