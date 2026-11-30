import { lstatSync, readFileSync } from 'node:fs'
import path from 'node:path'

const { precinctCli: cli } = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'))

export const name = `precinct-${cli.provider}-cli`
export const inject = ['skills']

const windows = process.platform === 'win32'
const quote = (value) => windows
  ? "'" + value.replace(/['‘’]/g, '$&$&') + "'"
  : "'" + value.replaceAll("'", "'\\''") + "'"

function isAbsolute (value) {
  return !!value && path.isAbsolute(value) && !/[\x00-\x1f\x7f]/u.test(value)
}

export function apply (ctx) {
  const executable = process.env[cli.env]
  const config = process.env[cli.configEnv]
  if (!isAbsolute(process.env.ALCOVE_PERSONAL_HOME) || !isAbsolute(executable) || !isAbsolute(config)) return
  if (path.basename(executable) !== cli.command + (windows ? '.exe' : '')) return
  try {
    if (!lstatSync(executable).isFile()) return
  } catch {
    return
  }

  const invocation = (windows ? '& ' : '') + quote(executable)
  const identity = cli.provider === 'feishu'
    ? 'Use `--as user` where the command supports identity selection. '
    : ''
  ctx.skills.register({
    name,
    description: cli.description,
    source: 'runtime',
    content: [
      '# ' + cli.description,
      'Run this exact executable through the workspace’s native shell tool, with its normal approvals. Use the absolute path even when another copy of the command is on PATH.',
      invocation + ' --help',
      'Keep the workspace’s ' + cli.configEnv + ' setting. ' + identity +
        'Use subcommand help for the installed version. Use read-only queries to establish the target and account before requesting approval for writes.',
      'If authorization is needed, ask the user to follow the native terminal commands in the plugin settings and then check authentication there.',
    ].join('\n\n'),
  })
}
