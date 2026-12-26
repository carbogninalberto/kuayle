#!/usr/bin/env node
'use strict';

// npm bundles its dependencies, so upgrading npm alone does not refresh them.
// Remove these overrides when npm ships fixes. tar 8 needs the adapter below.
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const { execFileSync } = require('node:child_process');

const patches = {
  'brace-expansion': '5.0.12',
  undici: '6.29.1',
  tar: '8.2.1',
  'ip-address': '10.5.0',
  'http-cache-semantics': '4.3.0',
};

function guardCacheSemantics(source) {
  // CVE-2026-93748 / GHSA-ch52-4w7c-c8xp remains unfixed in upstream 4.3.0.
  // max-stale must not undo maxAge() security prohibitions. Return the normal
  // revalidation result before either stale-serving path can disclose a response.
  const anchor = '    evaluateRequest(req) {\n        this._assertRequestHasHeaders(req);';
  const guard = `${anchor}

        // Kuayle security backport: CVE-2026-93748 (upstream issue #56).
        if (
            !this.storable() || this._rescc['no-cache'] ||
            (this._isShared && (
                this._rescc['proxy-revalidate'] ||
                (this._resHeaders['set-cookie'] && !this._rescc.public && !this._rescc.immutable)
            ))
        ) {
            return this._evaluateRequestMissResult(req);
        }`;
  if (source.split(anchor).length !== 2) {
    throw new Error('http-cache-semantics changed; review the security backport before building');
  }
  return source.replace(anchor, guard);
}

function findCachePackages(root) {
  const found = [];
  for (const entry of fs.readdirSync(root, { withFileTypes: true })) {
    if (!entry.isDirectory()) continue;
    const location = path.join(root, entry.name);
    if (entry.name === 'http-cache-semantics' && fs.existsSync(path.join(location, 'package.json')) &&
        JSON.parse(fs.readFileSync(path.join(location, 'package.json'))).name === entry.name) {
      found.push(location);
    } else {
      found.push(...findCachePackages(location));
    }
  }
  return found;
}

// npm 12.2.3 expects tar 7's Node streams. Adapt its callers to tar 8's
// web streams and byte inputs. Fail the build if a caller changes.
function adaptTar(root) {
  function edit(file, changes) {
    const location = path.join(root, file);
    let source = fs.readFileSync(location, 'utf8');
    for (const [pattern, replacement] of changes) {
      if (source.match(pattern)?.length !== 1) {
        throw new Error('Review tar integration in ' + file);
      }
      source = source.replace(pattern, () => replacement);
    }
    fs.writeFileSync(location, source);
  }

  edit('node_modules/pacote/lib/dir.js', [
    [/tar\.c\(options, files\)/g, "require('node:stream').Readable.fromWeb(tar.c(options, files))"],
  ]);
  edit('node_modules/pacote/lib/fetcher.js', [
    [/const extractor = tar\.x[\s\S]*?tarball\.pipe\(extractor\)\s+return p\b/g,
      `return tar.extract({ ...this.#tarxOptions({ cwd: dest }), input: tarball }).then(() => ({
      resolved: this.resolved,
      integrity: this.integrity && String(this.integrity),
      from: this.from,
    }))`],
  ]);
  edit('node_modules/node-gyp/lib/install.js', [
    [/tar\.extract\(\{\s+strip: 1,/g, 'input => tar.extract({ input, strip: 1,'],
  ]);
  edit('lib/utils/tar.js', [
    [/const stream = tar\.t\(\{/g, 'tar.listSync({ input: tarball,'],
    [/stream\.end\(tarball\)/g, ''],
  ]);
  edit('lib/commands/stage/download.js', [
    [/const stream = tar\.t\([\s\S]*?stream\.end\(tarballData\)/g,
      `tar.listSync({ input: tarballData, onEntry(entry) {
      if (entry.path === 'package/package.json') manifestJson = JSON.parse(entry.text())
    } })`],
  ]);
  edit('node_modules/libnpmdiff/lib/tarball.js', [
    [/tar\.c\(tarCreateOptions\(manifest\), files\)\.concat\(\)/g,
      "require('node:stream/consumers').buffer(tar.c(tarCreateOptions(manifest), files))"],
  ]);
  edit('node_modules/libnpmdiff/lib/untar.js', [
    [/tar\.list\(\{\s+filter: \(path, entry\) => \{/g,
      'tar.listSync({ input: item, onEntry: entry => { const path = entry.path'],
    [/entry\.concat\(\)/g, 'Buffer.from(entry.bytes())'],
    [/\.on\('error',[\s\S]*?\.end\(item\)/g, ''],
  ]);
}

// Exercise both directions without contacting the registry or running package scripts.
function testNpmArchive(staging) {
  const sample = path.join(staging, 'sample');
  const consumer = path.join(staging, 'consumer');
  fs.mkdirSync(sample);
  fs.mkdirSync(consumer);
  fs.writeFileSync(path.join(consumer, 'package.json'), '{}');
  fs.writeFileSync(path.join(sample, 'package.json'), JSON.stringify({
    name: 'archive-check', version: '1.0.0', bin: 'cli.js',
  }));
  fs.writeFileSync(path.join(sample, 'cli.js'), '#!/usr/bin/env node\nconsole.log("ready")\n');
  const args = ['--offline', '--ignore-scripts', '--no-audit', '--no-fund'];
  execFileSync('npm', ['pack', ...args], { cwd: sample });
  const archive = path.join(sample, 'archive-check-1.0.0.tgz');
  execFileSync('npm', ['install', ...args, archive], { cwd: consumer });
  const bin = path.join(consumer, 'node_modules', '.bin', 'archive-check');
  if (execFileSync(bin, { encoding: 'utf8' }).trim() !== 'ready') {
    throw new Error('npm archive round trip failed');
  }
}

function patchNpm() {
  const npmRoot = execFileSync('npm', ['root', '--global'], { encoding: 'utf8' }).trim();
  const target = path.join(npmRoot, 'npm', 'node_modules');
  const staging = fs.mkdtempSync(path.join(os.tmpdir(), 'kuayle-npm-security-'));
  try {
    execFileSync('npm', [
      'install', '--prefix', staging, '--ignore-scripts', '--package-lock=false',
      '--no-audit', '--no-fund',
      ...Object.entries(patches).map(([name, version]) => `${name}@${version}`),
    ], { stdio: 'inherit' });
    for (const [name, version] of Object.entries(patches)) {
      const packagePath = path.join(staging, 'node_modules', name);
      const actual = JSON.parse(fs.readFileSync(path.join(packagePath, 'package.json'))).version;
      if (actual !== version) throw new Error(`Unexpected ${name} version ${actual}`);
      const destination = path.join(target, name);
      if (!fs.existsSync(destination)) throw new Error(`npm no longer bundles ${name}; review its override`);
      fs.rmSync(destination, { recursive: true, force: true });
      fs.cpSync(packagePath, destination, { recursive: true });
    }
    // Optional additional roots cover vendor trees such as code-server. Only the
    // dependency with an unfixed upstream security flaw is changed in these trees.
    const cachePackages = new Set([
      path.join(target, 'http-cache-semantics'),
      ...process.argv.slice(2).flatMap(findCachePackages),
    ]);
    for (const location of cachePackages) {
      fs.rmSync(location, { recursive: true, force: true });
      fs.cpSync(path.join(staging, 'node_modules', 'http-cache-semantics'), location, { recursive: true });
      const cacheSource = path.join(location, 'index.js');
      fs.writeFileSync(cacheSource, guardCacheSemantics(fs.readFileSync(cacheSource, 'utf8')));
      execFileSync(process.execPath, [path.join(__dirname, 'test-http-cache-semantics.cjs'), location], { stdio: 'inherit' });
    }
    adaptTar(path.dirname(target));
    testNpmArchive(staging);
    execFileSync('npm', ['--version'], { stdio: 'inherit' });
  } finally {
    fs.rmSync(staging, { recursive: true, force: true });
  }
}

module.exports = { guardCacheSemantics };
if (require.main === module) patchNpm();
