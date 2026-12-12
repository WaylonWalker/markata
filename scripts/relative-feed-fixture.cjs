const fs = require('node:fs');
const path = require('node:path');
const root = process.argv[2];
if (!root) throw new Error('fixture directory required');
fs.mkdirSync(path.join(root,'posts'),{recursive:true});
fs.writeFileSync(path.join(root,'markata-go.toml'), `[markata-go]
title = "Development log"
description = "Rapid publishing fixture"
url = "http://localhost:8765"
output_dir = "output"
hooks = ["default"]

[markata-go.glob]
patterns = ["posts/**/*.md"]

[[markata-go.feeds]]
slug = "activity"
title = "Development log"
filter = "published == true"
sort = "date"
reverse = true
views = ["default", "simple", "calendar"]
`);
const posts = [
  ['Standalone M4 Sketch 6 reconstruction','2026-12-06T17:59:30Z','Reconstructed geometry and verified the constraints against the original model.'],
  ['Constraint solver regression results','2026-12-06T17:30:00Z','All reconstruction tests passed.'],
  ['Updated viewport lighting','2026-12-06T16:00:00Z','Lighting and geometry comparison.'],
  ['Mesh export validation','2026-12-04T18:00:00Z','Export pipeline verification completed.'],
  ['Date-only engineering notes','2026-12-03','A publication date without an authored clock.'],
  ['Older reconstruction notes','2026-11-01T18:00:00Z','An older post retains its absolute date.']
];
for (const [i,[title,date,description]] of posts.entries()) {
  const media=i===0?'\n\n![Reference](/reference.png)\n\n[Model](/part.stl)':'';
  fs.writeFileSync(path.join(root,'posts','activity-'+i+'.md'),'---\ntitle: '+JSON.stringify(title)+'\ndescription: '+JSON.stringify(description)+'\ndate: '+date+'\npublished: true\n---\n\n'+description+media+'\n');
}
