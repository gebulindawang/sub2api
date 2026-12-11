import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync, mkdirSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'

import { isFilesystemMetadata, verifyManifest } from './build-manifest.mjs'

const script = join(dirname(fileURLToPath(import.meta.url)), 'build-manifest.mjs')

function writeFixture(root) {
  mkdirSync(join(root, 'assets'), { recursive: true })
  writeFileSync(join(root, 'index.html'), '<div id="app"></div>\n')
  writeFileSync(join(root, 'assets', 'app.js'), 'export {}\n')
  writeFileSync(join(root, 'assets', '._app.js'), 'AppleDouble\n')
  writeFileSync(join(root, '.DS_Store'), 'metadata\n')
}

test('SPA manifest emits without filesystem metadata', () => {
  const root = mkdtempSync(join(tmpdir(), 'sub2-manifest-'))
  try {
    writeFixture(root)
    execFileSync(process.execPath, [
      script, 'emit', '--dir', root, '--mode', 'spa', '--version', '1.0.0', '--commit', 'deadbeef',
    ])

    const manifest = JSON.parse(readFileSync(join(root, 'frontend-build.json'), 'utf8'))
    assert.deepEqual(manifest.files.map((file) => file.path), ['assets/app.js', 'index.html'])
    assert.equal(existsSync(join(root, '.DS_Store')), false)
    assert.equal(existsSync(join(root, 'assets', '._app.js')), false)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('manifest CLI verification prunes late filesystem metadata', () => {
  const root = mkdtempSync(join(tmpdir(), 'sub2-manifest-'))
  try {
    writeFixture(root)
    execFileSync(process.execPath, [
      script, 'emit', '--dir', root, '--mode', 'spa', '--version', '1.0.0', '--commit', 'deadbeef',
    ])
    const lateMetadata = join(root, 'assets', '._late.js')
    writeFileSync(lateMetadata, 'AppleDouble\n')

    const result = spawnSync(process.execPath, [
      script, 'verify', '--dir', root, '--mode', 'spa', '--allow-commit-drift',
    ], { encoding: 'utf8' })
    assert.equal(result.status, 0, result.stderr)
    assert.match(`${result.stdout}${result.stderr}`, /pruned 1 filesystem metadata files/)
    assert.equal(existsSync(lateMetadata), false)
    assert.equal(isFilesystemMetadata('nested/._late.js'), true)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

test('manifest library verification rejects late filesystem metadata in strict mode', () => {
  const root = mkdtempSync(join(tmpdir(), 'sub2-manifest-'))
  try {
    writeFixture(root)
    execFileSync(process.execPath, [
      script, 'emit', '--dir', root, '--mode', 'spa', '--version', '1.0.0', '--commit', 'deadbeef',
    ])
    const lateMetadata = join(root, 'assets', '._late.js')
    writeFileSync(lateMetadata, 'AppleDouble\n')

    const result = verifyManifest(root, { mode: 'spa', allowCommitDrift: true, strict: true })
    assert.match(result.errors.join('\n'), /unlisted file in build output: assets\/\._late\.js/)
    assert.equal(existsSync(lateMetadata), true)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
