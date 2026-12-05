# Feed relative publication time

Default card and simple feed timestamps retain semantic absolute dates without JavaScript. Timestamped posts younger than 30 days display elapsed seconds, minutes, hours or days with an exact local timestamp in the accessible label and native tooltip. Future and older posts retain absolute dates. Date-only values normalized to midnight remain absolute until source precision can be established. A single visibility-aware timer refreshes visible feed DOM after navigation or HTMX swaps. Refs #2250.
