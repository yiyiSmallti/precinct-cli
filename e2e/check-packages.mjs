// Static package contract, also applied to the tarballs extracted by index.mjs.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const contracts = {
  github: ['PRECINCT_GITHUB_CLI', 'GH_CONFIG_DIR'],
  gitlab: ['PRECINCT_GITLAB_CLI', 'GLAB_CONFIG_DIR'],
  feishu: ['PRECINCT_FEISHU_CLI', 'LARKSUITE_CLI_CONFIG_DIR'],
  wecom: ['PRECINCT_WECOM_CLI', 'WECOM_CLI_CONFIG_DIR'],
  tmeet: ['PRECINCT_TMEET_CLI', 'TMEET_CLI_CONFIG_DIR'],
  dingtalk: ['PRECINCT_DINGTALK_CLI', 'DWS_CONFIG_DIR'],
}

export function checkPackage(directory, provider) {
  const pkg = JSON.parse(fs.readFileSync(path.join(directory, 'package.json'), 'utf8'))
  assert.equal(pkg.name, `@precinct/${provider}-cli`)
  assert.equal(pkg.alcove.host, '>=0.2.0')
  assert.deepEqual(pkg.alcove.skillDirs, ['skills'])
  assert.deepEqual(pkg.files, ['bin', 'skills'])
  assert.equal(pkg.alcove.protocol, 1)
  assert.ok(pkg.alcove.capabilities.includes('runtime_launch_hook'))
  assert.deepEqual(pkg.alcove.sidecar, { darwin: 'bin/managed-cli-darwin', windows: 'bin/managed-cli.exe' })
  for (const key of ['dsh', 'main', 'exports', 'dependencies', 'scripts']) assert.equal(pkg[key], undefined, key)
  assert.equal(pkg.engines?.dsh, undefined)
  for (const name of ['cordis.patch.yml', 'lib/index.js']) assert.ok(!fs.existsSync(path.join(directory, name)), name)
  const [env, configEnv] = contracts[provider]
  assert.equal(pkg.precinctCli.env, env)
  assert.equal(pkg.precinctCli.configEnv, configEnv)
  const skillName = `precinct-${provider}-cli`
  assert.deepEqual(fs.readdirSync(path.join(directory, 'skills')), [skillName])
  const skillPath = path.join(directory, 'skills', skillName, 'SKILL.md')
  const skill = fs.readFileSync(skillPath, 'utf8')
  assert.ok(skill.startsWith(`---\nname: ${skillName}\ndescription: `))
  assert.ok(skill.includes(JSON.stringify(pkg.precinctCli.description)))
  for (const invocation of [`"$${env}" --help`, `& "$env:${env}" --help`, `"%${env}%" --help`]) {
    assert.ok(skill.includes(invocation), invocation)
  }
  assert.ok(skill.includes(`Keep ${configEnv} unchanged`))
  assert.ok(skill.includes('is unset, stop'))
  assert.ok(!/GITLAB_CONFIG_DIR|TMEET_CONFIG_DIR/.test(skill))
  if (provider === 'feishu') assert.ok(skill.includes('`--as user`'))
  return { pkg, skill, skillPath, skillName }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  assert.ok(process.argv[2], 'Usage: node e2e/check-packages.mjs <staged-directory>')
  for (const provider of Object.keys(contracts)) {
    checkPackage(path.resolve(process.argv[2], `${provider}-cli`), provider)
    console.log(`PASS static package contract: ${provider}`)
  }
}
