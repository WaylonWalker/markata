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
STL and 3MF (`![Part](/assets/models/part.3mf)`, including Bambu/Orca
projects) are the enabled model formats; a local 3MF's embedded thumbnail
becomes the poster. Do not use or promise G-code, sliced `.gcode.3mf`, STEP,
OBJ, or glTF viewers until the viewer adapter registry enables them; those
images stay ordinary images.

## Navigation and scrolling

Readers start in **Auto**, which detects a mouse, trackpad, or touch screen,
and the browser remembers a reader's own choice. Set an author default with
`model_navigation` frontmatter for one post, or for the whole site:

```toml
[markata-go.md_video]
model_navigation = "auto"
```

Valid layouts are `auto`, `slicer`, `trackpad`, `solidworks`, `fusion`,
`onshape`, `blender`, `tinkercad`, and `three`. Another config value stops the
build; an unknown frontmatter value is ignored. The wheel scrolls the page
until the reader clicks or taps the viewer (keyboard focus enables keys only); Ctrl+scroll always
zooms. Keys: arrows rotate, Shift+arrows pan, **0**–**6** standard views,
**F** fits, **?** opens Help, **Esc** releases the viewer.

## Labels and appearance

When the alt text is a file name (a Dropper UUID), put a human name on the
caption line directly below the image; the viewer uses it as the label:

```markdown
![b21e74c9-c4ed-45f2-878d-61d752d28863.stl](https://dropper.waylonwalker.com/file/b21e74c9-c4ed-45f2-878d-61d752d28863.stl)
wall hanger
```

Add `edges=0` to the model URL to hide feature edges, or `grid=1` for a 10 mm
grid. Restyle with the `--md-model-bg`, `--md-model-color`, `--md-model-edge`,
`--md-model-grid`, `--md-model-shadow`, and `--md-model-aspect` CSS custom
properties; the viewer re-reads them when the theme or palette changes.
