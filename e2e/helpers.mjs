import { spawn } from 'node:child_process'
import { once } from 'node:events'
import http from 'node:http'
import readline from 'node:readline'

export async function until(predicate, label) {
  const end = Date.now() + 20_000
  while (!predicate()) {
    if (Date.now() >= end) throw new Error(`Timed out: ${label}`)
    await new Promise(resolve => setTimeout(resolve, 10))
  }
}

// JSON-RPC peer for both the real Go sidecar and Index; no Alcove checkout needed.
export function peer(command, args, options, onRequest = async method => { throw new Error(`Unexpected host call: ${method}`) }) {
  const child = spawn(command, args, { ...options, stdio: ['pipe', 'pipe', 'pipe'] })
  const trace = { frames: [], stderr: '', exited: false }
  const pending = new Map()
  let serial = 0
  let failure
  function fail(error) {
    failure = error
    for (const waiter of pending.values()) waiter.reject(error)
    pending.clear()
  }
  const send = frame => child.stdin.write(JSON.stringify({ jsonrpc: '2.0', ...frame }) + '\n')
  child.on('error', fail)
  child.stdin.on('error', fail)
  child.on('exit', (code, signal) => {
    trace.exited = true
    trace.exitCode = code
    trace.signal = signal
    fail(new Error(`${command} exited (${code ?? signal}): ${trace.stderr}`))
  })
  child.stderr.on('data', chunk => { trace.stderr += chunk })
  const lines = readline.createInterface({ input: child.stdout })
  lines.on('line', async line => {
    try {
      const frame = JSON.parse(line)
      trace.frames.push(frame)
      if (frame.method && frame.id !== undefined) {
        try { send({ id: frame.id, result: await onRequest(frame.method, frame.params) }) }
        catch (error) { send({ id: frame.id, error: { code: -32601, message: error.message } }); fail(error) }
      } else if (!frame.method) {
        const waiter = pending.get(frame.id)
        pending.delete(frame.id)
        if (frame.error) waiter?.reject(new Error(frame.error.message))
        else waiter?.resolve(frame.result)
      }
    } catch (error) { fail(error) }
  })
  return {
    trace,
    async rpc(method, params = {}) {
      if (failure) throw failure
      const id = ++serial
      let timer
      try {
        return await new Promise((resolve, reject) => {
          pending.set(id, { resolve, reject })
          timer = setTimeout(() => reject(new Error(`${method} timed out: ${trace.stderr}`)), 30_000)
          send({ id, method, params })
        })
      } finally { clearTimeout(timer); pending.delete(id) }
    },
    async close() {
      if (trace.exited || child.pid === undefined) return
      const exited = once(child, 'exit')
      child.kill()
      const timer = setTimeout(() => child.kill('SIGKILL'), 3000)
      try { await exited } finally { clearTimeout(timer); lines.close() }
    },
  }
}

export const textOf = value => typeof value === 'string' ? value : (value || []).filter(b => b.type === 'text').map(b => b.text).join('\n')

export async function modelServer(handler) {
  const requests = []
  const errors = []
  const server = http.createServer(async (req, res) => {
    try {
      let raw = ''
      for await (const chunk of req) raw += chunk
      const body = JSON.parse(raw)
      requests.push(body)
      const { tool, args, text = 'CLI verified' } = await handler(body)
      const delta = tool ? { tool_calls: [{ index: 0, id: `call-${requests.length}`, type: 'function', function: { name: tool, arguments: JSON.stringify(args) } }] } : { content: text }
      res.writeHead(200, { 'content-type': 'text/event-stream' })
      const chunk = (delta, finish_reason) => res.write(`data: ${JSON.stringify({ id: 'fake', object: 'chat.completion.chunk', created: 1, model: 'fake', choices: [{ index: 0, delta, finish_reason }] })}\n\n`)
      chunk({ role: 'assistant', ...delta }, null)
      chunk({}, tool ? 'tool_calls' : 'stop')
      res.end('data: [DONE]\n\n')
    } catch (error) {
      errors.push(error.stack)
      res.writeHead(400, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ error: { message: error.message } }))
    }
  })
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, '127.0.0.1', resolve) })
  return {
    requests, errors, url: `http://127.0.0.1:${server.address().port}/v1`,
    async close() { server.closeAllConnections(); await new Promise(resolve => server.close(resolve)) },
  }
}
