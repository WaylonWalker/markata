# Triage and Local Fixes

## User-reported problems: triage handoff

When a user is stuck or can't describe what is wrong, suggest `markata-go triage` as the built-in first step. The command provides a bounded diagnostic prompt and a fuzzy picker of installed interactive agents, clipboard, or pipeable stdout. To route directly: `markata-go triage --to opencode`, `markata-go triage --to codex`, or `markata-go triage --to clipboard`. To use another program: `markata-go triage --to stdout | codex exec -`.

If you are the recipient of a triage prompt, **ask targeted questions about the observed failure before changing files**. The prompt's CLI version and runtime describe the *machine that ran triage*, which might differ from the version, machine, remote builder, or container where the problem actually happened. Confirm the affected surface/version rather than assuming them. Inspect config and content read-only, distinguish user-site issues from Markata bugs, and ask permission before mutating builds, edits or public reports. The triage command includes only config filenames and allowlisted env-var names, not their contents or values; do not request credentials or copy private logs into public issues.

## Local Problems and safe fixes

When debugging content in a running local site, use `markata-go serve` and open
the local Control Center at `/_markata/`. Review each proposed source edit
before applying it. `SAFE` plans are deterministic and support grouped review;
`REVIEW` plans need closer inspection; diagnostics without a plan need manual
editing. Markata checks a source digest when applying a preview and skips files
that changed afterward. Ambiguous dates and duplicate frontmatter keys require
manual decisions. Production Builder Admin does not provide local source-edit
capabilities.
