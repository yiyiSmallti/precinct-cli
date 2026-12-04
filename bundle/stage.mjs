import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import path from 'node:path'

function readJSON(relativePath) {
  return JSON.parse(readFileSync(new URL(relativePath, import.meta.url), 'utf8'))
}

const [destination, versionOverride, ...selected] = process.argv.slice(2)
const providers = readJSON('../providers.json')
const marketDescriptions = readJSON('./market-descriptions.json')
const versions = readJSON('./versions.json')
const targets = selected.length > 0 ? selected : Object.keys(providers)

for (const provider of targets) {
  if (!Object.hasOwn(providers, provider)) throw new Error(`Unknown provider: ${provider}`)
  const { command, configEnv, env, description: skillDescription } = providers[provider]
  const marketDescription = marketDescriptions[provider]
  if (typeof marketDescription !== 'string' || !marketDescription.trim()) {
    throw new Error(`Missing market description for ${provider}`)
  }
  const version = versionOverride || versions[provider]
  if (typeof version !== 'string' || !/^\d+\.\d+\.\d+(?:-[A-Za-z0-9.-]+)?$/.test(version)) {
    throw new Error(`Invalid package version for ${provider}`)
  }
  const directory = path.join(destination, `${provider}-cli`)
  const skillName = `precinct-${provider}-cli`
  const skillDir = path.join(directory, 'skills', skillName)
  mkdirSync(skillDir, { recursive: true })
  mkdirSync(path.join(directory, 'bin'))
  const identity = provider === 'feishu' ? 'Use `--as user` where the command supports identity selection. ' : ''
  writeFileSync(path.join(skillDir, 'SKILL.md'), [
    '---',
    `name: ${skillName}`,
    `description: ${JSON.stringify(skillDescription)}`,
    '---',
    '',
    `# ${providers[provider].title}`,
    '',
    `Use the managed executable from the ${env} environment variable through the workspace's shell tool, with its normal approvals. Keep ${configEnv} unchanged: it points to this CLI's personal configuration directory.`,
    '',
    `If ${env} or ${configEnv} is unset, stop and ask the user to install the CLI in this plugin's settings and reopen the personal workspace. Do not fall back to a command on PATH or invent an executable/config path.`,
    '',
    'Choose the syntax for the shell actually used by the tool (including PowerShell when the tool is named bash on Windows). The quotes preserve spaces in paths.',
    '',
    'macOS / POSIX shells (bash, zsh, sh; also Git Bash on Windows):',
    '```sh',
    `"$${env}" --help`,
    '```',
    '',
    'Windows PowerShell:',
    '```powershell',
    `& "$env:${env}" --help`,
    '```',
    '',
    'Windows cmd.exe:',
    '```bat',
    `"%${env}%" --help`,
    '```',
    '',
    `${identity}Use subcommand help for the installed version. Use read-only queries to establish the target and account before requesting approval for writes.`,
    '',
    'If authorization is needed, ask the user to follow the native terminal commands in the plugin settings and then check authentication there.',
    '',
  ].join('\n'))
  copyFileSync(new URL('../LICENSE', import.meta.url), path.join(directory, 'LICENSE'))
  const name = `@precinct/${provider}-cli`
  const pkg = {
    name,
    version,
    description: marketDescription,
    license: 'MIT',
    type: 'module',
    files: ['bin', 'skills'],
    alcove: {
      protocol: 1,
      host: '>=0.2.0',
      capabilities: ['settings_page', 'runtime_launch_hook'],
      profiles: ['personal'],
      skillDirs: ['skills'],
      sidecar: { darwin: 'bin/managed-cli-darwin', windows: 'bin/managed-cli.exe' },
    },
    precinctCli: { provider, command, configEnv, env, description: skillDescription },
  }
  writeFileSync(path.join(directory, 'package.json'), JSON.stringify(pkg, null, 2) + '\n')
}
