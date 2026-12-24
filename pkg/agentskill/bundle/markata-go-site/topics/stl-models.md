# Dropper-hosted STL Models

Use this topic when a post embeds a 3D STL model.

Use Markdown image syntax for STL files on a trusted Dropper host:

```markdown
![Part name](https://dropper.waylonwalker.com/file/part.stl)
```

Markata renders a WebP poster from Dropper's preview API. Selecting the poster
loads the STL and an interactive browser viewer in the same page. Drag or use
arrow keys to rotate. Scroll or press **+**/**−** to zoom; press **0** to
reset to isometric. Use **Home** to restore the isometric view; the stage
overlay provides **Fit**, **Full screen**, and **Close**. Choose a mouse layout
below the viewer and expand **Help** to see its chords and the active chord.
The site build and editor preview use the same rendering. Dropper must allow
the page origin through CORS. For published local models use
`![Part](/assets/models/part.stl)` with the file under the configured static
assets directory. Relative URLs follow browser URL resolution. Direct HTTP(S)
STL links use CORS without cross-origin credentials and do not request a
Dropper poster. Go workspace preview reads contained STL assets (up to 64 MiB)
through the authenticated parent editor. Root-relative URLs work without a
known page slug; page-relative URLs require an active post with a known slug.
STL is the only enabled model format. Do not use or promise 3MF, G-code, STEP,
OBJ, or glTF viewers until the viewer adapter registry enables them; those
images stay ordinary images.
