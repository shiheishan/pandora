# HY3 最小可复核字节向量

状态：规范示例，使用虚构数据，不包含凭据。当前套件已有编解码测试，但尚未将下列向量装成独立跨实现 Golden 测试；此缺口不得算作已完成。

所有 hex 按左到右连续字节，整数为网络字节序；QUIC varint 使用最短合法编码。

## 1. TCP 请求（无 payload、无 padding）

目标 `example.test:80`（15 字节）：

```text
44 01                                      # varint(0x401)
0f                                         # 地址长度 15
65 78 61 6d 70 6c 65 2e 74 65 73 74 3a 38 30
00                                         # padding 长度 0
```

成功响应、无错误消息/填充：`00 00 00`。

## 2. UDP 消息（未套 FEC）

session_id=1，packet_id=2，不分片，目标 `example.test:53`（15 字节），payload ASCII `A`：

```text
00 00 00 01                                # session id
00 02                                      # packet id
00 01                                      # fragment id=0, count=1
0f                                         # 地址长度
65 78 61 6d 70 6c 65 2e 74 65 73 74 3a 35 33
41                                         # payload
```

这只是 UDP 编码向量，不表示服务端一定允许或能解析这个虚构域名。

## 3. FEC 组（k=2，group=0）

输入两个抽象 payload：`41`、`42 43`。这里测试 FEC 本身，不把单字节当成合法 HY2 UDP 消息。

| 帧 | hex |
|---|---|
| data index 0 | `00 00 00 00 41` |
| data index 1 | `00 00 01 00 42 43` |
| parity | `00 00 ff 02 00 03 03 43` |

推导：`00 01 41 00 XOR 00 02 42 43 = 00 03 03 43`。

若 data index 0 丢失，用 parity XOR `00 02 42 43` 得 `00 01 41 00`，长度字段 1，因此恢复 `41`。

禁止把本格式误写为 4 字节 GroupID/2 字节 Seq 或 Reed-Solomon K/M 帧。

## 4. TCP fallback

TLS 完成后发 ASCII `HY3TCP/1`：

```text
48 59 33 54 43 50 2f 31
```

随后一个内容为 `01 02 03` 的抽象包：`00 03 01 02 03`。仅测试包边界，不代表该内容是合法 QUIC。

## 5. 配置等价性（不是线协议 Golden）

[单节点导入契约](client-input.md) 的两份虚构配置应得到相同中立 HY3 settings；固定测试在 `pdnd/clientinput/input_test.go`。端口小数/越界、未知字段、重复键、SPKI/ClientHello 指纹误用、完整配置和不支持的扩展均应拒绝。`clientcore/input_interop_test.go` 用导入结果到真实 HTTP/3 服务端做 TCP/UDP 回环，但不替代独立 Mihomo 进程验收。

## 6. 尚待加入的向量

- obfs2：固定公开测试输入（派生参数、nonce、时间与填充）的 AEAD 输出，必须由独立实现或标准密码库交叉确认，不能临时随机值生成后直接宣称 Golden。
- FEC 组号/UDP 包号回绕，乱序、重复、两丢、短包、非法 count 与超界长度。
- MP 令牌拒绝/满组/跨用户行为和端口池 HMAC 选样固定输入输出。
- MASQUE HTTP/3 SETTINGS、请求流标识、Context ID、Capsule 子集与不支持路径的独立对端向量。
- Fless/Fraw：待各自线协议来源核实与格式定稿后再给向量，不复用 HY3 示例代替。
