import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { planForPaths } from './impact.mjs';

// actionlint validates YAML/expressions separately. These contract checks inspect
// our intentionally simple job blocks, inline needs lists and planner selectors;
// fail visibly if those conventions change instead of silently dropping coverage.
const workflows = { tests: 'test', security: 'security', build: 'build', readiness: 'release-readiness' };
const plan = planForPaths(['.github/workflows/ci-impact.yml']);

test('Docker lifecycle builds the local amd64 machine images with the native build cache scopes', () => {
  const { target } = JSON.parse(execFileSync('docker', [
    'buildx', 'bake', '-f', 'docker-compose.yml', '-f', 'scripts/ci/runtime-integration.hcl',
    '--set', '*.args.SECURITY_REFRESH=2000-01-01', '--print', 'runtime-integration'
  ], { cwd: new URL('../../', import.meta.url), encoding: 'utf8' }));
  const images = ['egress', 'headless'];
  assert.deepEqual(Object.keys(target).sort(), images.map(id => `integration-${id}`));
  for (const id of images) {
    const image = target[`integration-${id}`];
    assert.equal(image.context, 'devmachine');
    assert.equal(image.dockerfile, id + '/Dockerfile');
    assert.deepEqual(image.tags, [`kuayle/dev-machine-${id}:0.1.0`]);
    assert.deepEqual(image.platforms, ['linux/amd64']);
    assert.equal(image.args.SECURITY_REFRESH, '2000-01-01');
    assert.equal(image['cache-from'].length, 1);
    assert.equal(image['cache-from'][0].type, 'gha');
    assert.equal(image['cache-from'][0].scope, `dev-machine-${id}-amd64`);
  }
});

for (const [scope, file] of Object.entries(workflows)) {
  test(`${scope} workflow and result gate cover the complete planner catalog`, () => {
    const text = readFileSync(new URL(`../../.github/workflows/${file}.yml`, import.meta.url), 'utf8');
    const jobsText = text.split('\njobs:\n')[1];
    assert.ok(jobsText, 'expected top-level jobs');
    const blocks = [...jobsText.matchAll(/^  ([\w-]+):\n([\s\S]*?)(?=^  [\w-]+:\n|$(?![\s\S]))/gm)];
    const jobs = Object.fromEntries(blocks.map((match) => [match[1], match[2]]));
    assert.deepEqual(Object.keys(jobs).filter((id) => !['changes', 'result'].includes(id)).sort(), [...plan.jobs[scope]].sort());
    const dependencies = jobs.result.match(/^    needs: \[([^\]]+)\]$/m)?.[1].split(',').map((id) => id.trim());
    assert.deepEqual(dependencies?.sort(), ['changes', ...plan.jobs[scope]].sort());
    assert.match(jobs.result, /^    if: always\(\)$/m);
    assert.match(jobs.result, /ref: \$\{\{ github.sha \}\}/);
    assert.match(jobs.result, new RegExp(`run: node scripts/ci/check-results.mjs ${scope}`));
    for (const [, block] of Object.entries(jobs)) {
      for (const match of block.matchAll(/fromJSON\(needs\.changes\.outputs\.plan\)\.([\w.]+)/g)) {
        let value = plan;
        for (const key of match[1].split('.')) {
          assert.ok(value != null && Object.hasOwn(value, key), `unknown planner selector ${match[1]}`);
          value = value[key];
        }
      }
    }
  });
}


test('release runtime checks consume refreshed source while PR checks survive skipped publishing', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const source = workflow.split('  release-source:\n')[1].split('  release-context:\n')[0];
  const context = workflow.split('  release-context:\n')[1].split('  build:\n')[0];
  const build = workflow.split('  build:\n')[1].split('  dev-machine-images:\n')[0];
  const runtime = workflow.split('  dev-machine-images:\n')[1].split('  result:\n')[0];
  assert.ok(source.indexOf('run: node scripts/ci/upgrade-agent-clis.mjs') < source.indexOf('- name: Commit version bump'));
  // main's ruleset lets only deploy keys push the bump without a pull request.
  assert.match(source, /ssh-key: \$\{\{ secrets\.RELEASE_BUMP_DEPLOY_KEY \}\}/);
  assert.match(source, /source_sha: \$\{\{ steps.source.outputs.sha \}\}/);
  assert.match(source, /git add devmachine\/common\/install-agent-clis.sh devmachine\/headless\/Dockerfile/);
  // Automatic releases and manual republishes share one validated source/tag context.
  assert.match(context, /ref: \$\{\{ github\.event_name == 'workflow_dispatch' && 'main' \|\| needs\.release-source\.outputs\.source_sha \}\}/);
  assert.match(context, /run: bash scripts\/ci\/release-context\.sh/);
  assert.match(context, /INCLUDE_ARM64: \$\{\{ contains\(fromJSON\(needs\.changes\.outputs\.plan\)\.architectures, 'arm64'\) \}\}/);
  assert.doesNotMatch(context, /gh api|git log/);
  // Application images are built from that context, without repeating the bump.
  assert.match(build, /needs: \[changes, release-source, release-context\]/);
  assert.match(build, /ref: \$\{\{ needs.release-context.outputs.source_ref \}\}/);
  assert.doesNotMatch(build, /Commit version bump|git push/);
  assert.match(runtime, /needs: \[changes, release-source\]/);
  assert.match(runtime, /!cancelled\(\)/);
  assert.match(runtime, /github.event_name != 'release' \|\| needs.release-source.result == 'success'/);
  assert.match(runtime, /ref: \$\{\{ needs.release-source.outputs.source_sha \|\| github.event.pull_request.head.sha \|\| github.sha \}\}/);
});

test('releases publish the scanned runtime images the updater pulls; PR builds never push', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const action = readFileSync(new URL('../../.github/actions/dev-machine-image/action.yml', import.meta.url), 'utf8');
  const compose = readFileSync(new URL('../../selfhosting/docker-compose.yml', import.meta.url), 'utf8');
  const runtime = workflow.split('  dev-machine-images:\n')[1].split('  dev-machine-publish:\n')[0];
  const publish = workflow.split('  dev-machine-publish:\n')[1].split('  dev-machine-manifests:\n')[0];
  const manifests = workflow.split('  dev-machine-manifests:\n')[1].split('  result:\n')[0];
  for (const job of [runtime, publish]) assert.match(job, /uses: \.\/\.github\/actions\/dev-machine-image/);
  assert.doesNotMatch(runtime, /packages: write|docker push|login-action/);
  assert.match(action, /push: false\n\s+load: true/);
  // The pushed image is the one that passed the smoke tests and scan.
  assert.ok(action.indexOf('Scan native architecture image') > action.indexOf('Build native architecture image'));
  assert.match(publish, /needs: \[changes, release-source, release-context\]/);
  assert.match(publish, /needs.release-context.result == 'success'/);
  // The planner decides whether the native arm64 jobs run.
  assert.match(publish, /architecture: \$\{\{ fromJSON\(needs\.changes\.outputs\.plan\)\.architectures \}\}/);
  assert.doesNotMatch(publish, /architecture: \[amd64, arm64\]/);
  assert.doesNotMatch(publish, /needs.build|max-parallel/);
  assert.match(publish, /packages: write/);
  assert.ok(publish.indexOf('docker push') > publish.indexOf('uses: ./.github/actions/dev-machine-image'));
  assert.match(publish, /ref: \$\{\{ needs.release-context.outputs.source_ref \}\}/);
  // Release tags appear only once the application images are published too.
  assert.match(manifests, /needs: \[changes, release-context, build, dev-machine-publish\]/);
  assert.match(manifests, /needs.build.result == 'success' && needs.dev-machine-publish.result == 'success'/);
  assert.match(manifests, /imagetools create/);
  assert.match(manifests, /if \[ "\$INCLUDE_ARM64" = "true" \]/);
  assert.match(manifests, /sources\+=\("\$REPOSITORY:\$VERSION-arm64"\)/);
  assert.match(manifests, /PUBLISH_LATEST/);
  // Updater convention: Compose service NAME is published as kuayle-NAME.
  const services = [...compose.matchAll(/^  ([a-z0-9-]+):\n(?:    .*\n)*?    profiles: \["dev-machine-images"\]/gm)].map((match) => match[1]);
  assert.equal(services.length, 3);
  const packages = planForPaths([], 'release').devImages.map((image) => image.package);
  assert.deepEqual(packages.sort(), ['machine-gateway', 'machine-manager', ...services].map((name) => `kuayle-${name}`).sort());
});

test('automatic releases are amd64-only; manual dispatch opts into arm64', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const context = workflow.split('  release-context:\n')[1].split('  build:\n')[0];
  const build = workflow.split('  build:\n')[1].split('  # Promote :latest')[0];
  assert.match(workflow, /workflow_dispatch:\n    inputs:\n      release_tag:/);
  assert.match(workflow, /include_arm64:[\s\S]*?type: boolean\n        default: false/);
  assert.match(workflow, /include_arm64: \$\{\{ inputs\.include_arm64 \|\| false \}\}/);
  // The planner is the single source of the architecture selection.
  assert.match(context, /INCLUDE_ARM64: \$\{\{ contains\(fromJSON\(needs\.changes\.outputs\.plan\)\.architectures, 'arm64'\) \}\}/);
  assert.match(build, /include_arm64 == 'true'/);
  assert.match(build, /platforms: \$\{\{ needs\.release-context\.outputs\.include_arm64 == 'true' && 'linux\/amd64,linux\/arm64' \|\| 'linux\/amd64' \}\}/);
  // Application images stay on the single build-push-action push path so their
  // provenance attestations are preserved. They publish the version tag only;
  // latest is promoted after every build succeeds.
  assert.match(build, /uses: docker\/build-push-action@/);
  assert.match(build, /push: true/);
  assert.doesNotMatch(build, /imagetools create|:latest/);
  // Every application image builds in its own matrix job.
  assert.match(build, /name: Build Images \(\$\{\{ matrix\.image\.name \}\}\)\n/);
  assert.match(build, /matrix:\n        image: \$\{\{ fromJSON\(needs\.changes\.outputs\.plan\)\.releaseImages \}\}/);
  assert.match(build, /context: \$\{\{ matrix\.image\.context \}\}/);
  assert.match(build, /tags: \$\{\{ env\.IMAGE_PREFIX \}\}\/\$\{\{ matrix\.image\.package \}\}:\$\{\{ needs\.release-context\.outputs\.tag \}\}/);
  assert.match(build, /cache-from: type=gha,scope=\$\{\{ matrix\.image\.id \}\}-\$\{\{ needs\.release-context\.outputs\.include_arm64 == 'true' && 'multi' \|\| 'amd64' \}\}/);
});

test('latest is promoted only after successful builds and by exact digest', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const build = workflow.split('  build:\n')[1].split('  # Promote :latest')[0];
  const promote = workflow.split('  promote-latest:\n')[1].split('  dev-machine-images:\n')[0];
  const manifests = workflow.split('  dev-machine-manifests:\n')[1].split('  result:\n')[0];
  assert.doesNotMatch(build, /:latest/);
  assert.match(promote, /needs: \[changes, release-context, build, dev-machine-publish\]/);
  assert.match(promote, /gh api .*releases\/latest/);
  assert.match(promote, /imagetools create/);
  assert.match(promote, /before=.*after=/s);
  assert.match(promote, /if \[ "\$before" != "\$after" \]/);
  assert.match(manifests, /Confirm release is still latest/);
  assert.match(manifests, /PUBLISH_LATEST: \$\{\{ steps\.latest\.outputs\.publish \}\}/);
  for (const job of [promote, manifests]) {
    assert.match(job, /concurrency:\n(?:      #.*\n)*      group: latest-\$\{\{ matrix\.image\.package \}\}/);
  }
});

test('release publishing serializes and change detection gates the version bump', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const source = workflow.split('  release-source:\n')[1].split('\n    name:')[0];
  assert.match(workflow, /concurrency:\n(?:  #.*\n)*  group: .*format\('release-publish-\{0\}', github\.event\.release\.tag_name \|\| inputs\.release_tag\).*\n  cancel-in-progress: \$\{\{ github\.event_name == 'pull_request' \}\}/s);
  assert.match(workflow, /group: release-source\n      cancel-in-progress: false/);
  assert.match(workflow, /group: release-build-\$\{\{ needs\.release-context\.outputs\.tag \}\}-\$\{\{ matrix\.image\.package \}\}\n      cancel-in-progress: false/);
  assert.match(workflow, /group: release-dev-\$\{\{ needs\.release-context\.outputs\.tag \}\}-\$\{\{ matrix\.image\.id \}\}-\$\{\{ matrix\.architecture \}\}\n      cancel-in-progress: false/);
  assert.match(source, /needs: \[changes\]/);
  assert.match(source, /needs.changes.result == 'success'/);
  assert.match(workflow, /Validate release tag before committing/);
});

test('image matrices run without artificial fan-out caps', () => {
  for (const file of ['build', 'release-readiness', 'security']) {
    const workflow = readFileSync(new URL(`../../.github/workflows/${file}.yml`, import.meta.url), 'utf8');
    assert.doesNotMatch(workflow, /max-parallel/, file);
  }
});

test('QEMU is installed only for the opt-in arm64 application build', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const build = workflow.split('  build:\n')[1].split('  dev-machine-images:\n')[0];
  const qemu = build.split('- name: Set up QEMU for optional ARM64 application images\n')[1]?.split('- name:')[0];
  assert.ok(qemu, 'expected a QEMU setup step in Build Images');
  assert.match(qemu, /if: \$\{\{ needs\.release-context\.outputs\.include_arm64 == 'true' \}\}/);
  assert.match(qemu, /platforms: arm64/);
  assert.equal((workflow.match(/docker\/setup-qemu-action/g) ?? []).length, 1);
  assert.doesNotMatch(workflow.split('  dev-machine-images:\n')[1].split('  dev-machine-publish:\n')[0], /setup-qemu/);
  assert.doesNotMatch(workflow.split('  dev-machine-publish:\n')[1].split('  dev-machine-manifests:\n')[0], /setup-qemu/);
});

test('manual release readiness defaults to amd64 and include_arm64 adds both', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/release-readiness.yml', import.meta.url), 'utf8');
  assert.match(workflow, /workflow_dispatch:\n    inputs:\n      include_arm64:/);
  assert.match(workflow, /include_arm64:[\s\S]*?type: boolean\n        default: false/);
  assert.match(workflow, /include_arm64: \$\{\{ inputs\.include_arm64 \|\| false \}\}/);
  assert.match(workflow, /architecture: \$\{\{ fromJSON\(needs\.changes\.outputs\.plan\)\.architectures \}\}/);
  assert.doesNotMatch(workflow, /setup-qemu/);
});

test('CI impact forwards the manual include_arm64 selection', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/ci-impact.yml', import.meta.url), 'utf8');
  assert.match(workflow, /include_arm64:[\s\S]*?type: boolean\n        default: false/);
  assert.match(workflow, /INCLUDE_ARM64: \$\{\{ inputs\.include_arm64 \}\}/);
});

test('release API image is built with the release number', () => {
  // Release Readiness runs the built binary to verify the stamp itself.
  const workflow = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const api = workflow.split('- name: Build & push API\n')[1].split('- name: Build & push application image\n')[0];
  assert.match(api, /VERSION=\$\{\{ steps.version.outputs.number \}\}/);
  const build = workflow.split('  build:\n')[1].split('  promote-latest:\n')[0];
  assert.match(build, /echo "number=\$\{version#v\}" >> "\$GITHUB_OUTPUT"/);
});

test('server release jobs skip cli-v* releases, which CLI Release publishes', () => {
  const build = readFileSync(new URL('../../.github/workflows/build.yml', import.meta.url), 'utf8');
  const source = build.split('  release-source:\n')[1].split('\n    name:')[0];
  assert.match(source, /if: github.event_name == 'release' && needs.changes.result == 'success' && !startsWith\(github.event.release.tag_name, 'cli-v'\)/);
  assert.match(source, /needs: \[changes\]/);
  const impact = readFileSync(new URL('../../.github/workflows/ci-impact.yml', import.meta.url), 'utf8');
  assert.match(impact, /RELEASE_TAG: \$\{\{ github.event.release.tag_name \}\}/);
  const cli = readFileSync(new URL('../../.github/workflows/cli-release.yml', import.meta.url), 'utf8');
  assert.match(cli, /tags: \['cli-v\*'\]/);
  assert.match(cli, /--latest=false/);
  assert.match(cli, /sha256sum -c checksums.txt/);
  assert.ok(cli.indexOf('sha256sum -c checksums.txt') < cli.indexOf('gh release create'));
  // Only the publishing job may write; the release is cut from the verified tag.
  assert.equal(cli.match(/contents: write/g).length, 1);
  assert.match(cli, /--verify-tag/);
});

test('Tests runs the full browser suite nightly and on release integration branches', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/test.yml', import.meta.url), 'utf8');
  const triggers = workflow.split('\nconcurrency:')[0];
  for (const event of ['push', 'pull_request']) {
    assert.match(triggers.split(`  ${event}:\n`)[1].split('\n')[0], /main.*\*\*release-integration\*\*/);
  }
  assert.match(triggers, /schedule:\n    - cron: '[0-9]+ [0-9]+ \* \* \*'/);
  assert.match(triggers, /workflow_dispatch:/);
});

test('six browser shards feed the merged report and stable Frontend Checks gate', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/test.yml', import.meta.url), 'utf8');
  const browser = workflow.split('  frontend-browser:\n')[1]?.split('  frontend-check:\n')[0] ?? '';
  const gate = workflow.split('  frontend-check:\n')[1].split('  web-check:\n')[0];
  assert.match(browser, /fail-fast: false/);
  assert.match(browser, /shard: \[1, 2, 3, 4, 5, 6\]/);
  assert.match(browser, /--fully-parallel .*--shard="\$SHARD\/6"/);
  assert.match(browser, /--test-list/);
  assert.match(browser, /--reporter=dot,github,blob/);
  assert.match(gate, /name: Frontend Checks\n/);
  assert.match(gate, /needs: \[changes, frontend-fast, frontend-browser\]/);
  assert.match(gate, /merge-reports --reporter=html/);
  // The report must still be produced when a browser test fails.
  assert.match(gate, /!cancelled\(\)/);
  assert.match(gate, /needs.frontend-browser.result/);
  assert.match(gate, /needs.frontend-fast.result/);
});

test('Frontend Security follows the planner and keeps the tag and scheduled npm audits', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/security.yml', import.meta.url), 'utf8');
  const frontend = workflow.split('  frontend-security:\n')[1].split('  docker-security:\n')[0];
  assert.match(frontend, /if: .*contains\(fromJSON\(needs\.changes\.outputs\.plan\)\.required\.security, 'frontend-security'\)/);
  assert.match(frontend, /if: github\.event_name != 'push' \|\| github\.ref != 'refs\/heads\/main'\n\s+run: node \.\.\/scripts\/ci\/npm-audit\.mjs/);
  assert.match(frontend, /- name: Build check\n\s+run: npm run build/);
});

test('worker lifecycle waits for TCP and stops before migrations when PostgreSQL stays offline', () => {
  const workflow = readFileSync(new URL('../../.github/workflows/test.yml', import.meta.url), 'utf8');
  const step = workflow.split('- name: Run authenticated worker Docker lifecycle')[1].split('\n\n')[0];
  const script = step.split('run: |\n')[1];
  for (const online of ['yes', 'no']) {
    const result = spawnSync('bash', ['-e', '-c', `
      docker() {
        if [[ $1 == exec ]]; then
          [[ " $* " == *" -h 127.0.0.1 "* && "$ONLINE" == yes ]]
        fi
      }
      sleep() { :; }
      go() { echo "go $*"; }
      ${script}
    `], { env: { ...process.env, ONLINE: online }, encoding: 'utf8' });
    if (online === 'yes') {
      assert.equal(result.status, 0, result.stderr);
      assert.match(result.stdout, /go run .* migrate up/);
    } else {
      assert.notEqual(result.status, 0);
      assert.doesNotMatch(result.stdout, /go run/);
    }
  }
});
