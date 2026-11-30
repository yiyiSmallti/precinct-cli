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
  mkdirSync(path.join(directory, 'lib'), { recursive: true })
  mkdirSync(path.join(directory, 'bin'))
  copyFileSync(new URL('./index.js', import.meta.url), path.join(directory, 'lib', 'index.js'))
  copyFileSync(new URL('../LICENSE', import.meta.url), path.join(directory, 'LICENSE'))
  const name = `@precinct/${provider}-cli`
  const pkg = {
    name,
    version,
    description: marketDescription,
    license: 'MIT',
    type: 'module',
    main: 'lib/index.js',
    exports: {
      '.': './lib/index.js',
      './cordis.patch.yml': './cordis.patch.yml',
      './package.json': './package.json',
    },
    files: ['bin', 'lib/index.js', 'cordis.patch.yml'],
    engines: { dsh: '>=0.2.1-rc.5 <0.3.0' },
    dsh: { bundle: { patch: './cordis.patch.yml' } },
    alcove: {
      protocol: 1,
      host: '>=0.1.0 <0.2.0',
      capabilities: ['settings_page', 'runtime_launch_hook'],
      profiles: ['personal'],
      sidecar: { darwin: 'bin/managed-cli-darwin', windows: 'bin/managed-cli.exe' },
    },
    precinctCli: { provider, command, configEnv, env, description: skillDescription },
  }
  writeFileSync(path.join(directory, 'package.json'), JSON.stringify(pkg, null, 2) + '\n')
  writeFileSync(path.join(directory, 'cordis.patch.yml'),
    `- insert:\n    - id: precinct-${provider}-cli\n      name: '${name}'\n`)
}
