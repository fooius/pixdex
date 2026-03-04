# pixdex

pixdex is a fast, zero-dependency utility that generates a clean HTML gallery for images in a directory.

It is designed for developers, artists, and generative workflows that need a quick visual index without running a server or installing heavy software.

Works headless. Works locally. Works anywhere.

---

## Features

- scans a directory for images
- optional recursive scanning
- generates a clean responsive HTML grid
- shows filename, dimensions, and file size
- lazy loading for large collections
- zero runtime dependencies
- works on macOS, Linux, and Windows

---

## Supported Formats

- PNG  
- JPG / JPEG  
- GIF  
- WebP *(dimensions not displayed unless webp decoder added)*

---

## Installation

### Build from source

go build -o pixdex

### Cross-compile

make

---

## Usage

Generate a gallery:

pixdex -dir library/saved -r

Open the result:

macOS:
open library/saved/gallery.html

Linux:
xdg-open library/saved/gallery.html

---

## Options

-dir     directory to scan  
-out     output HTML filename  
-r       recurse into subdirectories  
-sort    name | mtime | size  
-desc    sort descending  
-title   page title  

Example:

pixdex -dir images -r -sort mtime -desc

---

## Why pixdex?

pixdex was built to support large generative art and rendering workflows where quickly reviewing output matters more than managing a photo library.

No databases. No thumbnails. No server.

Just a fast visual index.

---

## License

MIT
