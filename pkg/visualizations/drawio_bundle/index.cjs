Object.defineProperty(exports, Symbol.toStringTag, { value: "Module" });
// src/core/svg.ts
var NAME$1 = /^[a-zA-Z][a-zA-Z0-9:_-]*$/;
function el(tag, attrs = {}, children = []) {
	if (!NAME$1.test(tag)) throw new Error(`Invalid SVG tag name: ${tag}`);
	return {
		tag,
		attrs,
		children: children.filter((child) => !!child)
	};
}
function txt(text) {
	return { text };
}
function escapeText(value) {
	return value.replace(/[&<>]/g, (ch) => ch === "&" ? "&amp;" : ch === "<" ? "&lt;" : "&gt;");
}
function escapeAttr(value) {
	return value.replace(/[&<>"']/g, (ch) => {
		switch (ch) {
			case "&": return "&amp;";
			case "<": return "&lt;";
			case ">": return "&gt;";
			case "\"": return "&quot;";
			default: return "&#39;";
		}
	});
}
/**
* Numbers rounded to two decimals: enough for a screen, and it keeps the
* output identical across engines whose floating point differs in the last bits.
*/
function num$1(value) {
	if (!Number.isFinite(value)) return "0";
	const rounded = Math.round(value * 100) / 100;
	return Object.is(rounded, -0) ? "0" : String(rounded);
}
function attrString(attrs) {
	let out = "";
	for (const [name, value] of Object.entries(attrs)) {
		if (value === null || value === void 0 || value === false) continue;
		if (!NAME$1.test(name)) throw new Error(`Invalid SVG attribute name: ${name}`);
		if (value === true) out += ` ${name}=""`;
		else if (typeof value === "number") out += ` ${name}="${num$1(value)}"`;
		else out += ` ${name}="${escapeAttr(value)}"`;
	}
	return out;
}
function serialize(node) {
	if ("text" in node) return escapeText(node.text);
	const attrs = attrString(node.attrs);
	if (node.children.length === 0) return `<${node.tag}${attrs}/>`;
	return `<${node.tag}${attrs}>${node.children.map(serialize).join("")}</${node.tag}>`;
}
/** Path data from a list of commands; numbers formatted with {@link num}. */
var PathBuilder = class {
	constructor() {
		this.parts = [];
	}
	moveTo(x, y) {
		this.parts.push(`M${num$1(x)},${num$1(y)}`);
		return this;
	}
	lineTo(x, y) {
		this.parts.push(`L${num$1(x)},${num$1(y)}`);
		return this;
	}
	curveTo(c1x, c1y, c2x, c2y, x, y) {
		this.parts.push(`C${num$1(c1x)},${num$1(c1y)} ${num$1(c2x)},${num$1(c2y)} ${num$1(x)},${num$1(y)}`);
		return this;
	}
	quadTo(cx, cy, x, y) {
		this.parts.push(`Q${num$1(cx)},${num$1(cy)} ${num$1(x)},${num$1(y)}`);
		return this;
	}
	arcTo(rx, ry, rotation, largeArc, sweep, x, y) {
		this.parts.push(`A${num$1(rx)},${num$1(ry)} ${num$1(rotation)} ${largeArc ? 1 : 0},${sweep ? 1 : 0} ${num$1(x)},${num$1(y)}`);
		return this;
	}
	close() {
		this.parts.push("Z");
		return this;
	}
	toString() {
		return this.parts.join(" ");
	}
};
// src/core/text.ts
var LINE_HEIGHT = 1.25;
var ASCII_WIDTHS = [
	278,
	278,
	355,
	556,
	556,
	889,
	667,
	191,
	333,
	333,
	389,
	584,
	278,
	333,
	278,
	278,
	556,
	556,
	556,
	556,
	556,
	556,
	556,
	556,
	556,
	556,
	278,
	278,
	584,
	584,
	584,
	556,
	1015,
	667,
	667,
	722,
	722,
	667,
	611,
	778,
	722,
	278,
	500,
	667,
	556,
	833,
	722,
	778,
	667,
	778,
	722,
	667,
	611,
	722,
	667,
	944,
	667,
	667,
	611,
	278,
	278,
	278,
	469,
	556,
	333,
	556,
	556,
	500,
	556,
	556,
	278,
	556,
	556,
	222,
	222,
	500,
	222,
	833,
	556,
	556,
	556,
	556,
	333,
	500,
	278,
	556,
	500,
	722,
	500,
	500,
	500,
	334,
	260,
	334,
	584
];
var SYSTEM_FONT_FACTOR = 1.06;
var CYRILLIC_NARROW = new Set("гзтэсеё".split(""));
var CYRILLIC_WIDE = new Set("жмшщюыЖМШЩЮЫФф".split(""));
function glyphWidth(ch) {
	const code = ch.codePointAt(0) ?? 0;
	if (code >= 32 && code <= 126) return ASCII_WIDTHS[code - 32] ?? 556;
	if (code >= 1024 && code <= 1279) {
		if (CYRILLIC_WIDE.has(ch)) return 800;
		if (CYRILLIC_NARROW.has(ch)) return 470;
		return ch === ch.toUpperCase() ? 690 : 545;
	}
	if (code >= 11904 && code <= 40959 || code >= 44032 && code <= 55215 || code >= 63744 && code <= 64255 || code >= 65280 && code <= 65519 || code >= 127744 && code <= 129791) return 1e3;
	if (code === 8212 || code === 8230) return 1e3;
	if (code === 8211) return 556;
	if (code === 160) return 278;
	return 600;
}
/**
* Measures with a table of glyph widths. Deterministic, which also makes it
* the measurer for tests and snapshots.
*/
var approximateMeasurer = (text, font) => {
	let units = 0;
	for (const ch of text) units += glyphWidth(ch);
	let width = units / 1e3 * font.size * SYSTEM_FONT_FACTOR;
	if (font.weight === "bold") width *= 1.07;
	return {
		width,
		height: font.size * LINE_HEIGHT
	};
};
var canvasContext;
function context() {
	if (canvasContext !== void 0) return canvasContext;
	canvasContext = null;
	try {
		const g = globalThis;
		if (g.navigator?.userAgent?.includes("jsdom")) return canvasContext;
		if (typeof g.OffscreenCanvas === "function") canvasContext = new g.OffscreenCanvas(1, 1).getContext("2d");
		else if (g.document && typeof g.document.createElement === "function") canvasContext = g.document.createElement("canvas").getContext("2d");
		if (canvasContext && canvasContext.measureText("M").width <= 0) canvasContext = null;
	} catch {
		canvasContext = null;
	}
	return canvasContext;
}
function cssFont(font) {
	return `${font.style === "italic" ? "italic " : ""}${font.weight === "bold" ? "bold " : ""}${font.size}px ${font.family}`;
}
function cached(measure) {
	const cache = /* @__PURE__ */ new Map();
	return (text, font) => {
		const key = `${cssFont(font)}\u0000${text}`;
		let size = cache.get(key);
		if (!size) {
			size = measure(text, font);
			if (cache.size > 5e3) cache.clear();
			cache.set(key, size);
		}
		return size;
	};
}
/**
* The best measurer the environment offers: a canvas when there is one,
* otherwise the glyph table.
*/
function defaultMeasurer() {
	const ctx = context();
	if (!ctx) return approximateMeasurer;
	return cached((text, font) => {
		ctx.font = cssFont(font);
		return {
			width: ctx.measureText(text).width,
			height: font.size * LINE_HEIGHT
		};
	});
}
// src/style.ts
/**
* Values of a cell's style, read safely: colours are validated, numbers
* bounded. What the file does not set falls back to a CSS custom property,
* so a page can retheme diagrams that use the default colours.
*/
var NAMED = /^[a-zA-Z]{3,24}$/;
var HEX = /^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/;
var NUMBER = String.raw`\s*[+-]?(?:\d+\.?\d*|\.\d+)(?:%|deg)?\s*`;
var FUNCTION = new RegExp(`^(?:rgba?|hsla?)\\((?:${NUMBER},){2,3}${NUMBER}\\)$|^(?:rgba?|hsla?)\\((?:${NUMBER}){3}(?:/${NUMBER})?\\)$`, "i");
/** A plain colour value — hex, a name, `rgb()`/`hsl()` of numbers — or undefined. */
function safeColor(value) {
	if (value === void 0) return void 0;
	const v = value.trim();
	if (HEX.test(v) || FUNCTION.test(v)) return v;
	if (NAMED.test(v) && !/^(?:inherit|initial|unset|revert|var|url|expression|none|default)$/i.test(v)) return v;
}
/** Variable name → light default: the colours used where the file sets none. */
var VARIABLES = {
	"--drawio-font-family": "Helvetica, Arial, sans-serif",
	"--drawio-background": "transparent",
	"--drawio-fill": "#ffffff",
	"--drawio-stroke": "#000000",
	"--drawio-text": "#000000",
	"--drawio-label-background": "#ffffff",
	"--drawio-placeholder": "#9ca3af"
};
function v(name) {
	return `var(${name}, ${VARIABLES[name]})`;
}
/**
* A colour from the style: `none` (draw nothing), the file's colour, or the
* themeable default. `default` is draw.io's own word for "the theme's colour".
*/
function colorOf(style, key, fallback) {
	const raw = style[key];
	if (raw === void 0 || raw === "" || raw === "default") return fallback;
	if (raw === "none") return "none";
	return safeColor(raw) ?? fallback;
}
function numberOf(style, key, fallback, min = -1e6, max = 1e6) {
	const raw = style[key];
	const n = raw === void 0 ? NaN : Number(raw);
	return Number.isFinite(n) ? Math.min(max, Math.max(min, n)) : fallback;
}
function flagOf(style, key, fallback = false) {
	const raw = style[key];
	return raw === void 0 ? fallback : raw === "1" || raw === "true";
}
/** A dash pattern of numbers only. */
function dashOf(style, width) {
	if (!flagOf(style, "dashed")) return void 0;
	const pattern = style.dashPattern;
	if (pattern && /^[\d.\s]+$/.test(pattern)) return pattern.trim().split(/\s+/).map((n) => Number(n) * width).join(" ");
	return `${3 * width} ${3 * width}`;
}
function stylesheet(rootId) {
	const r = `#${rootId}`;
	return [
		`${r}{font-family:${v("--drawio-font-family")};background:${v("--drawio-background")}}`,
		`${r} text{white-space:pre}`,
		`${r} a{cursor:pointer}`
	].join("");
}
// src/edges.ts
/**
* Connectors: where they leave and enter shapes, how they bend, and the
* markers at their ends.
*/
var centre = (b) => ({
	x: b.x + b.width / 2,
	y: b.y + b.height / 2
});
/** Where a line from the centre of `b` towards `to` crosses the outline of its shape. */
function perimeter(b, shape, to) {
	const c = centre(b);
	const dx = to.x - c.x;
	const dy = to.y - c.y;
	if (dx === 0 && dy === 0) return c;
	const hw = b.width / 2;
	const hh = b.height / 2;
	if (shape === "ellipse" || shape === "doubleEllipse" || shape === "orShape" || shape === "xorShape") {
		const t = 1 / Math.sqrt(dx * dx / (hw * hw || 1) + dy * dy / (hh * hh || 1));
		return {
			x: c.x + dx * t,
			y: c.y + dy * t
		};
	}
	if (shape === "rhombus") {
		const t = 1 / (Math.abs(dx) / (hw || 1) + Math.abs(dy) / (hh || 1));
		return {
			x: c.x + dx * t,
			y: c.y + dy * t
		};
	}
	const t = Math.min(dx === 0 ? Infinity : hw / Math.abs(dx), dy === 0 ? Infinity : hh / Math.abs(dy));
	return {
		x: c.x + dx * t,
		y: c.y + dy * t
	};
}
function portPoint(t) {
	if (!t.port) return void 0;
	return {
		x: t.bounds.x + t.port.x * t.bounds.width,
		y: t.bounds.y + t.port.y * t.bounds.height
	};
}
/** The side of the bounds a point on its outline is on. */
function sideOf(b, p) {
	return [...[
		["left", Math.abs(p.x - b.x)],
		["right", Math.abs(p.x - b.x - b.width)],
		["top", Math.abs(p.y - b.y)],
		["bottom", Math.abs(p.y - b.y - b.height)]
	]].sort((a, b2) => a[1] - b2[1])[0][0];
}
/** Where an orthogonal connector leaves `b` towards `to`. */
function orthogonalExit(t, to) {
	const port = portPoint(t);
	if (port) return port;
	const b = t.bounds;
	const c = centre(b);
	if (to.x >= b.x && to.x <= b.x + b.width && (to.y < b.y || to.y > b.y + b.height)) return {
		x: to.x,
		y: to.y < b.y ? b.y : b.y + b.height
	};
	if (to.y >= b.y && to.y <= b.y + b.height && (to.x < b.x || to.x > b.x + b.width)) return {
		x: to.x < b.x ? b.x : b.x + b.width,
		y: to.y
	};
	const dx = to.x - c.x;
	const dy = to.y - c.y;
	if (Math.abs(dx) * b.height >= Math.abs(dy) * b.width) return {
		x: dx > 0 ? b.x + b.width : b.x,
		y: c.y
	};
	return {
		x: c.x,
		y: dy > 0 ? b.y + b.height : b.y
	};
}
/** Adds corners so every segment is horizontal or vertical; `startHorizontal` says which way the first leaves. */
function orthogonalise(points, startHorizontal) {
	const out = [points[0]];
	let horizontal = startHorizontal;
	for (let i = 1; i < points.length; i++) {
		const a = out[out.length - 1];
		const b = points[i];
		if (Math.abs(a.x - b.x) > .01 && Math.abs(a.y - b.y) > .01) out.push(horizontal ? {
			x: b.x,
			y: a.y
		} : {
			x: a.x,
			y: b.y
		});
		out.push(b);
		const prev = out[out.length - 2];
		horizontal = Math.abs(prev.y - b.y) > .01;
	}
	return dedupe(out);
}
function dedupe(points) {
	const out = [];
	for (const p of points) {
		const last = out[out.length - 1];
		if (last && Math.abs(last.x - p.x) < .01 && Math.abs(last.y - p.y) < .01) continue;
		out.push(p);
	}
	return out;
}
/**
* The points a connector passes through: from its source (a shape, or a
* loose point) through its waypoints to its target.
*/
function route(source, target, waypoints, style) {
	const edgeStyle = style.edgeStyle ?? "";
	const isTerminal = (t) => "bounds" in t;
	const anchor = (t) => isTerminal(t) ? centre(t.bounds) : t;
	if (edgeStyle === "entityRelationEdgeStyle" && isTerminal(source) && isTerminal(target)) {
		const seg = numberOf(style, "segment", 30, 0, 200);
		const s = source.bounds;
		const t = target.bounds;
		if (Math.min(s.x + s.width, t.x + t.width) - Math.max(s.x, t.x) > 0 && !portPoint(source) && !portPoint(target)) {
			const x = Math.max(s.x + s.width, t.x + t.width) + seg;
			const sp = {
				x: s.x + s.width,
				y: centre(s).y
			};
			const tp = {
				x: t.x + t.width,
				y: centre(t).y
			};
			return dedupe([
				sp,
				{
					x,
					y: sp.y
				},
				{
					x,
					y: tp.y
				},
				tp
			]);
		}
		const leftToRight = centre(s).x <= centre(t).x;
		const sp = portPoint(source) ?? {
			x: leftToRight ? s.x + s.width : s.x,
			y: centre(s).y
		};
		const tp = portPoint(target) ?? {
			x: leftToRight ? t.x : t.x + t.width,
			y: centre(t).y
		};
		const sx = sp.x + (leftToRight ? seg : -seg);
		const tx = tp.x + (leftToRight ? -seg : seg);
		return dedupe([
			sp,
			{
				x: sx,
				y: sp.y
			},
			{
				x: tx,
				y: tp.y
			},
			tp
		]);
	}
	if (edgeStyle === "orthogonalEdgeStyle" || edgeStyle === "elbowEdgeStyle" || edgeStyle === "segmentEdgeStyle") {
		const firstTarget = waypoints[0] ?? anchor(target);
		const lastSource = waypoints[waypoints.length - 1] ?? anchor(source);
		const start = isTerminal(source) ? orthogonalExit(source, firstTarget) : source;
		const end = isTerminal(target) ? orthogonalExit(target, lastSource) : target;
		if (waypoints.length === 0) {
			const vertical = edgeStyle === "elbowEdgeStyle" ? style.elbow === "vertical" : isTerminal(source) && (sideOf(source.bounds, start) === "top" || sideOf(source.bounds, start) === "bottom");
			if (start.x === end.x || start.y === end.y) return dedupe([start, end]);
			if (vertical !== (isTerminal(target) && (sideOf(target.bounds, end) === "top" || sideOf(target.bounds, end) === "bottom"))) return dedupe([
				start,
				vertical ? {
					x: start.x,
					y: end.y
				} : {
					x: end.x,
					y: start.y
				},
				end
			]);
			if (vertical) {
				const my = (start.y + end.y) / 2;
				return dedupe([
					start,
					{
						x: start.x,
						y: my
					},
					{
						x: end.x,
						y: my
					},
					end
				]);
			}
			const mx = (start.x + end.x) / 2;
			return dedupe([
				start,
				{
					x: mx,
					y: start.y
				},
				{
					x: mx,
					y: end.y
				},
				end
			]);
		}
		const startHorizontal = isTerminal(source) ? !(sideOf(source.bounds, start) === "top" || sideOf(source.bounds, start) === "bottom") : Math.abs(firstTarget.x - start.x) >= Math.abs(firstTarget.y - start.y);
		return orthogonalise([
			start,
			...waypoints,
			end
		], startHorizontal);
	}
	const first = waypoints[0] ?? anchor(target);
	const last = waypoints[waypoints.length - 1] ?? anchor(source);
	const start = isTerminal(source) ? portPoint(source) ?? perimeter(source.bounds, source.shape, first) : source;
	const end = isTerminal(target) ? portPoint(target) ?? perimeter(target.bounds, target.shape, last) : target;
	return dedupe([
		start,
		...waypoints,
		end
	]);
}
/** A path through the points: straight, with rounded corners, or curved. */
function edgePath(points, style) {
	const p = new PathBuilder();
	if (points.length === 0) return "";
	p.moveTo(points[0].x, points[0].y);
	if (style.curved === "1" && points.length > 2) {
		for (let i = 1; i < points.length - 1; i++) {
			const c = points[i];
			const n = points[i + 1];
			const end = i === points.length - 2 ? n : {
				x: (c.x + n.x) / 2,
				y: (c.y + n.y) / 2
			};
			p.quadTo(c.x, c.y, end.x, end.y);
		}
		return p.toString();
	}
	const radius = style.rounded === "1" ? numberOf(style, "arcSize", 20, 0, 200) / 2 : 0;
	for (let i = 1; i < points.length; i++) {
		const c = points[i];
		const n = points[i + 1];
		if (radius > 0 && n) {
			const a = points[i - 1];
			const inLen = Math.hypot(c.x - a.x, c.y - a.y);
			const outLen = Math.hypot(n.x - c.x, n.y - c.y);
			const r = Math.min(radius, inLen / 2, outLen / 2);
			if (r > .5) {
				const b1 = {
					x: c.x - (c.x - a.x) / inLen * r,
					y: c.y - (c.y - a.y) / inLen * r
				};
				const b2 = {
					x: c.x + (n.x - c.x) / outLen * r,
					y: c.y + (n.y - c.y) / outLen * r
				};
				p.lineTo(b1.x, b1.y).quadTo(c.x, c.y, b2.x, b2.y);
				continue;
			}
		}
		p.lineTo(c.x, c.y);
	}
	return p.toString();
}
/** How far a marker reaches back from the tip: the line stops there. */
function markerInset(type, size) {
	switch (type) {
		case "classic":
		case "classicThin": return size * 1.2;
		case "block":
		case "blockThin": return size * 1.6;
		case "diamond":
		case "diamondThin": return size * 2.2;
		case "oval":
		case "circle": return size;
		default: return 0;
	}
}
/**
* The marker at the end of a connector whose last segment points along `d`
* (a unit vector) to `tip`. `fill` is `true` for the solid variant.
*/
function marker(type, tip, d, size, fill, stroke, width) {
	if (!type || type === "none") return [];
	const n = {
		x: -d.y,
		y: d.x
	};
	const at = (back, side) => [tip.x - d.x * back + n.x * side, tip.y - d.y * back + n.y * side];
	const shape = (pts, closed, solid) => {
		const p = new PathBuilder();
		pts.forEach(([x, y], i) => i === 0 ? p.moveTo(x, y) : p.lineTo(x, y));
		if (closed) p.close();
		return el("path", {
			d: p.toString(),
			fill: closed ? solid ? stroke : "var(--drawio-label-background, #ffffff)" : "none",
			stroke,
			"stroke-width": width,
			"stroke-linejoin": "round",
			"stroke-linecap": "round"
		});
	};
	const len = size * 1.6;
	const half = size * (type.endsWith("Thin") ? .45 : .7);
	switch (type) {
		case "classic":
		case "classicThin": return [shape([
			at(0, 0),
			at(len, half),
			at(len * .75, 0),
			at(len, -half)
		], true, fill)];
		case "block":
		case "blockThin": return [shape([
			at(0, 0),
			at(len, half),
			at(len, -half)
		], true, fill)];
		case "open":
		case "openThin": return [shape([
			at(len, half),
			at(0, 0),
			at(len, -half)
		], false, false)];
		case "async": return [shape([
			at(0, 0),
			at(len, half),
			at(len, 0)
		], true, fill)];
		case "diamond":
		case "diamondThin": return [shape([
			at(0, 0),
			at(len * .7, half),
			at(len * 1.4, 0),
			at(len * .7, -half)
		], true, fill)];
		case "oval":
		case "circle": {
			const [cx, cy] = at(size / 2, 0);
			return [el("circle", {
				cx,
				cy,
				r: size / 2,
				fill: fill ? stroke : "var(--drawio-label-background, #ffffff)",
				stroke,
				"stroke-width": width
			})];
		}
		case "dash": return [shape([at(size, size), at(size, -size)], false, false)];
		case "cross": return [shape([at(len, half), at(0, -half)], false, false), shape([at(len, -half), at(0, half)], false, false)];
		case "ERone": return [shape([at(size * 1.6, size), at(size * 1.6, -size)], false, false)];
		case "ERmandOne": return [shape([at(size * 1.2, size), at(size * 1.2, -size)], false, false), shape([at(size * 2, size), at(size * 2, -size)], false, false)];
		case "ERmany": return [shape([
			at(0, size),
			at(size * 1.6, 0),
			at(0, -size)
		], false, false)];
		case "ERoneToMany": return [shape([
			at(0, size),
			at(size * 1.6, 0),
			at(0, -size)
		], false, false), shape([at(size * 2, size), at(size * 2, -size)], false, false)];
		case "ERzeroToMany": {
			const [cx, cy] = at(size * 2.6, 0);
			return [shape([
				at(0, size),
				at(size * 1.6, 0),
				at(0, -size)
			], false, false), el("circle", {
				cx,
				cy,
				r: size * .6,
				fill: "var(--drawio-label-background, #ffffff)",
				stroke,
				"stroke-width": width
			})];
		}
		case "ERzeroToOne": {
			const [cx, cy] = at(size * 2.6, 0);
			return [shape([at(size * 1.2, size), at(size * 1.2, -size)], false, false), el("circle", {
				cx,
				cy,
				r: size * .6,
				fill: "var(--drawio-label-background, #ffffff)",
				stroke,
				"stroke-width": width
			})];
		}
		default: return [shape([
			at(len, half),
			at(0, 0),
			at(len, -half)
		], false, false)];
	}
}
/** The point at `fraction` (0…1) of a path's length, and the direction there. */
function along(points, fraction) {
	let total = 0;
	for (let i = 1; i < points.length; i++) total += Math.hypot(points[i].x - points[i - 1].x, points[i].y - points[i - 1].y);
	let left = total * Math.min(1, Math.max(0, fraction));
	for (let i = 1; i < points.length; i++) {
		const a = points[i - 1];
		const b = points[i];
		const len = Math.hypot(b.x - a.x, b.y - a.y);
		if (left <= len && len > 0) return {
			point: {
				x: a.x + (b.x - a.x) * left / len,
				y: a.y + (b.y - a.y) * left / len
			},
			dir: {
				x: (b.x - a.x) / len,
				y: (b.y - a.y) / len
			}
		};
		left -= len;
	}
	const a = points[points.length - 2] ?? points[0];
	const b = points[points.length - 1];
	const len = Math.hypot(b.x - a.x, b.y - a.y) || 1;
	return {
		point: b,
		dir: {
			x: (b.x - a.x) / len,
			y: (b.y - a.y) / len
		}
	};
}
// src/errors.ts
/**
* The one error the package throws for a file it cannot read or draw.
*
* A draw.io file is usually saved by a tool, but edited or generated often enough
* that the useful answer to "it does not render" is where and why.
*/
var DrawioError = class extends Error {
	/**
	* @param message What is wrong, in a sentence.
	* @param line 1-based line of the file, or 0 when the error is about the whole file.
	* @param column 1-based column, or 0 when unknown.
	* @param hint What to do about it, when there is an obvious answer.
	*/
	constructor(message, line = 0, column = 0, hint) {
		super(line > 0 ? `${message} (line ${line}${column > 0 ? `, column ${column}` : ""})` : message);
		this.line = line;
		this.column = column;
		this.hint = hint;
		this.name = "DrawioError";
	}
};
// src/label.ts
var ENTITIES$1 = {
	amp: "&",
	lt: "<",
	gt: ">",
	quot: "\"",
	apos: "'",
	nbsp: "\xA0",
	ndash: "–",
	mdash: "—",
	hellip: "…",
	laquo: "«",
	raquo: "»",
	copy: "©",
	reg: "®",
	trade: "™",
	bull: "•",
	middot: "·",
	deg: "°",
	times: "×",
	rarr: "→",
	larr: "←",
	euro: "€"
};
function decodeEntities(text) {
	return text.replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (whole, body) => {
		if (body[0] === "#") {
			const code = body[1] === "x" || body[1] === "X" ? parseInt(body.slice(2), 16) : parseInt(body.slice(1), 10);
			return code > 0 && code <= 1114111 && !(code >= 55296 && code <= 57343) ? String.fromCodePoint(code) : whole;
		}
		return ENTITIES$1[body.toLowerCase()] ?? whole;
	});
}
/** Plain text (`html=0`): lines at newlines. */
function plainLines(text) {
	return text.split(/\r\n|\r|\n/).map((t) => t ? [{ text: t }] : []);
}
var BLOCK = /* @__PURE__ */ new Set([
	"div",
	"p",
	"li",
	"h1",
	"h2",
	"h3",
	"h4",
	"h5",
	"h6",
	"tr",
	"ul",
	"ol",
	"table",
	"blockquote",
	"pre"
]);
var FONT_SIZES = [
	10,
	13,
	16,
	18,
	24,
	32,
	48
];
function styleOf(style) {
	const out = {};
	for (const decl of style.split(";")) {
		const i = decl.indexOf(":");
		if (i < 0) continue;
		const k = decl.slice(0, i).trim().toLowerCase();
		const v = decl.slice(i + 1).trim();
		if (k === "color") out.color = safeColor(v);
		else if (k === "font-weight") out.bold = v === "bold" || Number(v) >= 600;
		else if (k === "font-style") out.italic = v === "italic" || v === "oblique";
		else if (k === "text-decoration" || k === "text-decoration-line") out.underline = v.includes("underline");
		else if (k === "font-size") {
			const px = /^([\d.]+)px$/.exec(v);
			if (px) out.size = Math.min(200, Number(px[1]));
		}
	}
	return out;
}
/** HTML label text → lines of styled runs. */
function htmlLines(html) {
	const lines = [[]];
	const stack = [];
	const current = () => Object.assign({}, ...stack.map((s) => s.style));
	const newline = () => {
		lines.push([]);
	};
	const blockBreak = () => {
		if (lines[lines.length - 1].length > 0) newline();
	};
	const add = (text) => {
		if (!text) return;
		const s = current();
		const run = { text };
		if (s.bold) run.bold = true;
		if (s.italic) run.italic = true;
		if (s.underline) run.underline = true;
		if (s.color) run.color = s.color;
		if (s.size) run.size = s.size;
		lines[lines.length - 1].push(run);
	};
	const re = /<!--[\s\S]*?-->|<\/?([a-zA-Z][a-zA-Z0-9]*)((?:\s+[^\s=>/]+(?:\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+))?)*)\s*\/?>|([^<]+)|</g;
	let m;
	while (m = re.exec(html)) {
		if (m[3] !== void 0 || m[0] === "<") {
			add(decodeEntities((m[3] ?? "<").replace(/[ \t\r\n]+/g, " ")));
			continue;
		}
		const tag = (m[1] ?? "").toLowerCase();
		if (!tag) continue;
		const closing = m[0][1] === "/";
		if (tag === "br") {
			newline();
			continue;
		}
		if (closing) {
			const i = stack.map((s) => s.tag).lastIndexOf(tag);
			if (i >= 0) stack.splice(i);
			if (BLOCK.has(tag)) blockBreak();
			continue;
		}
		if ([
			"script",
			"style",
			"title",
			"head"
		].includes(tag)) {
			const end = html.toLowerCase().indexOf(`</${tag}`, re.lastIndex);
			re.lastIndex = end < 0 ? html.length : end;
			continue;
		}
		if (BLOCK.has(tag)) blockBreak();
		const attrs = m[2] ?? "";
		const attrOf = (name) => new RegExp(`\\s${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s>]+))`, "i").exec(attrs);
		const style = {};
		if (tag === "b" || tag === "strong" || /^h[1-6]$/.test(tag)) style.bold = true;
		if (tag === "i" || tag === "em") style.italic = true;
		if (tag === "u") style.underline = true;
		const css = attrOf("style");
		if (css) Object.assign(style, styleOf(decodeEntities(css[1] ?? css[2] ?? css[3] ?? "")));
		if (tag === "font") {
			const color = attrOf("color");
			const c = color && safeColor(decodeEntities(color[1] ?? color[2] ?? color[3] ?? ""));
			if (c) style.color = c;
			const size = attrOf("size");
			const n = size ? Number(size[1] ?? size[2] ?? size[3]) : NaN;
			if (n >= 1 && n <= 7) style.size = FONT_SIZES[n - 1];
		}
		if (tag === "li") add("• ");
		if (!(/\/>$/.test(m[0]) || [
			"img",
			"hr",
			"input",
			"wbr",
			"meta",
			"link"
		].includes(tag))) stack.push({
			tag,
			style
		});
	}
	while (lines.length > 1 && lines[lines.length - 1].every((r) => !r.text.trim())) lines.pop();
	while (lines.length > 1 && lines[0].every((r) => !r.text.trim())) lines.shift();
	return lines.map((l) => trimLine(l));
}
function trimLine(line) {
	const out = line.map((r) => ({ ...r }));
	while (out.length > 0 && out[0].text.trim() === "") out.shift();
	while (out.length > 0 && out[out.length - 1].text.trim() === "") out.pop();
	if (out[0]) out[0].text = out[0].text.replace(/^ +/, "");
	if (out.length > 0) out[out.length - 1].text = out[out.length - 1].text.replace(/ +$/, "");
	return out;
}
function runFont(run, font) {
	return {
		...font,
		size: run.size ?? font.size,
		weight: run.bold ? "bold" : font.weight,
		style: run.italic ? "italic" : font.style
	};
}
function lineWidth(line, font, measure) {
	return line.reduce((w, r) => w + measure(r.text, runFont(r, font)).width, 0);
}
function lineHeight(line, font) {
	return Math.max(font.size, ...line.map((r) => r.size ?? font.size)) * 1.2;
}
/** Wraps lines at spaces to `max` pixels; a word wider than that keeps its own line. */
function wrapLines(lines, max, font, measure) {
	const out = [];
	for (const line of lines) {
		if (lineWidth(line, font, measure) <= max) {
			out.push(line);
			continue;
		}
		const words = [[]];
		for (const run of line) for (const part of run.text.split(/( +)/)) if (/^ +$/.test(part)) words.push([]);
		else if (part) words[words.length - 1].push({
			...run,
			text: part
		});
		let cur = [];
		let width = 0;
		for (const word of words) {
			if (word.length === 0) continue;
			const w = lineWidth(word, font, measure);
			const space = measure(" ", runFont(word[0], font)).width;
			if (cur.length > 0 && width + space + w > max) {
				out.push(cur);
				cur = [];
				width = 0;
			}
			if (cur.length > 0) {
				cur.push({
					...word[0],
					text: " "
				});
				width += space;
			}
			cur.push(...word);
			width += w;
		}
		out.push(cur);
	}
	return out;
}
// src/inflate.ts
/**
* Raw DEFLATE (RFC 1951) decompression and base64 decoding — what draw.io
* uses for compressed pages — without dependencies.
*
* Output is capped: a few kilobytes of compressed data can expand to
* gigabytes, and a diagram never needs that.
*/
var LENGTH_BASE = [
	3,
	4,
	5,
	6,
	7,
	8,
	9,
	10,
	11,
	13,
	15,
	17,
	19,
	23,
	27,
	31,
	35,
	43,
	51,
	59,
	67,
	83,
	99,
	115,
	131,
	163,
	195,
	227,
	258
];
var LENGTH_EXTRA = [
	0,
	0,
	0,
	0,
	0,
	0,
	0,
	0,
	1,
	1,
	1,
	1,
	2,
	2,
	2,
	2,
	3,
	3,
	3,
	3,
	4,
	4,
	4,
	4,
	5,
	5,
	5,
	5,
	0
];
var DIST_BASE = [
	1,
	2,
	3,
	4,
	5,
	7,
	9,
	13,
	17,
	25,
	33,
	49,
	65,
	97,
	129,
	193,
	257,
	385,
	513,
	769,
	1025,
	1537,
	2049,
	3073,
	4097,
	6145,
	8193,
	12289,
	16385,
	24577
];
var DIST_EXTRA = [
	0,
	0,
	0,
	0,
	1,
	1,
	2,
	2,
	3,
	3,
	4,
	4,
	5,
	5,
	6,
	6,
	7,
	7,
	8,
	8,
	9,
	9,
	10,
	10,
	11,
	11,
	12,
	12,
	13,
	13
];
var CODE_LENGTH_ORDER = [
	16,
	17,
	18,
	0,
	8,
	7,
	9,
	6,
	10,
	5,
	11,
	4,
	12,
	3,
	13,
	2,
	14,
	1,
	15
];
function huffman(lengths, n) {
	const counts = /* @__PURE__ */ new Uint16Array(16);
	for (let i = 0; i < n; i++) counts[lengths[i]]++;
	counts[0] = 0;
	const offsets = /* @__PURE__ */ new Uint16Array(16);
	for (let i = 1; i < 16; i++) offsets[i] = offsets[i - 1] + counts[i - 1];
	const symbols = new Uint16Array(n);
	for (let i = 0; i < n; i++) if (lengths[i]) symbols[offsets[lengths[i]]++] = i;
	return {
		counts,
		symbols
	};
}
var FIXED;
function fixed() {
	if (FIXED) return FIXED;
	const l = /* @__PURE__ */ new Uint8Array(288);
	for (let i = 0; i < 144; i++) l[i] = 8;
	for (let i = 144; i < 256; i++) l[i] = 9;
	for (let i = 256; i < 280; i++) l[i] = 7;
	for (let i = 280; i < 288; i++) l[i] = 8;
	const d = (/* @__PURE__ */ new Uint8Array(30)).fill(5);
	FIXED = {
		lit: huffman(l, 288),
		dist: huffman(d, 30)
	};
	return FIXED;
}
/** Inflates raw DEFLATE data. Throws on corrupt input or when the output would exceed `maxOutput` bytes. */
function inflateRaw(input, maxOutput = 5e7) {
	let pos = 0;
	let bitBuf = 0;
	let bitCount = 0;
	let out = new Uint8Array(Math.min(maxOutput, Math.max(1024, input.length * 4)));
	let outLen = 0;
	const corrupt = () => {
		throw new DrawioError("A compressed page is corrupt");
	};
	const bits = (n) => {
		while (bitCount < n) {
			if (pos >= input.length) corrupt();
			bitBuf |= input[pos++] << bitCount;
			bitCount += 8;
		}
		const v = bitBuf & (1 << n) - 1;
		bitBuf >>>= n;
		bitCount -= n;
		return v;
	};
	const ensure = (extra) => {
		if (outLen + extra <= out.length) return;
		if (outLen + extra > maxOutput) throw new DrawioError(`A compressed page expands beyond ${maxOutput} bytes`);
		let size = out.length * 2;
		while (size < outLen + extra) size *= 2;
		const next = new Uint8Array(Math.min(size, maxOutput));
		next.set(out.subarray(0, outLen));
		out = next;
	};
	const decode = (h) => {
		let code = 0;
		let first = 0;
		let index = 0;
		for (let len = 1; len < 16; len++) {
			code |= bits(1);
			const count = h.counts[len];
			if (code - count < first) return h.symbols[index + (code - first)];
			index += count;
			first += count;
			first <<= 1;
			code <<= 1;
		}
		return corrupt();
	};
	for (;;) {
		const last = bits(1);
		const type = bits(2);
		if (type === 0) {
			bitBuf = 0;
			bitCount = 0;
			if (pos + 4 > input.length) corrupt();
			const len = input[pos] | input[pos + 1] << 8;
			const nlen = input[pos + 2] | input[pos + 3] << 8;
			if ((len ^ 65535) !== nlen) corrupt();
			pos += 4;
			if (pos + len > input.length) corrupt();
			ensure(len);
			out.set(input.subarray(pos, pos + len), outLen);
			outLen += len;
			pos += len;
		} else if (type === 1 || type === 2) {
			let lit;
			let dist;
			if (type === 1) ({lit, dist} = fixed());
			else {
				const hlit = bits(5) + 257;
				const hdist = bits(5) + 1;
				const hclen = bits(4) + 4;
				const cl = /* @__PURE__ */ new Uint8Array(19);
				for (let i = 0; i < hclen; i++) cl[CODE_LENGTH_ORDER[i]] = bits(3);
				const clh = huffman(cl, 19);
				const lengths = new Uint8Array(hlit + hdist);
				for (let i = 0; i < hlit + hdist;) {
					const sym = decode(clh);
					if (sym < 16) lengths[i++] = sym;
					else {
						let repeat;
						let value = 0;
						if (sym === 16) {
							if (i === 0) corrupt();
							value = lengths[i - 1];
							repeat = 3 + bits(2);
						} else if (sym === 17) repeat = 3 + bits(3);
						else repeat = 11 + bits(7);
						if (i + repeat > hlit + hdist) corrupt();
						lengths.fill(value, i, i + repeat);
						i += repeat;
					}
				}
				lit = huffman(lengths.subarray(0, hlit), hlit);
				dist = huffman(lengths.subarray(hlit), hdist);
			}
			for (;;) {
				const sym = decode(lit);
				if (sym < 256) {
					ensure(1);
					out[outLen++] = sym;
				} else if (sym === 256) break;
				else {
					const li = sym - 257;
					if (li >= 29) corrupt();
					const length = LENGTH_BASE[li] + bits(LENGTH_EXTRA[li]);
					const di = decode(dist);
					if (di >= 30) corrupt();
					const distance = DIST_BASE[di] + bits(DIST_EXTRA[di]);
					if (distance > outLen) corrupt();
					ensure(length);
					for (let i = 0; i < length; i++, outLen++) out[outLen] = out[outLen - distance];
				}
			}
		} else corrupt();
		if (last) break;
	}
	return out.subarray(0, outLen);
}
var B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
var B64_INDEX = (/* @__PURE__ */ new Int16Array(128)).fill(-1);
for (let i = 0; i < 64; i++) B64_INDEX[B64.charCodeAt(i)] = i;
B64_INDEX["-".charCodeAt(0)] = 62;
B64_INDEX["_".charCodeAt(0)] = 63;
/** Decodes base64 (standard or URL-safe), ignoring whitespace. */
function base64Decode(text) {
	const clean = text.replace(/[\s=]/g, "");
	const out = new Uint8Array(Math.floor(clean.length * 3 / 4));
	let buf = 0;
	let n = 0;
	let o = 0;
	for (let i = 0; i < clean.length; i++) {
		const c = clean.charCodeAt(i);
		const v = c < 128 ? B64_INDEX[c] : -1;
		if (v < 0) throw new DrawioError("A compressed page is not valid base64");
		buf = buf << 6 | v;
		n += 6;
		if (n >= 8) {
			n -= 8;
			out[o++] = buf >> n & 255;
		}
	}
	return out.subarray(0, o);
}
/** UTF-8 bytes to a string. */
function utf8(bytes) {
	return new TextDecoder("utf-8").decode(bytes);
}
/**
* A compressed draw.io page — base64 of raw DEFLATE of the URI-encoded
* XML — back to its XML.
*/
function decompressPage(text, maxOutput) {
	const inflated = utf8(inflateRaw(base64Decode(text.trim()), maxOutput));
	try {
		return decodeURIComponent(inflated);
	} catch {
		return inflated;
	}
}
// src/xml.ts
/**
* A small XML reader and writer, written for draw.io files.
*
* Safe by construction: a document type declaration is refused (no external
* entities, no entity expansion), only the five predefined entities and
* character references are decoded, and size and depth are capped. Lossless
* enough to write a file back: elements of any namespace, attributes in their
* order, text, CDATA, comments and processing instructions are all kept — a
* file saved by another tool keeps its extensions after a round trip.
*/
var XML_NS = "http://www.w3.org/XML/1998/namespace";
var XMLNS_NS = "http://www.w3.org/2000/xmlns/";
var NAME_START = String.raw`A-Za-z_\u00C0-\u00D6\u00D8-\u00F6\u00F8-\u02FF\u0370-\u037D\u037F-\u1FFF\u200C-\u200D\u2070-\u218F\u2C00-\u2FEF\u3001-\uD7FF\uF900-\uFDCF\uFDF0-\uFFFD`;
var NAME_CHAR = String.raw`${NAME_START}\-.0-9\u00B7\u0300-\u036F\u203F-\u2040:`;
var NAME = new RegExp(`[${NAME_START}:][${NAME_CHAR}]*`, "y");
var ENTITIES = {
	lt: "<",
	gt: ">",
	amp: "&",
	quot: "\"",
	apos: "'"
};
function isChar(code) {
	return code === 9 || code === 10 || code === 13 || code >= 32 && code <= 55295 || code >= 57344 && code <= 65533 || code >= 65536 && code <= 1114111;
}
/** Parses an XML document. Throws {@link DrawioError} with the line and column of the fault. */
function parseXml(source, limits = {}) {
	const maxLength = limits.maxLength ?? 2e7;
	const maxElements = limits.maxElements ?? 2e5;
	const maxDepth = limits.maxDepth ?? 256;
	if (typeof source !== "string") throw new DrawioError("The diagram must be a string of XML");
	if (source.length > maxLength) throw new DrawioError(`The file has ${source.length} characters; the limit is ${maxLength}`);
	const text = source.charCodeAt(0) === 65279 ? source.slice(1) : source;
	let pos = 0;
	let elements = 0;
	const starts = [0];
	for (let i = text.indexOf("\n"); i >= 0; i = text.indexOf("\n", i + 1)) starts.push(i + 1);
	const position = (at) => {
		let lo = 0;
		let hi = starts.length - 1;
		while (lo < hi) {
			const mid = lo + hi + 1 >> 1;
			if (starts[mid] <= at) lo = mid;
			else hi = mid - 1;
		}
		return {
			line: lo + 1,
			column: at - starts[lo] + 1
		};
	};
	const fail = (message, at = pos, hint) => {
		const { line, column } = position(at);
		throw new DrawioError(message, line, column, hint);
	};
	const name = () => {
		NAME.lastIndex = pos;
		const m = NAME.exec(text);
		if (!m) fail("A name is expected here");
		pos += m[0].length;
		return m[0];
	};
	const spaces = () => {
		const start = pos;
		while (pos < text.length && /[ \t\r\n]/.test(text[pos])) pos++;
		return pos > start;
	};
	const expect = (literal) => {
		if (!text.startsWith(literal, pos)) fail(`"${literal}" is expected here`);
		pos += literal.length;
	};
	/** Decodes references in text or an attribute value; checks characters. */
	const decode = (raw, at, attribute) => {
		const literal = (part) => attribute ? part.replace(/\r\n|[\r\n\t]/g, " ") : part.replace(/\r\n?/g, "\n");
		let out = "";
		let last = 0;
		for (let i = 0; i < raw.length; i++) {
			const code = raw.charCodeAt(i);
			if (code === 38) {
				const end = raw.indexOf(";", i);
				if (end < 0) fail("An \"&\" must start a reference such as \"&amp;\"", at + i);
				const body = raw.slice(i + 1, end);
				let ch;
				if (body.startsWith("#x")) {
					const n = /^[0-9a-fA-F]+$/.test(body.slice(2)) ? parseInt(body.slice(2), 16) : NaN;
					ch = isChar(n) ? String.fromCodePoint(n) : void 0;
				} else if (body.startsWith("#")) {
					const n = /^[0-9]+$/.test(body.slice(1)) ? parseInt(body.slice(1), 10) : NaN;
					ch = isChar(n) ? String.fromCodePoint(n) : void 0;
				} else ch = ENTITIES[body];
				if (ch === void 0) fail(`"&${body};" is not a known reference`, at + i, "Only &lt; &gt; &amp; &quot; &apos; and &#…; are allowed.");
				out += literal(raw.slice(last, i)) + ch;
				i = end;
				last = end + 1;
				continue;
			}
			if (attribute && code === 60) fail("\"<\" is not allowed in an attribute value", at + i);
			if (!isChar(code) && !(code >= 55296 && code <= 57343)) fail("The file contains a character XML does not allow", at + i);
		}
		return out + literal(raw.slice(last));
	};
	/** A comment, instruction, CDATA section or doctype at `pos`; null for anything else. */
	const misc = (inContent) => {
		if (text.startsWith("<!--", pos)) {
			const end = text.indexOf("-->", pos + 4);
			if (end < 0) fail("A comment is never closed");
			const value = text.slice(pos + 4, end);
			if (value.includes("--")) fail("\"--\" is not allowed inside a comment");
			pos = end + 3;
			return {
				kind: "comment",
				value
			};
		}
		if (text.startsWith("<?", pos)) {
			const start = pos;
			pos += 2;
			const target = name();
			if (target.toLowerCase() === "xml" && start !== 0) fail("The XML declaration must come first", start);
			const end = text.indexOf("?>", pos);
			if (end < 0) fail("A processing instruction is never closed", start);
			const value = text.slice(pos, end).trim();
			pos = end + 2;
			return {
				kind: "instruction",
				target,
				value
			};
		}
		if (inContent && text.startsWith("<![CDATA[", pos)) {
			const end = text.indexOf("]]>", pos + 9);
			if (end < 0) fail("A CDATA section is never closed");
			const value = text.slice(pos + 9, end).replace(/\r\n?/g, "\n");
			pos = end + 3;
			return {
				kind: "cdata",
				value
			};
		}
		if (text.startsWith("<!DOCTYPE", pos) || text.startsWith("<!ENTITY", pos)) fail("Document type declarations are not accepted", pos, "Remove the <!DOCTYPE …> line: draw.io files do not need it.");
		return null;
	};
	const element = (parent, depth) => {
		if (depth > maxDepth) fail(`Elements are nested deeper than ${maxDepth} levels`);
		if (++elements > maxElements) fail(`The file has more than ${maxElements} elements`);
		const start = pos;
		expect("<");
		const qname = name();
		const raw = [];
		for (;;) {
			const had = spaces();
			if (text.startsWith("/>", pos) || text.startsWith(">", pos)) break;
			if (!had) fail("A space is expected between attributes");
			const at = pos;
			const attr = name();
			spaces();
			expect("=");
			spaces();
			const quote = text[pos];
			if (quote !== "\"" && quote !== "'") fail("An attribute value must be quoted");
			const end = text.indexOf(quote, pos + 1);
			if (end < 0) fail("An attribute value is never closed");
			const value = decode(text.slice(pos + 1, end), pos + 1, true);
			pos = end + 1;
			if (raw.some((a) => a.name === attr)) fail(`The attribute "${attr}" is repeated`, at);
			raw.push({
				name: attr,
				value,
				at
			});
		}
		let scope = parent;
		for (const a of raw) if (a.name === "xmlns" || a.name.startsWith("xmlns:")) {
			if (scope === parent) scope = new Map(parent);
			const prefix = a.name === "xmlns" ? "" : a.name.slice(6);
			if (prefix && a.value === "") fail(`The prefix "${prefix}" cannot be undeclared`, a.at);
			scope.set(prefix, a.value);
		}
		const resolve = (qn, at, attribute) => {
			const colon = qn.indexOf(":");
			if (colon < 0) return {
				ns: attribute ? "" : scope.get("") ?? "",
				local: qn
			};
			const prefix = qn.slice(0, colon);
			const local = qn.slice(colon + 1);
			if (prefix === "xml") return {
				ns: XML_NS,
				local
			};
			if (prefix === "xmlns") return {
				ns: XMLNS_NS,
				local
			};
			const ns = scope.get(prefix);
			if (ns === void 0) fail(`The prefix "${prefix}" is not declared`, at, `Add xmlns:${prefix}="…" to the root element.`);
			return {
				ns,
				local
			};
		};
		const own = resolve(qname, start + 1, false);
		const attributes = raw.map((a) => {
			if (a.name === "xmlns") return {
				name: a.name,
				value: a.value,
				ns: XMLNS_NS,
				local: "xmlns"
			};
			return {
				name: a.name,
				value: a.value,
				...resolve(a.name, a.at, true)
			};
		});
		const { line, column } = position(start);
		const node = {
			kind: "element",
			name: qname,
			...own,
			attributes,
			children: [],
			line,
			column
		};
		if (text.startsWith("/>", pos)) {
			pos += 2;
			return node;
		}
		pos += 1;
		for (;;) {
			if (pos >= text.length) fail(`<${qname}> is never closed`, start);
			const lt = text.indexOf("<", pos);
			if (lt !== pos) {
				const end = lt < 0 ? text.length : lt;
				const chunk = text.slice(pos, end);
				if (chunk.includes("]]>")) fail("\"]]>\" is not allowed in text", pos + chunk.indexOf("]]>"));
				node.children.push({
					kind: "text",
					value: decode(chunk, pos, false)
				});
				pos = end;
				continue;
			}
			if (text.startsWith("</", pos)) {
				pos += 2;
				const close = name();
				if (close !== qname) fail(`</${close}> closes <${qname}>`, pos - close.length - 2);
				spaces();
				expect(">");
				return node;
			}
			const other = misc(true);
			if (other) {
				node.children.push(other);
				continue;
			}
			node.children.push(element(scope, depth + 1));
		}
	};
	const prolog = [];
	const epilog = [];
	const base = /* @__PURE__ */ new Map([["xml", XML_NS]]);
	let root;
	for (;;) {
		spaces();
		if (pos >= text.length) break;
		const other = misc(false);
		if (other) {
			(root ? epilog : prolog).push(other);
			continue;
		}
		if (text[pos] !== "<") fail("Text is not allowed outside the root element");
		if (root) fail("A document has one root element");
		root = element(base, 1);
	}
	if (!root) fail("The file has no XML element", 0, "A draw.io file starts with <mxfile> or <mxGraphModel>.");
	return {
		prolog,
		root,
		epilog
	};
}
function attr(element, name, ns = "") {
	for (const a of element.attributes) if (a.local === name && a.ns === ns) return a.value;
}
function childElements(element, ns, local) {
	const out = [];
	for (const c of element.children) {
		if (c.kind !== "element") continue;
		if (ns !== void 0 && c.ns !== ns) continue;
		if (local !== void 0 && c.local !== local) continue;
		out.push(c);
	}
	return out;
}
/** The text of an element and its descendants, CDATA included. */
function textContent(element) {
	let out = "";
	for (const c of element.children) if (c.kind === "text" || c.kind === "cdata") out += c.value;
	else if (c.kind === "element") out += textContent(c);
	return out;
}
// src/model.ts
/**
* draw.io files: pages of mxGraph cells, read into plain data.
*
* Accepted: an `.drawio` file (`<mxfile>` with one or more `<diagram>`
* pages, each compressed or plain), a bare `<mxGraphModel>`, and an SVG
* exported with the diagram embedded (`.drawio.svg`).
*/
/** `a=1;b=2;ellipse;` → `{ a: '1', b: '2' }` and `['ellipse']`. */
function parseStyle(style) {
	const out = {};
	const names = [];
	for (const part of (style ?? "").split(";")) {
		const p = part.trim();
		if (!p) continue;
		const eq = p.indexOf("=");
		if (eq < 0) names.push(p);
		else out[p.slice(0, eq).trim()] = p.slice(eq + 1).trim();
	}
	return {
		style: out,
		names
	};
}
function num(v, fallback = 0) {
	const n = v === void 0 ? NaN : Number(v);
	return Number.isFinite(n) ? n : fallback;
}
function point(e) {
	return {
		x: num(attr(e, "x")),
		y: num(attr(e, "y"))
	};
}
function geometry(e) {
	if (!e) return void 0;
	const g = {
		x: num(attr(e, "x")),
		y: num(attr(e, "y")),
		width: num(attr(e, "width")),
		height: num(attr(e, "height")),
		relative: attr(e, "relative") === "1",
		points: []
	};
	for (const c of childElements(e)) {
		const as = attr(c, "as");
		if (c.local === "mxPoint") {
			if (as === "sourcePoint") g.sourcePoint = point(c);
			else if (as === "targetPoint") g.targetPoint = point(c);
			else if (as === "offset") g.offset = point(c);
		} else if (c.local === "Array" && as === "points") g.points = childElements(c, "", "mxPoint").map(point);
	}
	return g;
}
function readModel(model, page) {
	const root = childElements(model).find((c) => c.local === "root");
	const cells = /* @__PURE__ */ new Map();
	const order = [];
	for (const node of root ? childElements(root) : []) {
		let cellNode = node;
		let id = attr(node, "id");
		const data = {};
		let value = attr(node, "value") ?? "";
		if (node.local === "UserObject" || node.local === "object") {
			cellNode = childElements(node).find((c) => c.local === "mxCell") ?? node;
			for (const a of node.attributes) if (a.ns === "" && a.local !== "id") data[a.local] = a.value;
			value = data.label ?? "";
			delete data.label;
			if (data.placeholders === "1") value = value.replace(/%([\w.-]+)%/g, (whole, key) => data[key] ?? whole);
		} else if (node.local !== "mxCell") continue;
		id ??= attr(cellNode, "id");
		if (!id) continue;
		const { style, names } = parseStyle(attr(cellNode, "style"));
		const cell = {
			id,
			parent: attr(cellNode, "parent"),
			value,
			style,
			names,
			vertex: attr(cellNode, "vertex") === "1",
			edge: attr(cellNode, "edge") === "1",
			source: attr(cellNode, "source"),
			target: attr(cellNode, "target"),
			visible: attr(cellNode, "visible") !== "0",
			collapsed: attr(cellNode, "collapsed") === "1",
			geometry: geometry(childElements(cellNode).find((c) => c.local === "mxGeometry")),
			data
		};
		cells.set(id, cell);
		order.push(cell);
	}
	const rootCell = order.find((c) => c.parent === void 0)?.id;
	return {
		...page,
		cells,
		order,
		root: rootCell,
		background: page.background ?? attr(model, "background")
	};
}
/** The diagram embedded in an SVG exported by draw.io, or undefined. */
function fromSvg(text, options) {
	const svg = parseXml(text.replace(/<!DOCTYPE\s+svg\s+PUBLIC\s+"[^"[\]]*"\s+"[^"[\]]*"\s*>/i, ""), options.limits).root;
	const content = attr(svg, "content");
	return content ? parseDrawio(content, options) : void 0;
}
/** Reads a draw.io file. */
function parseDrawio(text, options = {}) {
	const trimmed = text.replace(/^\uFEFF/, "").trimStart();
	if (/^(?:<\?xml[^>]*>\s*)?(?:<!--[\s\S]*?-->\s*)*(?:<!DOCTYPE\s+svg|<svg[\s>])/i.test(trimmed)) {
		const file = fromSvg(trimmed, options);
		if (!file) throw new DrawioError("The SVG has no draw.io diagram in it", 0, 0, "Export from draw.io with \"Include a copy of my diagram\".");
		return file;
	}
	const root = parseXml(trimmed, options.limits).root;
	if (root.local === "mxGraphModel") return {
		pages: [readModel(root, {})],
		meta: {}
	};
	if (root.local !== "mxfile") throw new DrawioError(`<${root.name}> is not a draw.io file`, root.line, root.column, "A draw.io file starts with <mxfile> or <mxGraphModel>.");
	const meta = {};
	for (const k of [
		"host",
		"agent",
		"version",
		"type"
	]) {
		const v = attr(root, k);
		if (v) meta[k] = v;
	}
	const pages = childElements(root).filter((c) => c.local === "diagram").map((d) => {
		const head = {
			id: attr(d, "id"),
			name: attr(d, "name")
		};
		const model = childElements(d).find((c) => c.local === "mxGraphModel");
		if (model) return readModel(model, head);
		const packed = textContent(d).trim();
		if (!packed) return {
			...head,
			cells: /* @__PURE__ */ new Map(),
			order: []
		};
		let xml;
		try {
			xml = decompressPage(packed, options.maxPageSize);
		} catch (e) {
			throw new DrawioError(`The page "${head.name ?? head.id ?? ""}" cannot be read: ${e.message}`, d.line, d.column);
		}
		const inner = parseXml(xml, options.limits).root;
		if (inner.local !== "mxGraphModel") throw new DrawioError(`The page "${head.name ?? ""}" holds no diagram`, d.line, d.column);
		return readModel(inner, head);
	});
	if (pages.length === 0) throw new DrawioError("The file has no pages");
	return {
		pages,
		meta
	};
}
// src/shapes.ts
/**
* The shapes of draw.io's general, flowchart and basic libraries, as SVG.
*
* Every shape is drawn from its bounds and its style. Shapes of the vendor
* libraries (`mxgraph.aws4.*`, `mxgraph.azure.*`, …) are not drawn: their
* pictures belong to their owners. They become a labelled placeholder.
*/
function attrs(p, extra = {}) {
	return {
		fill: p.fill,
		stroke: p.stroke,
		"stroke-width": p.stroke === "none" ? void 0 : p.strokeWidth,
		"stroke-dasharray": p.dash,
		"fill-opacity": p.fillOpacity,
		"stroke-opacity": p.strokeOpacity,
		"stroke-linejoin": "round",
		...extra
	};
}
var path = (d, p, extra = {}) => el("path", attrs(p, {
	d: d.toString(),
	...extra
}));
var line = (d, p) => el("path", attrs({
	...p,
	fill: "none"
}, { d: d.toString() }));
function poly(points, p) {
	const b = new PathBuilder();
	points.forEach(([x, y], i) => i === 0 ? b.moveTo(x, y) : b.lineTo(x, y));
	return path(b.close(), p);
}
/** Points of a shape drawn pointing east, turned to `direction`. */
function directed(points, b, direction) {
	const { x, y, width: w, height: h } = b;
	switch (direction) {
		case "south": return points.map(([u, v]) => [x + (1 - v) * w, y + u * h]);
		case "west": return points.map(([u, v]) => [x + (1 - u) * w, y + (1 - v) * h]);
		case "north": return points.map(([u, v]) => [x + v * w, y + (1 - u) * h]);
		default: return points.map(([u, v]) => [x + u * w, y + v * h]);
	}
}
function roundedRect(b, p, style) {
	const rounded = style.rounded === "1";
	let r = 0;
	if (rounded) {
		const arc = numberOf(style, "arcSize", style.absoluteArcSize === "1" ? 20 : 15, 0, 100);
		r = style.absoluteArcSize === "1" ? arc / 2 : Math.min(b.width, b.height) * arc / 100;
		r = Math.min(r, b.width / 2, b.height / 2);
	}
	return el("rect", attrs(p, {
		x: b.x,
		y: b.y,
		width: Math.max(0, b.width),
		height: Math.max(0, b.height),
		rx: r || void 0
	}));
}
/** Flowchart shapes of the `mxgraph.flowchart` library, drawn with the general ones. */
var FLOWCHART = {
	decision: "rhombus",
	process: "rectangle",
	terminator: "terminator",
	document: "document",
	multi_document: "document",
	data: "parallelogram",
	database: "cylinder",
	start_1: "ellipse",
	start_2: "ellipse",
	on_page_reference: "ellipse",
	off_page_reference: "offPageConnector",
	predefined_process: "process",
	manual_input: "manualInput",
	manual_operation: "trapezoid",
	delay: "delay",
	display: "display",
	preparation: "hexagon",
	stored_data: "dataStorage",
	internal_storage: "internalStorage",
	merge_or_storage: "triangleDown",
	extract_or_measurement: "triangleUp",
	or: "orShape",
	summing_function: "xorShape",
	card: "card",
	paper_tape: "tape",
	loop_limit: "loopLimit",
	annotation_1: "annotation",
	annotation_2: "annotation"
};
/** The shape a cell's style asks for, resolved to one this module draws. */
function shapeName(style, names) {
	let shape = style.shape;
	if (!shape) shape = names.find((n) => KNOWN.has(n) || n === "swimlane" || n === "text" || n === "group" || n === "image" || n === "edgeLabel") ?? "rectangle";
	if (shape.startsWith("mxgraph.flowchart.")) return FLOWCHART[shape.slice(18)] ?? "rectangle";
	if (shape === "mxgraph.basic.rect" || shape === "mxgraph.basic.patternFillRect") return "rectangle";
	if (shape === "mxgraph.basic.oval") return "ellipse";
	if (shape === "orEllipse") return "orShape";
	if (shape === "sumEllipse") return "xorShape";
	if (shape === "mxgraph.aws4.resourceIcon" || shape === "mxgraph.aws4.productIcon") return style.resIcon ?? style.prIcon ?? shape;
	return shape;
}
var KNOWN = /* @__PURE__ */ new Set([
	"rectangle",
	"label",
	"ellipse",
	"doubleEllipse",
	"rhombus",
	"triangle",
	"hexagon",
	"parallelogram",
	"trapezoid",
	"cylinder",
	"cylinder3",
	"document",
	"cloud",
	"process",
	"note",
	"card",
	"callout",
	"actor",
	"umlActor",
	"step",
	"tape",
	"internalStorage",
	"manualInput",
	"delay",
	"display",
	"offPageConnector",
	"dataStorage",
	"orShape",
	"xorShape",
	"cross",
	"singleArrow",
	"doubleArrow",
	"partialRectangle",
	"line",
	"terminator",
	"triangleDown",
	"triangleUp",
	"loopLimit",
	"annotation",
	"table",
	"tableRow",
	"curlyBracket",
	"or",
	"xor",
	"plus",
	"link",
	"lineEllipse",
	"swimlane",
	"text",
	"image",
	"group",
	"edgeLabel",
	"umlLifeline",
	"module",
	"component",
	"folder",
	"datastore",
	"cube"
]);
/** Whether this module draws the shape (otherwise: a placeholder). */
function isKnownShape(shape) {
	return KNOWN.has(shape);
}
/** SVG for a vertex shape within `b`. Returns null for shapes drawn elsewhere (images, swimlanes) or nothing at all (groups, text). */
function drawShape(shape, b, p, style) {
	const { x, y, width: w, height: h } = b;
	const cx = x + w / 2;
	const cy = y + h / 2;
	const dir = style.direction;
	switch (shape) {
		case "rectangle":
		case "label":
		case "tableRow":
		case "table": return [roundedRect(b, p, style)];
		case "text":
		case "edgeLabel":
		case "group": return style.fillColor || style.strokeColor ? [roundedRect(b, {
			...p,
			fill: style.fillColor ? p.fill : "none",
			stroke: style.strokeColor ? p.stroke : "none"
		}, style)] : [];
		case "ellipse": return [el("ellipse", attrs(p, {
			cx,
			cy,
			rx: w / 2,
			ry: h / 2
		}))];
		case "doubleEllipse":
		case "lineEllipse": {
			const inset = Math.min(w, h) * .1;
			return [el("ellipse", attrs(p, {
				cx,
				cy,
				rx: w / 2,
				ry: h / 2
			})), el("ellipse", attrs({
				...p,
				fill: "none"
			}, {
				cx,
				cy,
				rx: Math.max(0, w / 2 - inset),
				ry: Math.max(0, h / 2 - inset)
			}))];
		}
		case "rhombus": return [poly([
			[cx, y],
			[x + w, cy],
			[cx, y + h],
			[x, cy]
		], p)];
		case "triangle": return [poly(directed([
			[0, 0],
			[1, .5],
			[0, 1]
		], b, dir), p)];
		case "triangleDown": return [poly([
			[x, y],
			[x + w, y],
			[cx, y + h]
		], p)];
		case "triangleUp": return [poly([
			[cx, y],
			[x + w, y + h],
			[x, y + h]
		], p)];
		case "hexagon": {
			const s = numberOf(style, "size", .25, 0, .5);
			return [poly(directed([
				[s, 0],
				[1 - s, 0],
				[1, .5],
				[1 - s, 1],
				[s, 1],
				[0, .5]
			], b, dir), p)];
		}
		case "parallelogram": {
			const s = numberOf(style, "size", .2, 0, 1);
			return [poly(directed([
				[0, 1],
				[s, 0],
				[1, 0],
				[1 - s, 1]
			], b, dir), p)];
		}
		case "trapezoid": {
			const s = numberOf(style, "size", .2, 0, .5);
			return [poly(directed([
				[0, 1],
				[s, 0],
				[1 - s, 0],
				[1, 1]
			], b, dir), p)];
		}
		case "manualInput": return [poly([
			[x, y + Math.min(numberOf(style, "size", 30, 0), h)],
			[x + w, y],
			[x + w, y + h],
			[x, y + h]
		], p)];
		case "cylinder":
		case "cylinder3":
		case "datastore": {
			const ry = Math.min(shape === "cylinder3" ? numberOf(style, "size", 15, 0) : h * .12, h / 3);
			const body = new PathBuilder().moveTo(x, y + ry).arcTo(w / 2, ry, 0, false, true, x + w, y + ry).lineTo(x + w, y + h - ry).arcTo(w / 2, ry, 0, false, true, x, y + h - ry).close();
			const rim = new PathBuilder().moveTo(x, y + ry).arcTo(w / 2, ry, 0, false, false, x + w, y + ry);
			return [path(body, p), line(rim, p)];
		}
		case "document": {
			const s = numberOf(style, "size", .3, 0, 1) * h * .5;
			return [path(new PathBuilder().moveTo(x, y).lineTo(x + w, y).lineTo(x + w, y + h - s / 2).curveTo(x + w * .75, y + h - s * 1.5, x + w * .25, y + h + s * .5, x, y + h - s / 2).close(), p)];
		}
		case "cloud": return [path(new PathBuilder().moveTo(x + .25 * w, y + .25 * h).curveTo(x + .05 * w, y + .25 * h, x, y + .5 * h, x + .16 * w, y + .55 * h).curveTo(x, y + .66 * h, x + .18 * w, y + .9 * h, x + .31 * w, y + .8 * h).curveTo(x + .4 * w, y + h, x + .7 * w, y + h, x + .8 * w, y + .8 * h).curveTo(x + w, y + .8 * h, x + w, y + .6 * h, x + .875 * w, y + .5 * h).curveTo(x + w, y + .3 * h, x + .8 * w, y + .1 * h, x + .625 * w, y + .2 * h).curveTo(x + .5 * w, y + .05 * h, x + .3 * w, y + .05 * h, x + .25 * w, y + .25 * h).close(), p)];
		case "process": {
			const s = numberOf(style, "size", .1, 0, .5) * w;
			return [roundedRect(b, p, style), line(new PathBuilder().moveTo(x + s, y).lineTo(x + s, y + h).moveTo(x + w - s, y).lineTo(x + w - s, y + h), p)];
		}
		case "note": {
			const s = Math.min(numberOf(style, "size", 30, 0), w, h);
			return [poly([
				[x, y],
				[x + w - s, y],
				[x + w, y + s],
				[x + w, y + h],
				[x, y + h]
			], p), line(new PathBuilder().moveTo(x + w - s, y).lineTo(x + w - s, y + s).lineTo(x + w, y + s), p)];
		}
		case "card": {
			const s = Math.min(numberOf(style, "size", 15, 0), w, h);
			return [poly([
				[x + s, y],
				[x + w, y],
				[x + w, y + h],
				[x, y + h],
				[x, y + s]
			], p)];
		}
		case "folder": {
			const tw = Math.min(numberOf(style, "tabWidth", 50, 0), w);
			const th = Math.min(numberOf(style, "tabHeight", 20, 0), h);
			return [poly([
				[x, y],
				[x + tw, y],
				[x + tw, y + th],
				[x + w, y + th],
				[x + w, y + h],
				[x, y + h]
			], p)];
		}
		case "callout": {
			const s = Math.min(numberOf(style, "size", 30, 0), h);
			const base = numberOf(style, "base", 20, 0);
			const px = x + w * numberOf(style, "position", .5, 0, 1);
			return [poly([
				[x, y],
				[x + w, y],
				[x + w, y + h - s],
				[px + base / 2, y + h - s],
				[px, y + h],
				[px - base / 2, y + h - s],
				[x, y + h - s]
			], p)];
		}
		case "actor": return [path(new PathBuilder().moveTo(x, y + h).curveTo(x, y + h * .6, x + w * .3, y + h * .55, x + w * .5, y + h * .55).curveTo(x + w * .7, y + h * .55, x + w, y + h * .6, x + w, y + h).close(), p), el("ellipse", attrs(p, {
			cx,
			cy: y + h * .25,
			rx: w * .22,
			ry: h * .25
		}))];
		case "umlActor": {
			const head = Math.min(w, h / 4) / 2;
			const body = new PathBuilder().moveTo(cx, y + head * 2).lineTo(cx, y + h * .65).moveTo(x, y + h * .35).lineTo(x + w, y + h * .35).moveTo(x, y + h).lineTo(cx, y + h * .65).lineTo(x + w, y + h);
			return [el("ellipse", attrs(p, {
				cx,
				cy: y + head,
				rx: head,
				ry: head
			})), line(body, p)];
		}
		case "step": {
			const s = numberOf(style, "size", .2, 0, 1) * w;
			return [poly(directed([
				[0, 0],
				[1 - s / w, 0],
				[1, .5],
				[1 - s / w, 1],
				[0, 1],
				[s / w, .5]
			], b, dir), p)];
		}
		case "tape": {
			const s = numberOf(style, "size", .4, 0, 1) * h * .25;
			return [path(new PathBuilder().moveTo(x, y + s).quadTo(x + w / 4, y - s, x + w / 2, y + s).quadTo(x + 3 * w / 4, y + 3 * s, x + w, y + s).lineTo(x + w, y + h - s).quadTo(x + 3 * w / 4, y + h - 3 * s, x + w / 2, y + h - s).quadTo(x + w / 4, y + h + s, x, y + h - s).close(), p)];
		}
		case "internalStorage": {
			const dx = numberOf(style, "dx", 20, 0);
			const dy = numberOf(style, "dy", 20, 0);
			return [roundedRect(b, p, style), line(new PathBuilder().moveTo(x + dx, y).lineTo(x + dx, y + h).moveTo(x, y + dy).lineTo(x + w, y + dy), p)];
		}
		case "delay": return [path(new PathBuilder().moveTo(x, y).lineTo(x + w - h / 2, y).arcTo(h / 2, h / 2, 0, false, true, x + w - h / 2, y + h).lineTo(x, y + h).close(), p)];
		case "display": {
			const s = w * .25;
			return [path(new PathBuilder().moveTo(x + s, y).lineTo(x + w - h / 2, y).arcTo(h / 2, h / 2, 0, false, true, x + w - h / 2, y + h).lineTo(x + s, y + h).lineTo(x, cy).close(), p)];
		}
		case "terminator": return [el("rect", attrs(p, {
			x,
			y,
			width: w,
			height: h,
			rx: Math.min(h / 2, w / 2)
		}))];
		case "offPageConnector": {
			const s = numberOf(style, "size", .375, 0, 1) * h;
			return [poly([
				[x, y],
				[x + w, y],
				[x + w, y + h - s],
				[cx, y + h],
				[x, y + h - s]
			], p)];
		}
		case "loopLimit": {
			const s = Math.min(numberOf(style, "size", 20, 0), w / 2, h);
			return [poly([
				[x + s, y],
				[x + w - s, y],
				[x + w, y + s],
				[x + w, y + h],
				[x, y + h],
				[x, y + s]
			], p)];
		}
		case "dataStorage": {
			const s = numberOf(style, "size", .1, 0, 1) * w;
			return [path(new PathBuilder().moveTo(x + s, y).lineTo(x + w, y).quadTo(x + w - s * 2, cy, x + w, y + h).lineTo(x + s, y + h).quadTo(x - s, cy, x + s, y).close(), p)];
		}
		case "orShape":
		case "or":
		case "xorShape":
		case "xor": {
			const r = Math.min(w, h) / 2;
			const cross = shape.startsWith("or") ? new PathBuilder().moveTo(cx - r * .707, cy - r * .707).lineTo(cx + r * .707, cy + r * .707).moveTo(cx + r * .707, cy - r * .707).lineTo(cx - r * .707, cy + r * .707) : new PathBuilder().moveTo(cx - r, cy).lineTo(cx + r, cy).moveTo(cx, cy - r).lineTo(cx, cy + r);
			return [el("ellipse", attrs(p, {
				cx,
				cy,
				rx: w / 2,
				ry: h / 2
			})), line(cross, p)];
		}
		case "cross":
		case "plus": {
			const s = numberOf(style, "size", .2, 0, 1);
			const a = w * (1 - s) / 2;
			const c = h * (1 - s) / 2;
			return [poly([
				[x + a, y],
				[x + w - a, y],
				[x + w - a, y + c],
				[x + w, y + c],
				[x + w, y + h - c],
				[x + w - a, y + h - c],
				[x + w - a, y + h],
				[x + a, y + h],
				[x + a, y + h - c],
				[x, y + h - c],
				[x, y + c],
				[x + a, y + c]
			], p)];
		}
		case "singleArrow": {
			const aw = numberOf(style, "arrowWidth", .3, 0, 1);
			const as = numberOf(style, "arrowSize", .2, 0, 1);
			return [poly(directed([
				[0, .5 - aw / 2],
				[1 - as, .5 - aw / 2],
				[1 - as, 0],
				[1, .5],
				[1 - as, 1],
				[1 - as, .5 + aw / 2],
				[0, .5 + aw / 2]
			], b, dir), p)];
		}
		case "doubleArrow": {
			const aw = numberOf(style, "arrowWidth", .3, 0, 1);
			const as = numberOf(style, "arrowSize", .2, 0, .5);
			return [poly(directed([
				[0, .5],
				[as, 0],
				[as, .5 - aw / 2],
				[1 - as, .5 - aw / 2],
				[1 - as, 0],
				[1, .5],
				[1 - as, 1],
				[1 - as, .5 + aw / 2],
				[as, .5 + aw / 2],
				[as, 1]
			], b, dir), p)];
		}
		case "partialRectangle": {
			const out = [];
			if (p.fill !== "none") out.push(el("rect", attrs({
				...p,
				stroke: "none"
			}, {
				x,
				y,
				width: w,
				height: h
			})));
			const side = (k) => style[k] !== "0";
			const d = new PathBuilder();
			if (side("top")) d.moveTo(x, y).lineTo(x + w, y);
			if (side("right")) d.moveTo(x + w, y).lineTo(x + w, y + h);
			if (side("bottom")) d.moveTo(x, y + h).lineTo(x + w, y + h);
			if (side("left")) d.moveTo(x, y).lineTo(x, y + h);
			if (d.toString()) out.push(line(d, p));
			return out;
		}
		case "line": return [line(style.direction === "south" || style.direction === "north" ? new PathBuilder().moveTo(cx, y).lineTo(cx, y + h) : new PathBuilder().moveTo(x, cy).lineTo(x + w, cy), p)];
		case "curlyBracket": return [line(new PathBuilder().moveTo(x + w, y).quadTo(x + w / 2, y, x + w / 2, y + h * .1).lineTo(x + w / 2, y + h * .4).quadTo(x + w / 2, cy, x, cy).quadTo(x + w / 2, cy, x + w / 2, y + h * .6).lineTo(x + w / 2, y + h * .9).quadTo(x + w / 2, y + h, x + w, y + h), p)];
		case "annotation": return [line(new PathBuilder().moveTo(x + Math.min(20, w / 3), y).lineTo(x, y).lineTo(x, y + h).lineTo(x + Math.min(20, w / 3), y + h), p)];
		case "cube": {
			const s = Math.min(numberOf(style, "size", 20, 0), w, h);
			return [poly([
				[x, y + s],
				[x + s, y],
				[x + w, y],
				[x + w, y + h - s],
				[x + w - s, y + h],
				[x, y + h]
			], p), line(new PathBuilder().moveTo(x, y + s).lineTo(x + w - s, y + s).lineTo(x + w, y).moveTo(x + w - s, y + s).lineTo(x + w - s, y + h), p)];
		}
		case "component":
		case "module": {
			const out = [roundedRect({
				x: x + 10,
				y,
				width: w - 10,
				height: h
			}, p, style)];
			out.push(el("rect", attrs(p, {
				x,
				y: y + h * .25 - 5,
				width: 20,
				height: 10
			})), el("rect", attrs(p, {
				x,
				y: y + h * .65 - 5,
				width: 20,
				height: 10
			})));
			return out;
		}
		case "umlLifeline": {
			const size = Math.min(numberOf(style, "size", 40, 0), h);
			return [roundedRect({
				x,
				y,
				width: w,
				height: size
			}, p, style), line(new PathBuilder().moveTo(cx, y + size).lineTo(cx, y + h), {
				...p,
				dash: p.dash ?? `${3 * p.strokeWidth} ${3 * p.strokeWidth}`
			})];
		}
		default: return [roundedRect(b, p, style)];
	}
}
/** A labelled stand-in for a shape of a vendor library or anything unknown. */
function placeholder(b, shape) {
	const name = (shape.split(".").pop() ?? shape).replace(/[_-]+/g, " ").replace(/([a-z])([A-Z])/g, "$1 $2").trim();
	return {
		shapes: [el("rect", {
			x: b.x,
			y: b.y,
			width: Math.max(0, b.width),
			height: Math.max(0, b.height),
			rx: 4,
			fill: "none",
			stroke: "var(--drawio-placeholder, #9ca3af)",
			"stroke-dasharray": "4 3",
			"stroke-width": 1
		})],
		name
	};
}
// src/render.ts
/**
* A page of a draw.io file → SVG.
*/
var FAMILY = /^[\w\s,'"-]{1,80}$/;
function hashId(source) {
	let h = 2166136261;
	for (let i = 0; i < source.length; i++) {
		h ^= source.charCodeAt(i);
		h = Math.imul(h, 16777619);
	}
	return `drawio-${(h >>> 0).toString(36)}`;
}
function pickPage(file, which) {
	if (which === void 0) return {
		page: file.pages[0],
		index: 0
	};
	const index = typeof which === "number" ? which : file.pages.findIndex((p) => p.id === which || p.name === which);
	const page = file.pages[index];
	if (!page) throw new DrawioError(`The file has no page "${which}"`, 0, 0, `It has: ${file.pages.map((p, i) => p.name ?? `#${i}`).join(", ")}.`);
	return {
		page,
		index
	};
}
/** Only addresses that cannot run code: web, mail, relative and in-page links. */
function safeLink(href) {
	if (!href) return void 0;
	const h = href.trim();
	if (/^(?:https?:|mailto:)/i.test(h)) return h;
	if (/^[a-z][a-z0-9+.-]*:/i.test(h)) return void 0;
	return h;
}
/** An image address that may be shown: embedded raster or SVG data, or (when allowed) the web. */
function safeImage(src, external) {
	if (!src) return void 0;
	const s = src.trim();
	const data = /^data:image\/(png|jpe?g|gif|webp|svg\+xml)(;base64)?,(.*)$/is.exec(s);
	if (data) {
		const body = data[3].replace(/\s/g, "");
		if (!data[2] && /^[A-Za-z0-9+/]+=*$/.test(body) && data[1] !== "svg+xml") return `data:image/${data[1]};base64,${body}`;
		return `data:image/${data[1]}${data[2] ?? ""},${body}`;
	}
	if (external && /^https?:\/\//i.test(s)) return s;
}
/** Draws one page of a draw.io file. */
function render(source, options = {}) {
	const file = typeof source === "string" ? parseDrawio(source, options) : source;
	const { page, index } = pickPage(file, options.page);
	const measure = options.measureText ?? defaultMeasurer();
	const warnings = [];
	const rootId = (options.idPrefix ?? hashId(typeof source === "string" ? source : `${page.id ?? ""}/${index}`)).replace(/[^a-zA-Z0-9_-]/g, "-");
	const cells = page.cells;
	const ext = {
		minX: Infinity,
		minY: Infinity,
		maxX: -Infinity,
		maxY: -Infinity
	};
	const grow = (x, y, w = 0, h = 0) => {
		if (!Number.isFinite(x) || !Number.isFinite(y)) return;
		ext.minX = Math.min(ext.minX, x);
		ext.minY = Math.min(ext.minY, y);
		ext.maxX = Math.max(ext.maxX, x + w);
		ext.maxY = Math.max(ext.maxY, y + h);
	};
	const isLayer = (c) => c.parent !== void 0 && c.parent === page.root;
	const shown = (c) => {
		for (let p = c, first = true; p; p = p.parent ? cells.get(p.parent) : void 0, first = false) {
			if (!p.visible) return false;
			if (!first && p.collapsed && p.vertex) return false;
		}
		return true;
	};
	/** The drawing coordinates of a cell's own coordinate system (its parent chain of vertices). */
	const origin = (c) => {
		let x = 0;
		let y = 0;
		for (let p = c; p && !isLayer(p) && p.id !== page.root; p = p.parent ? cells.get(p.parent) : void 0) if (p.vertex && p.geometry && !p.geometry.relative) {
			x += p.geometry.x;
			y += p.geometry.y;
		}
		return {
			x,
			y
		};
	};
	const boundsOf = (c) => {
		if (!c.geometry || c.geometry.relative) return void 0;
		const o = origin(c.parent ? cells.get(c.parent) : void 0);
		return {
			x: o.x + c.geometry.x,
			y: o.y + c.geometry.y,
			width: c.geometry.width,
			height: c.geometry.height
		};
	};
	const fontOf = (style) => {
		const bits = numberOf(style, "fontStyle", 0, 0, 255);
		const family = style.fontFamily && FAMILY.test(style.fontFamily) ? style.fontFamily : void 0;
		return {
			font: {
				size: numberOf(style, "fontSize", 12, 1, 200),
				family: family ?? "Helvetica, Arial, sans-serif",
				weight: bits & 1 ? "bold" : "normal",
				style: bits & 2 ? "italic" : "normal"
			},
			family: family ? `${family}, Helvetica, Arial, sans-serif` : "",
			underline: (bits & 4) !== 0
		};
	};
	const linesOf = (c) => c.style.html === "1" ? htmlLines(c.value) : plainLines(c.value);
	/**
	* A label in `box`, aligned as the style says. `point` mode centres the
	* text on the box's top-left corner (edge labels).
	*/
	const label = (c, box, opts = {}) => {
		if (!c.value || c.style.noLabel === "1") return null;
		let lines = linesOf(c);
		if (lines.every((l) => l.every((r) => !r.text.trim()))) return null;
		const { font, family, underline } = fontOf(c.style);
		const sp = numberOf(c.style, "spacing", 2, 0, 200);
		const left = sp + numberOf(c.style, "spacingLeft", 0, -200, 200);
		const right = sp + numberOf(c.style, "spacingRight", 0, -200, 200);
		const top = sp + numberOf(c.style, "spacingTop", 0, -200, 200);
		const bottom = sp + numberOf(c.style, "spacingBottom", 0, -200, 200);
		if (c.style.whiteSpace === "wrap" && !opts.point) lines = wrapLines(lines, Math.max(10, box.width - left - right), font, measure);
		const heights = lines.map((l) => lineHeight(l, font));
		const total = heights.reduce((a, b) => a + b, 0);
		const widest = Math.max(0, ...lines.map((l) => lineWidth(l, font, measure)));
		const align = opts.point ? "center" : c.style.align ?? "center";
		const valign = opts.point ? "middle" : c.style.verticalAlign ?? "middle";
		const x = align === "left" ? box.x + left : align === "right" ? box.x + box.width - right : box.x + box.width / 2;
		const y0 = valign === "top" ? box.y + top : valign === "bottom" ? box.y + box.height - bottom - total : box.y + box.height / 2 - total / 2;
		const anchor = align === "left" ? "start" : align === "right" ? "end" : "middle";
		const filled = (k) => c.style[k] !== void 0 && c.style[k] !== "none" && c.style[k] !== "default";
		const ownFill = filled("fillColor") || opts.background !== void 0 && filled("labelBackgroundColor");
		const color = colorOf(c.style, "fontColor", ownFill ? "#000000" : v("--drawio-text"));
		const left0 = anchor === "start" ? x : anchor === "end" ? x - widest : x - widest / 2;
		grow(left0, y0, widest, total);
		let cursor = y0;
		const tspans = lines.map((line, i) => {
			const lh = heights[i];
			const baseline = cursor + lh * .78;
			cursor += lh;
			const runs = line.map((r) => r.bold || r.italic || r.underline || r.color || r.size ? el("tspan", {
				"font-weight": r.bold ? "bold" : void 0,
				"font-style": r.italic ? "italic" : void 0,
				"text-decoration": r.underline ? "underline" : void 0,
				fill: r.color,
				"font-size": r.size
			}, [txt(r.text)]) : txt(r.text));
			return el("tspan", {
				x,
				y: baseline
			}, runs.length > 0 ? runs : [txt("")]);
		});
		const text = el("text", {
			"text-anchor": anchor,
			"font-size": font.size,
			"font-family": family || void 0,
			"font-weight": font.weight === "bold" ? "bold" : void 0,
			"font-style": font.style === "italic" ? "italic" : void 0,
			"text-decoration": underline ? "underline" : void 0,
			fill: color === "none" ? "none" : color
		}, tspans);
		const bg = opts.background ?? colorOf(c.style, "labelBackgroundColor", "none");
		const border = colorOf(c.style, "labelBorderColor", "none");
		const kids = [];
		if (bg !== "none" || border !== "none") kids.push(el("rect", {
			x: left0 - 2,
			y: y0 - 1,
			width: widest + 4,
			height: total + 2,
			fill: bg,
			stroke: border === "none" ? void 0 : border
		}));
		kids.push(text);
		const rotate = opts.rotate;
		return el("g", {
			class: "drawio-label",
			transform: rotate ? `rotate(${rotate} ${box.x + box.width / 2} ${box.y + box.height / 2})` : void 0
		}, kids);
	};
	const paintOf = (style, defs) => {
		const strokeWidth = numberOf(style, "strokeWidth", 1, 0, 100);
		let fill = colorOf(style, "fillColor", v("--drawio-fill"));
		const gradient = colorOf(style, "gradientColor", "none");
		if (fill !== "none" && gradient !== "none") {
			const gid = `${rootId}-g${defs.length}`;
			const dir = style.gradientDirection ?? "south";
			const [x1, y1, x2, y2] = dir === "north" ? [
				0,
				1,
				0,
				0
			] : dir === "east" ? [
				0,
				0,
				1,
				0
			] : dir === "west" ? [
				1,
				0,
				0,
				0
			] : [
				0,
				0,
				0,
				1
			];
			defs.push(el("linearGradient", {
				id: gid,
				x1,
				y1,
				x2,
				y2
			}, [el("stop", {
				offset: 0,
				"stop-color": fill
			}), el("stop", {
				offset: 1,
				"stop-color": gradient
			})]));
			fill = `url(#${gid})`;
		}
		const fo = numberOf(style, "fillOpacity", 100, 0, 100);
		const so = numberOf(style, "strokeOpacity", 100, 0, 100);
		return {
			fill,
			stroke: colorOf(style, "strokeColor", v("--drawio-stroke")),
			strokeWidth,
			dash: dashOf(style, strokeWidth),
			fillOpacity: fo < 100 ? fo / 100 : void 0,
			strokeOpacity: so < 100 ? so / 100 : void 0
		};
	};
	const defs = [];
	const body = [];
	const wrapCell = (c, kids, kind) => {
		const opacity = numberOf(c.style, "opacity", 100, 0, 100);
		const tooltip = c.data.tooltip;
		const group = el("g", {
			class: `drawio-${kind}`,
			"data-cell-id": c.id,
			opacity: opacity < 100 ? opacity / 100 : void 0
		}, [tooltip ? el("title", {}, [txt(tooltip)]) : null, ...kids]);
		const href = safeLink(c.data.link);
		if (!href) return group;
		const external = /^https?:/i.test(href);
		return el("a", {
			href,
			target: external ? "_blank" : void 0,
			rel: external ? "noopener noreferrer" : void 0
		}, [group]);
	};
	const drawVertex = (c) => {
		const b = boundsOf(c);
		if (!b) return;
		const shape = shapeName(c.style, c.names);
		const kids = [];
		const paint = paintOf(c.style, defs);
		const rotation = numberOf(c.style, "rotation", 0, -360, 360);
		const flip = [flagOf(c.style, "flipH") ? -1 : 1, flagOf(c.style, "flipV") ? -1 : 1];
		const cx = b.x + b.width / 2;
		const cy = b.y + b.height / 2;
		const shapeTransform = [rotation ? `rotate(${rotation} ${cx} ${cy})` : "", flip[0] !== 1 || flip[1] !== 1 ? `translate(${cx} ${cy}) scale(${flip[0]} ${flip[1]}) translate(${-cx} ${-cy})` : ""].filter(Boolean).join(" ") || void 0;
		grow(b.x, b.y, b.width, b.height);
		let labelBox = { ...b };
		if (c.style.labelPosition === "left") labelBox.x -= b.width;
		else if (c.style.labelPosition === "right") labelBox.x += b.width;
		if (c.style.verticalLabelPosition === "top") labelBox.y -= b.height;
		else if (c.style.verticalLabelPosition === "bottom") labelBox.y += b.height;
		let labelRotate;
		if (shape === "swimlane" || shape === "table") {
			const start = numberOf(c.style, "startSize", shape === "table" ? 0 : 23, 0, 1e4);
			const horizontal = c.style.horizontal !== "0";
			const head = horizontal ? {
				x: b.x,
				y: b.y,
				width: b.width,
				height: Math.min(start, b.height)
			} : {
				x: b.x,
				y: b.y,
				width: Math.min(start, b.width),
				height: b.height
			};
			const bodyFill = colorOf(c.style, "swimlaneFillColor", "none");
			const r = c.style.rounded === "1" ? Math.min(numberOf(c.style, "arcSize", 15, 0, 100) / 100 * Math.min(b.width, b.height), 10) : 0;
			kids.push(el("rect", {
				x: b.x,
				y: b.y,
				width: b.width,
				height: b.height,
				rx: r || void 0,
				fill: bodyFill,
				stroke: paint.stroke,
				"stroke-width": paint.strokeWidth,
				"stroke-dasharray": paint.dash
			}));
			kids.push(el("rect", {
				x: head.x,
				y: head.y,
				width: head.width,
				height: head.height,
				rx: r || void 0,
				fill: paint.fill,
				stroke: paint.stroke,
				"stroke-width": paint.strokeWidth,
				"stroke-dasharray": paint.dash
			}));
			labelBox = head;
			if (!horizontal) labelRotate = -90;
			if (!horizontal) labelBox = {
				x: head.x + head.width / 2 - head.height / 2,
				y: head.y + head.height / 2 - head.width / 2,
				width: head.height,
				height: head.width
			};
		} else if (shape === "image") {
			const src = safeImage(c.style.image, options.allowExternalImages === true);
			if (src) kids.push(el("image", {
				href: src,
				x: b.x,
				y: b.y,
				width: b.width,
				height: b.height,
				preserveAspectRatio: c.style.imageAspect === "0" ? "none" : "xMidYMid meet"
			}));
			else {
				const ph = placeholder(b, "image");
				kids.push(...ph.shapes);
				warnings.push(`The image of "${c.id}" is not embedded in the file and is not loaded`);
			}
			if (c.style.verticalLabelPosition === void 0) labelBox = {
				...b,
				y: b.y + b.height
			};
		} else if (!isKnownShape(shape)) {
			const ph = placeholder(b, shape);
			kids.push(...ph.shapes);
			warnings.push(`"${shape}" is drawn as a placeholder`);
			if (!c.value) {
				kids.push(label({
					...c,
					value: ph.name,
					style: {
						fontColor: v("--drawio-placeholder"),
						fontSize: "11",
						whiteSpace: "wrap"
					},
					names: []
				}, b));
				body.push(wrapCell(c, kids, "vertex"));
				return;
			}
		} else {
			const shapes = drawShape(shape, b, paint, c.style);
			kids.push(shapeTransform && shapes.length > 0 ? el("g", { transform: shapeTransform }, shapes) : null, ...shapeTransform ? [] : shapes);
		}
		const horizontalText = c.style.horizontal === "0" && shape !== "swimlane" ? -90 : void 0;
		kids.push(label(c, labelBox, { rotate: labelRotate ?? horizontalText ?? (rotation || void 0) }));
		body.push(wrapCell(c, kids, "vertex"));
	};
	const edgePoints = /* @__PURE__ */ new Map();
	const terminal = (id, port) => {
		const t = id ? cells.get(id) : void 0;
		if (!t || !t.vertex) return void 0;
		const b = boundsOf(t);
		if (!b) return void 0;
		return {
			bounds: b,
			shape: shapeName(t.style, t.names),
			port
		};
	};
	const portOf = (style, prefix) => {
		const px = style[`${prefix}X`];
		const py = style[`${prefix}Y`];
		if (px === void 0 || py === void 0) return void 0;
		const x = Number(px);
		const y = Number(py);
		return Number.isFinite(x) && Number.isFinite(y) ? {
			x,
			y
		} : void 0;
	};
	const drawEdge = (c) => {
		const g = c.geometry;
		const o = origin(c.parent ? cells.get(c.parent) : void 0);
		const shift = (p) => ({
			x: p.x + o.x,
			y: p.y + o.y
		});
		const source = terminal(c.source, portOf(c.style, "exit")) ?? (g?.sourcePoint ? shift(g.sourcePoint) : void 0);
		const target = terminal(c.target, portOf(c.style, "entry")) ?? (g?.targetPoint ? shift(g.targetPoint) : void 0);
		if (!source || !target) {
			warnings.push(`The connector "${c.id}" has no end to draw to`);
			return;
		}
		let points = route(source, target, (g?.points ?? []).map(shift), c.style);
		if (points.length < 2) return;
		edgePoints.set(c.id, points);
		for (const p of points) grow(p.x, p.y);
		const stroke = colorOf(c.style, "strokeColor", v("--drawio-stroke"));
		const width = numberOf(c.style, "strokeWidth", 1, 0, 100);
		const endArrow = c.style.endArrow ?? "classic";
		const startArrow = c.style.startArrow ?? "none";
		const endSize = numberOf(c.style, "endSize", 6, 0, 100);
		const startSize = numberOf(c.style, "startSize", 6, 0, 100);
		const dir = (a, b) => {
			const len = Math.hypot(b.x - a.x, b.y - a.y) || 1;
			return {
				x: (b.x - a.x) / len,
				y: (b.y - a.y) / len
			};
		};
		const endDir = dir(points[points.length - 2], points[points.length - 1]);
		const startDir = dir(points[1], points[0]);
		const tipEnd = points[points.length - 1];
		const tipStart = points[0];
		const inset = (pts, d, n, atEnd) => {
			if (n <= 0) return pts;
			const copy = pts.map((p) => ({ ...p }));
			const i = atEnd ? copy.length - 1 : 0;
			const seg = Math.hypot(copy[i].x - copy[atEnd ? i - 1 : 1].x, copy[i].y - copy[atEnd ? i - 1 : 1].y);
			const k = Math.min(n, seg);
			copy[i] = {
				x: copy[i].x - d.x * k,
				y: copy[i].y - d.y * k
			};
			return copy;
		};
		points = inset(points, endDir, endArrow === "none" ? 0 : markerInset(endArrow, endSize) * .9, true);
		points = inset(points, startDir, startArrow === "none" ? 0 : markerInset(startArrow, startSize) * .9, false);
		const kids = [
			el("path", {
				d: edgePath(points, c.style),
				fill: "none",
				stroke,
				"stroke-width": width,
				"stroke-dasharray": dashOf(c.style, width),
				"stroke-linejoin": "round",
				"stroke-opacity": numberOf(c.style, "strokeOpacity", 100, 0, 100) < 100 ? numberOf(c.style, "strokeOpacity", 100, 0, 100) / 100 : void 0
			}),
			...stroke === "none" ? [] : marker(endArrow, tipEnd, endDir, endSize, c.style.endFill !== "0", stroke, width),
			...stroke === "none" ? [] : marker(startArrow, tipStart, startDir, startSize, c.style.startFill !== "0", stroke, width)
		];
		if (c.value) {
			const at = along(edgePoints.get(c.id), g ? (g.x + 1) / 2 : .5);
			const off = g?.offset ?? {
				x: 0,
				y: 0
			};
			const perp = g?.y ?? 0;
			const p = {
				x: at.point.x + off.x - at.dir.y * perp,
				y: at.point.y + off.y + at.dir.x * perp
			};
			kids.push(label(c, {
				x: p.x,
				y: p.y,
				width: 0,
				height: 0
			}, {
				point: true,
				background: colorOf(c.style, "labelBackgroundColor", v("--drawio-label-background"))
			}));
		}
		body.push(wrapCell(c, kids, "edge"));
	};
	/** A vertex positioned along its parent edge (an edge label). */
	const drawEdgeChild = (c, edge) => {
		const pts = edgePoints.get(edge.id);
		if (!pts || !c.geometry) return;
		const at = along(pts, (c.geometry.x + 1) / 2);
		const off = c.geometry.offset ?? {
			x: 0,
			y: 0
		};
		const p = {
			x: at.point.x + off.x,
			y: at.point.y + off.y - c.geometry.y
		};
		const bg = colorOf(c.style, "labelBackgroundColor", c.names.includes("edgeLabel") ? v("--drawio-label-background") : "none");
		body.push(wrapCell(c, [label(c, {
			x: p.x,
			y: p.y,
			width: 0,
			height: 0
		}, {
			point: true,
			background: bg
		})], "vertex"));
	};
	for (const c of page.order) {
		if (c.id === page.root || isLayer(c) || !shown(c)) continue;
		if (c.edge) drawEdge(c);
		else if (c.vertex) {
			const parent = c.parent ? cells.get(c.parent) : void 0;
			if (parent?.edge) drawEdgeChild(c, parent);
			else drawVertex(c);
		}
	}
	const padding = options.padding ?? 10;
	if (!Number.isFinite(ext.minX)) ext.minX = ext.minY = ext.maxX = ext.maxY = 0;
	const x0 = Math.floor(ext.minX - padding);
	const y0 = Math.floor(ext.minY - padding);
	const width = Math.ceil(ext.maxX + padding) - x0;
	const height = Math.ceil(ext.maxY + padding) - y0;
	const background = page.background && page.background !== "none" ? safeColor(page.background) : void 0;
	const title = options.title ?? page.name ?? "Diagram";
	return {
		svg: serialize(el("svg", {
			xmlns: "http://www.w3.org/2000/svg",
			id: rootId,
			class: "drawio",
			width,
			height,
			viewBox: `${x0} ${y0} ${width} ${height}`,
			role: "img",
			"aria-labelledby": `${rootId}-title`,
			style: "max-width:100%;height:auto"
		}, [
			el("title", { id: `${rootId}-title` }, [txt(title)]),
			el("style", {}, [txt(stylesheet(rootId))]),
			defs.length > 0 ? el("defs", {}, defs) : null,
			background ? el("rect", {
				x: x0,
				y: y0,
				width,
				height,
				fill: background
			}) : null,
			...body
		])),
		width,
		height,
		page: {
			index,
			id: page.id,
			name: page.name
		},
		pages: file.pages.map((p, i) => p.name ?? `Page ${i + 1}`),
		warnings: [...new Set(warnings)]
	};
}
exports.DrawioError = DrawioError;
exports.THEME_VARIABLES = VARIABLES;
exports.approximateMeasurer = approximateMeasurer;
exports.base64Decode = base64Decode;
exports.decompressPage = decompressPage;
exports.defaultMeasurer = defaultMeasurer;
exports.htmlLines = htmlLines;
exports.inflateRaw = inflateRaw;
exports.parseDrawio = parseDrawio;
exports.parseStyle = parseStyle;
exports.parseXml = parseXml;
exports.plainLines = plainLines;
exports.render = render;
exports.safeColor = safeColor;

//# sourceMappingURL=index.cjs.map