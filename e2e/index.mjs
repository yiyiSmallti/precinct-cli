// Failure modes (checked against built, extracted packages and the real Index):
// F1: missing/invalid skill or obsolete dsh metadata in any of the six packages.
// F2: sidecar hello/ready or runtime.registerLaunchHook fails; skill env is missing.
// F3: missing installation or non-personal workspace leaks managed CLI environment.
// F4: config env differs from the actual CLI contract (especially glab and tmeet).
// F5: Index does not discover/read the packaged skill, or uses an executable on PATH.
// F6: shell quoting/env propagation fails, or a real pinned CLI cannot run offline.
// F7: missing prerequisites, bad archive checksum, RPC/model failure or child leak.
// Reports include package/archive hashes, checks, model requests and runtime events.
import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { once } from 'node:events'
import { createHash } from 'node:crypto'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { checkPackage, contracts } from './check-packages.mjs'
import { modelServer, peer, textOf, until } from './helpers.mjs'

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)))
const reportDir = path.join(root, 'e2e', 'report')
const report = { platform: `${process.platform}/${process.arch}`, node: process.version, checks: [], packages: [] }
const hash = file => createHash('sha256').update(fs.readFileSync(file)).digest('hex')
function check(id, label, condition) {
  report.checks.push({ id, label, pass: !!condition })
  console.log(`${condition ? 'PASS' : 'FAIL'} ${id}: ${label}`)
  assert.ok(condition, label)
}
function tar(args, options = {}) {
  const result = spawnSync('tar', args, { maxBuffer: 256 * 1024 * 1024, ...options })
  if (result.error) throw result.error
  assert.equal(result.status, 0, `tar ${args.join(' ')}: ${result.stderr}`)
  return result.stdout
}
async function build(out) {
  const child = spawn('bash', [path.join(root, 'build.sh'), out], {
    cwd: root, stdio: 'inherit',
    env: { ...process.env, GOPROXY: 'off', GOSUMDB: 'off', GOTOOLCHAIN: 'local', GOWORK: 'off' },
  })
  const [code] = await once(child, 'exit')
  assert.equal(code, 0, 'build.sh failed')
}

// Only allow non-secret process essentials. All homes/config directories are disposable.
function cleanEnv(home) {
  const env = {}
  for (const key of ['PATH', 'SystemRoot', 'WINDIR', 'ComSpec', 'PATHEXT']) {
    if (process.env[key]) env[key] = process.env[key]
  }
  return {
    ...env, HOME: home, USERPROFILE: home, APPDATA: path.join(home, 'appdata'), LOCALAPPDATA: path.join(home, 'localappdata'),
    XDG_CONFIG_HOME: path.join(home, 'xdg'), TMPDIR: os.tmpdir(), TMP: os.tmpdir(), TEMP: os.tmpdir(),
    NO_COLOR: '1', GH_NO_UPDATE_NOTIFIER: '1', GLAB_CHECK_UPDATE: 'false', GLAB_SEND_TELEMETRY: 'false',
  }
}

let temp
try {
  const index = process.env.PRECINCT_CLI_E2E_INDEX_BIN
  const archives = process.env.PRECINCT_CLI_E2E_ARCHIVE_DIR
  assert.ok(index && path.isAbsolute(index) && fs.statSync(index).isFile(), 'Set PRECINCT_CLI_E2E_INDEX_BIN to an absolute path to Index bin.js')
  assert.ok(archives && path.isAbsolute(archives) && fs.statSync(archives).isDirectory(), 'Set PRECINCT_CLI_E2E_ARCHIVE_DIR to an absolute directory of offline CLI archives, named by releases.json SHA-256')
  assert.ok(['darwin', 'win32'].includes(process.platform), 'The packaged sidecars support macOS and Windows; run the Index e2e on one of these systems')
  assert.ok(Number(process.versions.node.split('.')[0]) >= 20, 'Node >= 20 is required')
  const destination = process.argv[2]
  assert.ok(destination && !fs.existsSync(destination), 'Usage: e2e/run.sh <new-output-directory>')
  report.index = { path: index, sha256: hash(index) }
  report.command = 'PRECINCT_CLI_E2E_INDEX_BIN=<Index bin.js> PRECINCT_CLI_E2E_ARCHIVE_DIR=<SHA-256-named archives> ALCOVE_RUNTIME_MODULES=<Index dependencies, if needed> ./e2e/run.sh <new-output-directory>'
  const pins = JSON.parse(fs.readFileSync(path.join(root, 'releases.json'), 'utf8'))
  const platform = `${process.platform === 'win32' ? 'windows' : process.platform}-${process.arch === 'x64' ? 'amd64' : process.arch}`
  for (const provider of Object.keys(contracts)) {
    const asset = pins[provider].assets[platform]
    assert.ok(asset, `No pinned ${provider} CLI for ${platform}`)
    const archive = path.join(archives, asset.sha256)
    check('F7', `${provider}: offline CLI archive matches releases.json`, fs.existsSync(archive) && hash(archive) === asset.sha256)
  }
  const out = path.resolve(destination)
  await build(out)
  temp = fs.mkdtempSync(path.join(os.tmpdir(), 'precinct-cli-index-'))
  const packages = path.join(out, 'packages')
  check('F1', 'build emits six packages', fs.readdirSync(packages).filter(file => file.endsWith('.tgz')).length === 6)

  for (const provider of Object.keys(contracts)) {
    const record = { provider }
    report.packages.push(record)
    let sidecar, runtime, model
    try {
      const tgzs = fs.readdirSync(packages).filter(file => file.startsWith(`precinct-${provider}-cli-`) && file.endsWith('.tgz'))
      assert.equal(tgzs.length, 1)
      const tgz = path.join(packages, tgzs[0])
      record.package = { path: tgz, sha256: hash(tgz) }
      // Spaces and apostrophes expose accidental path interpolation or missing quoting.
      const home = path.join(temp, `${provider} user's home`)
      const work = path.join(home, 'workspace')
      const extracted = path.join(home, 'extracted plugin')
      fs.mkdirSync(work, { recursive: true })
      fs.mkdirSync(extracted, { recursive: true })
      tar(['-xf', tgz, '-C', extracted])
      const directory = path.join(extracted, 'package')
      const { pkg, skill, skillPath, skillName } = checkPackage(directory, provider)
      check('F1', `${provider}: extracted static skill and manifest contract`, true)
      record.skill = { path: skillPath, sha256: hash(skillPath) }
      const dataDir = path.join(home, 'Alcove data')
      fs.mkdirSync(dataDir)
      const cliRoot = path.join(dataDir, 'managed-cli', provider)
      const [cliEnv, configEnv] = contracts[provider]
      let owner = 'personal'
      let workspaceID = 'cli-e2e'
      let registered = false
      const env = cleanEnv(home)
      sidecar = peer(path.join(directory, pkg.alcove.sidecar[process.platform === 'win32' ? 'windows' : 'darwin']), [], {
        cwd: directory, env: { ...env, ALCOVE_DATA_DIR: dataDir },
      }, async (method, params) => {
        if (method === 'runtime.registerLaunchHook') { registered = true; return {} }
        if (method === 'workspace.get') {
          assert.equal(params.id, 'cli-e2e')
          return { id: workspaceID, owner, cwd: work }
        }
        if (method === 'log') return {}
        throw new Error(`Unexpected sidecar host method: ${method}`)
      })
      record.sidecar = sidecar.trace
      const ready = await sidecar.rpc('hello', { protocol: 1, alcoveVersion: '0.2.0', grantedCaps: pkg.alcove.capabilities })
      check('F2', `${provider}: hello/ready name and version match package`, ready.name === pkg.name && ready.version === pkg.version)
      await until(() => registered, `${provider} runtime.registerLaunchHook`)
      const launchCtx = { workspaceId: 'cli-e2e', profile: 'personal', cwd: work }
      check('F3', `${provider}: missing installation injects no env`, Object.keys((await sidecar.rpc('launchHook', launchCtx)).env).length === 0)

      const pin = pins[provider]
      const asset = pin.assets[platform]
      const archive = path.join(archives, asset.sha256)
      const command = pkg.precinctCli.command + (process.platform === 'win32' ? '.exe' : '')
      const executable = path.join(cliRoot, pin.version, command)
      const config = path.join(cliRoot, 'config')
      fs.mkdirSync(path.dirname(executable), { recursive: true })
      fs.mkdirSync(config)
      fs.writeFileSync(executable, tar(['-xOf', archive, asset.member]), { mode: 0o755 })
      fs.writeFileSync(path.join(cliRoot, 'current.json'), JSON.stringify({ version: pin.version, executable: `${pin.version}/${command}` }))
      record.cli = { version: pin.version, archiveSHA256: asset.sha256, executableSHA256: hash(executable) }
      if (provider === 'tmeet') {
        const readme = tar(['-xOf', archive, 'package/README.md']).toString()
        const source = tar(['-xOf', archive, 'package/scripts/uninstall.js']).toString()
        check('F4', 'tmeet pinned README and source confirm TMEET_CLI_CONFIG_DIR', readme.includes('`TMEET_CLI_CONFIG_DIR`') && source.includes('process.env.TMEET_CLI_CONFIG_DIR'))
      }
      const launch = await sidecar.rpc('launchHook', launchCtx)
      const expectedEnv = { [cliEnv]: executable, [configEnv]: config }
      if (provider === 'feishu') Object.assign(expectedEnv, { LARKSUITE_CLI_NO_UPDATE_NOTIFIER: '1', LARKSUITE_CLI_NO_SKILLS_NOTIFIER: '1' })
      assert.deepEqual(launch.env, expectedEnv)
      assert.deepEqual(launch.profilePatch, [])
      check('F2', `${provider}: launchHook supplies every skill variable with isolated absolute paths`, true)
      owner = '@example/organization'
      check('F3', `${provider}: organization workspace injects no env`, Object.keys((await sidecar.rpc('launchHook', launchCtx)).env).length === 0)
      owner = 'personal'
      workspaceID = 'different-workspace'
      check('F3', `${provider}: mismatched workspace injects no env`, Object.keys((await sidecar.rpc('launchHook', launchCtx)).env).length === 0)
      workspaceID = 'cli-e2e'
      check('F3', `${provider}: plugin runtime injects no personal env`, Object.keys((await sidecar.rpc('launchHook', { ...launchCtx, plugin: '@example/plugin' })).env).length === 0)

      const syntax = process.platform === 'win32' ? 'powershell' : 'sh'
      const helpCommand = skill.match(new RegExp('```' + syntax + '\\n([^\\n]+)\\n```'))?.[1]
      assert.ok(helpCommand, `Missing ${syntax} command`)
      const invocation = helpCommand.replace(' --help', ' --version')
      const shellCommand = process.platform === 'win32'
        ? `Write-Output ("EXE=" + $env:${cliEnv}); Write-Output ("CONFIG=" + $env:${configEnv}); ${invocation}; exit $LASTEXITCODE`
        : `printf 'EXE=%s\\nCONFIG=%s\\n' "$${cliEnv}" "$${configEnv}"; ${invocation}`
      // Diagnose a CLI failure separately from a runtime/sandbox failure. This
      // baseline never substitutes for the Index read -> bash assertions below.
      const shell = process.platform === 'win32' ? 'powershell.exe' : '/bin/bash'
      const shellArgs = command => process.platform === 'win32'
        ? ['-NoLogo', '-NoProfile', '-Command', command] : ['-c', command]
      const direct = command => spawnSync(shell, shellArgs(command), { cwd: work, env: { ...env, ...launch.env }, encoding: 'utf8', timeout: 20_000 })
      const baseline = direct(shellCommand)
      record.cli.baseline = { status: baseline.status, stdout: baseline.stdout, stderr: baseline.stderr, error: baseline.error?.message }
      check('F6', `${provider}: independent real CLI shell baseline (not Index acceptance)`, baseline.status === 0 && baseline.stdout.includes(pin.version) && baseline.stdout.includes(`EXE=${executable}`) && baseline.stdout.includes(`CONFIG=${config}`))
      if (provider === 'gitlab') {
        const configPath = direct(helpCommand.replace(' --help', ' config path --dir'))
        check('F4', 'independent real glab config path matches launchHook', configPath.status === 0 && configPath.stdout.trim() === config)
      }
      let stage = 0
      model = await modelServer(body => {
        const results = body.messages.filter(message => message.role === 'tool')
        if (stage === 0) {
          const system = body.messages.filter(message => message.role === 'system').map(message => textOf(message.content)).join('\n')
          check('F5', `${provider}: model sees skill from extracted package`, system.includes(`**${skillName}** (${skillPath})`) && system.includes(pkg.precinctCli.description))
          check('F5', `${provider}: Index exposes read and bash tools`, ['read', 'bash'].every(name => body.tools.some(tool => tool.function.name === name)))
          stage++
          return { tool: 'read', args: { file_path: skillPath } }
        }
        if (stage === 1) {
          const readResult = textOf(results.at(-1)?.content)
          check('F5', `${provider}: model reads actual skill instructions`, readResult.includes(helpCommand) && readResult.includes(`Keep ${configEnv} unchanged`) && readResult.includes('is unset, stop'))
          stage++
          return { tool: 'bash', args: { command: shellCommand, timeout_ms: 20_000 } }
        }
        if (stage === 2) {
          const output = textOf(results.at(-1)?.content)
          record.cli.output = output
          if (output.includes('sandbox-exec: sandbox_apply: Operation not permitted')) {
            throw new Error('Index cannot start its macOS shell sandbox in this environment: ' + output)
          }
          check('F6', `${provider}: real pinned CLI runs through env with spaces/apostrophes`, output.includes(pin.version) && output.includes(`EXE=${executable}`) && !output.includes('Exit code '))
          check('F4', `${provider}: shell inherits correct config directory`, output.includes(`CONFIG=${config}`))
          stage++
          if (provider === 'gitlab') return { tool: 'bash', args: { command: helpCommand.replace(' --help', ' config path --dir'), timeout_ms: 20_000 } }
          return { text: 'CLI verified' }
        }
        assert.equal(provider, 'gitlab')
        assert.equal(stage, 3)
        check('F4', 'real glab resolves configuration via GLAB_CONFIG_DIR', textOf(results.at(-1)?.content).trim() === config)
        stage++
        return { text: 'CLI verified' }
      })
      record.model = { requests: model.requests, errors: model.errors }
      const indexHome = path.join(home, 'Index')
      fs.mkdirSync(indexHome)
      runtime = peer(process.execPath, [index, '--home', indexHome], {
        cwd: work,
        env: {
          ...env, ...launch.env,
          ...(process.env.ALCOVE_RUNTIME_MODULES ? { ALCOVE_RUNTIME_MODULES: process.env.ALCOVE_RUNTIME_MODULES } : {}),
          ALCOVE_PERSONAL_HOME: path.join(home, 'personal'),
          ALCOVE_PLUGIN_SKILL_DIRS: pkg.alcove.skillDirs.map(dir => path.join(directory, dir)).join(path.delimiter),
          ALCOVE_CUSTOM_BASE_URL: model.url, ALCOVE_CUSTOM_MODEL: 'fake-model', ALCOVE_CUSTOM_API: 'openai-completions', ALCOVE_CUSTOM_API_KEY: 'fake-e2e-key',
          ALCOVE_COMPACTION: '{"auto":false}',
        },
      })
      record.runtime = runtime.trace
      await runtime.rpc('initialize', { cwd: work, provider: 'custom', model: 'fake-model' })
      await runtime.rpc('session/prompt', { sessionId: provider, contentBlocks: [{ type: 'text', text: `Use ${skillName} to check the managed CLI version offline.` }] })
      await runtime.rpc('session/wait', { sessionId: provider })
      const events = runtime.trace.frames.filter(frame => frame.method === 'session.event').map(frame => frame.params.event)
      check('F6', `${provider}: shell tools succeed and Index turn completes`, events.filter(event => event.type === 'tool/result').length === (provider === 'gitlab' ? 3 : 2) && events.filter(event => event.type === 'tool/result').every(event => !event.data.isError) && events.some(event => event.type === 'turn/end' && event.data.reason.kind === 'completed'))
      check('F7', `${provider}: model script finishes without errors`, stage === (provider === 'gitlab' ? 4 : 3) && model.errors.length === 0)
      await runtime.rpc('shutdown')
      await sidecar.rpc('shutdown')
      record.pass = true
    } catch (error) {
      record.pass = false
      record.error = error.stack
      if (model?.errors.length) record.modelErrors = model.errors
      console.error(`FAIL ${provider}: ${error.message}`)
      if (record.modelErrors) console.error(record.modelErrors.join('\n'))
    } finally {
      await runtime?.close()
      await sidecar?.close()
      await model?.close()
      if (runtime && sidecar) check('F7', `${provider}: child processes reaped`, runtime.trace.exited && sidecar.trace.exited)
    }
  }
  assert.ok(report.packages.length === 6 && report.packages.every(pkg => pkg.pass), 'One or more package e2e checks failed')
  report.pass = true
} catch (error) {
  report.pass = false
  report.error = error.stack
  console.error(error.message)
  process.exitCode = 1
} finally {
  fs.mkdirSync(reportDir, { recursive: true })
  fs.writeFileSync(path.join(reportDir, 'index.json'), JSON.stringify(report, null, 2) + '\n')
  if (temp) fs.rmSync(temp, { recursive: true, force: true })
  console.log(`Report: ${path.join(reportDir, 'index.json')}`)
}
