# logigo

A small delivery and logistics system in Go, built one service at a time to learn how microservices work, break and scale.

`logigo.md` is the project overview. Read it before planning or changing anything: it holds the architecture, folder structure, code rules, decisions and phases.

- Work one phase at a time, and finish a phase's "Done when" check before starting the next.
- Create a folder only when its phase starts.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues on `sboy99/logigo`; external PRs are not a triage surface. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
