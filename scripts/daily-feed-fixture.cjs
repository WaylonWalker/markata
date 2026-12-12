const fs = require('node:fs');
const path = require('node:path');
const root = process.argv[2];
if (!root) throw new Error('fixture directory required');
fs.mkdirSync(path.join(root, 'posts'), {recursive:true});
fs.writeFileSync(path.join(root, 'markata-go.toml'), `[markata-go]
title = "Development log"
description = "High-volume publishing fixture"
url = "http://localhost:8765"
output_dir = "output"
hooks = ["default"]

[markata-go.glob]
patterns = ["posts/**/*.md"]

[[markata-go.feeds]]
slug = "activity"
title = "Development log"
description = "Agent activity"
filter = "published == true"
sort = "date"
reverse = true
views = ["default", "simple", "calendar", "daily"]
`);
const titles = ['M4 reconstruction validation', 'Constraint solver improvements', 'Surface geometry comparison', 'Export pipeline regression tests', 'Viewport lighting experiments', 'Mesh topology analysis', 'Sketch reconstruction benchmarks', 'Completed model comparison', 'Agent implementation notes'];
for (let i=0; i<148; i++) {
  const date = new Date(Date.UTC(2026,11,5,20,11) - i*60000).toISOString();
  const title = titles[i % titles.length] + (i >= titles.length ? ' · run ' + (i+1) : '');
  const media = i % 3 === 0 ? Array.from({length:6},(_,j)=>'![Image](/image-'+j+'.png)').join('\n')+'\n\n[Model](/part.stl)\n\n<video src="/clip.mp4"></video>' : '';
  fs.writeFileSync(path.join(root,'posts','activity-'+i+'.md'), '---\ntitle: '+JSON.stringify(title)+'\ndate: '+date+'\npublished: true\n---\n\nAgent update.\n\n'+media+'\n');
}
fs.writeFileSync(path.join(root,'posts','previous.md'),'---\ntitle: Previous day\ndate: 2026-12-04\npublished: true\n---\nPrevious day.\n');
