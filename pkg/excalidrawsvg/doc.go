// Package excalidrawsvg renders Excalidraw scenes to static SVG in pure Go.
//
// # Native rendering
//
// Render reproduces the export of the bundled Excalidraw 0.18.1 package
// without a browser. It ports the parts of rough.js that draw Excalidraw's
// hand-drawn shapes, perfect-freehand for freedraw strokes, and Excalidraw's
// own shape, bounds, arrowhead, and text layout code. A shape's element seed
// drives the same pseudo-random sequence as the reference, so the strokes match
// the browser export closely.
//
// # Safety
//
// Every author-controlled string is escaped, colors must use a recognized
// color syntax, element ids never reach the SVG, and embedded images must be
// bounded base64 PNG, JPEG, GIF, or WebP data whose bytes match the declared
// type. Fonts come only from the bundled Excalidraw font manifest.
//
// # Third-party code
//
// rough.js, hachure-fill, points-on-curve, and points-on-path are MIT
// licensed, copyright (c) 2019 Preet Shihn. perfect-freehand is MIT licensed,
// copyright (c) 2021 Stephen Ruiz Ltd. See third_party/roughjs and
// third_party/perfect-freehand for the license texts.
package excalidrawsvg
