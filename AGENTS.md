# Contributing to Markata

Markata builds static sites from Markdown. Keep a local checkout usable with the Go CLI and Git alone. The editor, hosted services, native clients and agents should share existing behavior wherever possible.

## Pick a bounded change

1. Read the issue and its acceptance criteria. Search existing issues and open PRs before filing or starting work. If nothing tracks the work, open an issue.
2. Inspect the relevant code, tests and any more specific contributor instructions. Check the working tree and coordinate overlapping changes. Use a focused branch from current `main`, with a separate worktree for concurrent tasks. Preserve other people's edits.
3. State what the user should be able to do and how you will verify it. For a bug, reproduce it and add a regression test. For a refactor, preserve behavior. For performance work, compare the same inputs and environment before and after.

## Keep one source of truth

- Test observable behavior. Prefer a small executable fixture over a second prose description of the same test.
- Update the relevant contract when changing public behavior such as Markdown output, configuration, plugin APIs, CLI or machine-readable output, synchronization or publishing. Preserve compatibility or document the migration. If a contract and the implementation disagree, establish the intended behavior before changing either.
- Internal refactoring, styling, typo fixes and fixes that restore an existing contract need no separate specification. Record significant architectural decisions and tradeoffs in `docs/architecture/`.
- Document user-facing changes in `docs/`. Follow nearby frontmatter and verify examples against the actual CLI. For site-author workflows, review `pkg/agentskill/bundle/` and update the bundled skill or explain why it remains accurate.
- Before deleting code, check exported consumers, build tags, dynamic registration, generated assets and compatibility paths. Record what you could verify. Separate removals from feature work.

## Protect author content

Use disposable sites for write, sync, deployment and recovery tests. Keep credentials and private material out of fixtures and logs. Keep local filesystem and language-server access separate from hosted author permissions. Distinguish a local save, server acknowledgement, Git commit and verified deployment. Never publish as a side effect of saving a draft.

## Verify and hand off

Run focused tests while iterating. Before marking a PR ready, fetch `origin/main` and run `just pr-check`. For editor changes also run `just pr-check --browser` with Playwright/Chromium. Inspect rendered output for visual changes.

Reference the issue in commits and the PR. Explain the change, evidence, compatibility impact and anything unverified. Check the latest head with `gh pr checks`. Diagnose failures with `just ci-diagnose RUN_ID` or `gh run view RUN_ID --log-failed`. Retry unchanged commits only for documented infrastructure failures or flakiness. Required platform and release checks must pass before merge.

Keep releases separate from ordinary PRs. Breaking changes and major version bumps require explicit owner approval.
