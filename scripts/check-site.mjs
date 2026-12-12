// Validate the generated Pages artifact without requiring a local HTTP server.
import assert from 'node:assert/strict';
import { readFile, access } from 'node:fs/promises';
for (const file of [
  'index.html', 'site.css', 'site.js', 'wasm_exec.js', 'booba/booba.js',
  'ntwebterm/ntwebterm.js', 'ntwebterm/ghostty-vt.wasm', 'ntwebterm/THIRD-PARTY-NOTICES.txt',
  'LICENSE', 'NOTICE.md', 'THIRD_PARTY_NOTICES.md',
]) await access(`web/${file}`);
for (const demo of ['logo', 'grids', 'lines', 'viewports']) {
  const bytes = await readFile(`web/demos/${demo}.wasm`);
  assert.deepEqual([...bytes.subarray(0, 4)], [0, 97, 115, 109], `${demo}: WASM header`);
  assert.ok(WebAssembly.validate(bytes), `${demo}: valid WASM`);
}
const html = await readFile('web/index.html', 'utf8');
for (const [, path] of html.matchAll(/(?:src|href)="([^"?#]+)"/g)) {
  if (/^(https?:|\.\/)/.test(path)) continue;
  await access(`web/${path}`);
}
for (const name of ['logo', 'grids', 'lines', 'viewports']) {
  assert.ok(html.includes(`data-demo="${name}"`), `${name}: navigation`);
}
console.log('Site links, runtime assets, and the WASM binary checked.');
