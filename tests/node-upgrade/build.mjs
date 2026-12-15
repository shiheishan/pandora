// 私钥只留在内存里。用 Go overlay 把测试公钥编进临时节点，不改仓库的签名根。
import { execFileSync } from 'node:child_process'
import { createHash, generateKeyPairSync, sign } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { resolve } from 'node:path'

const work = process.argv[2]
const digest = data => createHash('sha256').update(data).digest('hex')
const { publicKey, privateKey } = generateKeyPairSync('ed25519')
const pub = publicKey.export({ format: 'der', type: 'spki' }).subarray(-32)
writeFileSync(`${work}/test.pub`, pub.toString('base64'))
const key = resolve('pdnd/upgrade/keys/test-e2e.pub')
// 在测试二进制收到命令、交给安装逻辑之前记任务号。即使节点去重也能发现通道重复投递。
const session = resolve('pdnd/panel/session.go')
const receive = 'if u := body.Command.GetUpgrade(); u != nil {'
const source = readFileSync(session, 'utf8')
if (source.split(receive).length !== 2) throw new Error('请核对节点升级接收入口')
writeFileSync(`${work}/session.go`, source.replace(receive, `${receive}\nprintln("upgrade-received", u.GetJobId())`))
// 同服务器的两份配置端口相同，按独立挂载目录指定回环地址，确保真连能点到各自的进程。
const config = resolve('pdnd/node/config_apply.go')
const listen = 'raw, present := cfg["listen_ip"]'
const apply = readFileSync(config, 'utf8')
if (apply.split(listen).length !== 2) throw new Error('请核对入站监听地址入口')
writeFileSync(`${work}/config_apply.go`, apply.replace('import (', 'import (\n"os"').replace(listen,
  `if ip, err := os.ReadFile("/run/drill-ip"); err == nil { return string(ip), nil }\n${listen}`))
writeFileSync(`${work}/overlay.json`, JSON.stringify({ Replace: {
  [key]: `${work}/test.pub`, [session]: `${work}/session.go`, [config]: `${work}/config_apply.go`,
} }))
const arch = execFileSync('go', ['env', 'GOARCH'], { encoding: 'utf8' }).trim()
for (const [index, version] of [...'ABC'].entries()) {
  const serial = 101 + index
  const dir = `${work}/${version}`
  const file = `pandora-native-linux-${arch}`
  mkdirSync(dir)
  execFileSync('go', ['-C', 'pdnd', 'build', '-overlay', `${work}/overlay.json`, '-ldflags',
    `-s -w -X main.buildVersion=${version} -X main.buildSerial=${serial}`, '-o', `${dir}/${file}`, '.'], { stdio: 'inherit' })
  const sha256 = digest(readFileSync(`${dir}/${file}`))
  const manifest = JSON.stringify({ schema: 1, version, serial, artifacts: { [`linux-${arch}`]: { file, sha256 } } })
  writeFileSync(`${dir}/pdnd-manifest.json`, manifest)
  writeFileSync(`${dir}/pdnd-manifest.json.sig`, JSON.stringify({
    key_id: digest(pub).slice(0, 16), sig: sign(null, Buffer.from(manifest), privateKey).toString('base64'),
  }))
}
