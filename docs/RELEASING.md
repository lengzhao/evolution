# Releasing

## Prerequisites (one-time)

1. **npm package** — create scope `@lengzhao` on [npmjs.com](https://www.npmjs.com/) if needed
2. **GitHub secret** — add `NPM_TOKEN` (Automation token) in repo Settings → Secrets → Actions
3. **Version sync** — these three must match before tagging:
   - `evolution-plugin/package.json` → `version`
   - `evolution-plugin/.claude-plugin/plugin.json` → `version`
   - `.claude-plugin/marketplace.json` → `plugins[0].version` and `source.version`

## Release flow

```bash
# 1. Bump version in all three files (example: 0.1.1)
# 2. Commit and push
git add -A && git commit -m "chore: release v0.1.1"
git push origin main

# 3. Tag and push — triggers GitHub Actions
git tag v0.1.1
git push origin v0.1.1
```

The [Release workflow](../.github/workflows/release.yml) will:

1. Run tests
2. Cross-compile 4 binaries (`darwin/linux` × `arm64/amd64`)
3. Create GitHub Release with assets
4. Publish `@lengzhao/claude-code-evolution` to npm

Users installing after release get binaries via `postinstall` from GitHub Releases.

## Manual release (without npm)

```bash
make release-build
gh release create v0.1.0 dist/* --generate-notes
```

## Local npm test

```bash
make release-build
# Copy a local binary for postinstall skip during dev:
cp dist/evolution-$(uname -s | tr '[:upper:]' '[:lower:]')-$(uname -m | sed 's/x86_64/amd64/') evolution-plugin/bin/evolution

cd evolution-plugin && npm pack --dry-run
```

Skip postinstall when developing:

```bash
EVOLUTION_SKIP_POSTINSTALL=1 npm install
```
