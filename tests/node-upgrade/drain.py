"""UPGRADE_DRILL=drain bash tests/node-upgrade/run.sh，限 stack.sh 的隔离环境。上一代排不空时的三条出路。"""
import json
import os
import select
import shutil
import signal
import socketserver
import struct
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import check as lab

# build.mjs 编进节点的排空时限（秒）：idle_after 后收紧空闲回收到 idle，hard 后新一代让上一代退出。
LIMITS = json.loads((lab.BUILD / 'drain-limits.json').read_text())
# 节点平时的空闲回收（秒）与心跳间隔：心跳比平时的回收密、比收紧后的稀。
RELAY_IDLE, BEAT = 30, 10
PATHS = ('ABC', 'ABC', 'ACD')


class Active(lab.Flow):
    """一直在传的长连接，记下被断开的时刻。"""

    def transfer(self):
        super().transfer()
        self.ended = time.monotonic()


class Heartbeat(lab.Flow):
    """只有心跳的长连接：每 BEAT 秒一帧，其间一直等着对端，连接被关掉当场知道。"""

    def transfer(self):
        try:
            while not self.stop.is_set():
                data = struct.pack('!Q', self.count) + os.urandom(1016)
                self.sock.sendall(data)
                if lab.exact(self.sock, len(data) + 3) != data + b'ack':
                    raise ConnectionError('心跳回声内容不符')
                self.count += 1
                if select.select([self.sock], [], [], BEAT)[0]:
                    raise ConnectionError('心跳间隔里连接被对端关闭')
        except OSError as e:
            self.error = e
        self.ended = time.monotonic()


def generations(i):
    """这台机器上的节点进程 (上一代 pid, 新一代 pid)；只有一代时上一代是 None。"""
    config = f'/mnt/node-{i}/config.json'.encode()
    parents = {}
    for proc in Path('/proc').iterdir():
        if not proc.name.isdigit():
            continue
        try:
            args = (proc / 'cmdline').read_bytes().split(b'\0')
            if args[0].endswith(b'/pandora-native') and config in args:
                parents[int(proc.name)] = int((proc / 'stat').read_text().rsplit(')', 1)[1].split()[1])
        except OSError:
            pass
    assert 1 <= len(parents) <= 2, (i, parents)
    for pid, parent in parents.items():
        if parent in parents:
            return parent, pid
    return None, next(iter(parents))


def upgrade(i, version):
    """点名把 i 号升到面板托管的 version，返回这次交接完成的时刻。"""
    name = f'node-{i}'
    lab.wait(lambda: lab.fleet()[name][6:8] == ['available', version], f'{name} 可升 {version}')
    assert lab.upgrade_now(name) == 'sent'
    lab.wait(lambda: lab.fleet()[name][3] == version, f'{name} 装好 {version}')
    return float(Path(f'/mnt/{name}/reload-times').read_text().splitlines()[-1].split()[1])


def retired(i, name, seconds=30):
    lab.wait(lambda: generations(i)[0] is None, name, seconds)


def broken(flow, name, since, earliest, latest):
    """flow 应在 since 之后 earliest 到 latest 秒之间被节点断开。since 取 reload 命令返回的时刻，
    比节点开始计排空晚一点，下限留 2 秒。"""
    earliest = max(0, earliest - 2)
    lab.wait(lambda: flow.error, f'{name} 到 {latest} 秒仍没断开', max(1, since + latest - time.monotonic()))
    flow.worker.join(4)
    at = flow.ended - since
    assert earliest <= at <= latest, (name, at, flow.error)
    print(f'[ OK ] {name}：{at:.0f} 秒时被断开，此前连续回声 {flow.count} 次')


def drill(meters, user):
    bounds = {}

    def bill(role, i, flow, slack):
        # 被节点断开的连接，最后一帧可能已经搬了一部分：计费落在「完成的帧」到「多一帧」之间。
        bounds[role, f'node-{i}'] = (lab.expected_bytes(1, flow.count), lab.expected_bytes(1, flow.count + slack))

    # 1、2 号带着 A 的长连接升到 B：两台的上一代都在排空。A、B 都是没有排空时限的旧版。
    olds = [Active(i, meters['A']) for i in (1, 2)]
    for i in (1, 2):
        upgrade(i, 'B')
    for i, flow in zip((1, 2), olds):
        flow.check()
        assert generations(i)[0], f'node-{i} 的上一代应当还在排空'

    # 出路一（生产上那 12 台要做的）：给上一代发 SIGTERM。它照停机流程收尾，新一代不受影响。
    old, new = generations(1)
    stopped = time.monotonic()
    os.kill(old, signal.SIGTERM)
    broken(olds[0], '手工结束上一代，它手里的长连接', stopped, 0, 15)
    retired(1, '1 号上一代退出')
    assert generations(1) == (None, new), '新一代不应受影响'
    lab.new_echo(1, user)
    bill('A', 1, olds[0], 1)
    print(f'[ OK ] node-1 上一代收到 SIGTERM 后 {time.monotonic() - stopped:.0f} 秒内退出，新一代照常接客')

    # 2 号的长连接自己结束，上一代正常排空；再在 B 上开一条一直在传的。
    frames = olds[1].close()
    bounds['A', 'node-2'] = (lab.expected_bytes(1, frames),) * 2
    retired(2, '2 号上一代排空')
    capped = Active(2, meters['middle'])

    # 出路三：2 号 B→C。上一代 B 是旧版，手里的连接一直在传；新一代 C 到硬上限让它退出。
    # 1 号手工结束过上一代，照常能再升；3 号 A→C，A 手里没有连接，马上排空。
    lab.stage('C')
    upgrade(1, 'C')
    since_capped = upgrade(2, 'C')
    upgrade(3, 'C')
    retired(3, '3 号上一代排空')
    busy, beat = Active(3, meters['middle']), Heartbeat(3, meters['A'])
    # 平时的空闲回收不碰心跳连接：等过一个回收周期再加一次心跳间隔。
    time.sleep(RELAY_IDLE + BEAT + 5)
    for flow in (capped, busy, beat):
        flow.check()
    print(f'[ OK ] 平时空闲回收 {RELAY_IDLE} 秒，每 {BEAT} 秒一次心跳的长连接没有被回收')

    # 出路二：3 号 C→D。上一代 C 带新逻辑，排空满 idle_after 后只断心跳连接，在传的不动。
    lab.stage('D')
    since = upgrade(3, 'D')
    # 收紧后，连接在自己下一次计时到点时才按新值判：最晚再过一个平时的回收周期，加一次心跳间隔。
    broken(beat, '排空超过时限，只剩心跳的长连接', since, LIMITS['idle_after'],
           LIMITS['idle_after'] + RELAY_IDLE + BEAT + LIMITS['idle'] + 5)
    busy.check()
    assert time.monotonic() - since < LIMITS['hard'] - 5 and generations(3)[0], '在传的连接应当还在上一代上'
    bill('A', 3, beat, 1)
    print('[ OK ] 同一个上一代上一直在传的长连接没有被断')

    # 硬上限：两台的新一代各自到点关掉控制通道，上一代等 5 秒后强关剩下的连接并退出。
    for i, flow, at in ((2, capped, since_capped), (3, busy, since)):
        broken(flow, f'node-{i} 排空超过硬上限，一直在传的长连接', at, LIMITS['hard'], LIMITS['hard'] + 25)
        retired(i, f'{i} 号上一代退出')
        lab.new_echo(i, user)
        bill('middle', i, flow, 1)
    return bounds


def verify_traffic(meters, bounds):
    for role in meters:
        low, high = (sum(b[side][2] for (r, _), b in bounds.items() if r == role) for side in (0, 1))
        bounds[role, 'quota'] = ((0, 0, low), (0, 0, high))
    # 被强关的上一代把最后一轮流量落盘，由新一代补报。追平下限后再跨一个上报周期（60 秒 ±10%），
    # 重记会在这段时间里超过上限。
    end, settled = time.monotonic() + 240, None
    while True:
        actual = lab.panel_bytes(meters)
        for key, values in actual.items():
            assert key in bounds and all(a <= h for a, h in zip(values, bounds[key][1])), (key, values, bounds.get(key))
        if all(key in actual and all(a >= lo for a, lo in zip(actual[key], floor)) for key, (floor, _) in bounds.items()):
            settled = settled or time.monotonic()
            if time.monotonic() - settled >= 75:
                break
        elif time.monotonic() > end:
            raise TimeoutError({k: (actual.get(k), v) for k, v in bounds.items()})
        time.sleep(5)
    for key, values in sorted(actual.items()):
        print('[ OK ]', *key, '上行、下行、计费（字节）', *values, '下限', *bounds[key][0])


def main():
    assert __debug__ and os.getppid() == 1 and os.getuid() == 0
    assert lab.sql('SELECT current_database()') == 'pandora_upgrade_e2e'
    shutil.copytree(lab.BUILD / 'B', lab.DIST)
    echo = socketserver.ThreadingTCPServer(('127.0.0.1', 19999), lab.Echo)
    echo.daemon_threads = True
    threading.Thread(target=echo.serve_forever, daemon=True).start()
    meters = {}
    hosts, user = lab.fixture(meters, connection_idle_seconds=RELAY_IDLE)
    for i in lab.NODES:
        lab.wait(lambda: lab.ready(i, user), f'节点 {i} 初次真连')
    lab.wait(lambda: all(r[6:8] == ['available', 'B'] for r in lab.fleet().values()), '初始预检')
    stop = threading.Event()
    with ThreadPoolExecutor(max_workers=len(lab.NODES)) as pool:
        probes = [pool.submit(lab.sample, i, meters['new'], stop) for i in lab.NODES]
        try:
            bounds = drill(meters, user)
            assert all(host.poll() is None for host, _ in hosts)
        finally:
            stop.set()
    for i, path, probe in zip(lab.NODES, PATHS, probes):
        times = Path(f'/mnt/node-{i}/reload-times').read_text().splitlines()
        lab.verify_samples(i, path, probe.result(), [tuple(map(float, line.split())) for line in times])
        count = len(probe.result())
        bounds['new', f'node-{i}'] = (lab.expected_bytes(count, count),) * 2
    verify_traffic(meters, bounds)
    lab.installed(*PATHS)
    print('[ OK ] 三条出路都没有让新连接失败过一次')


if __name__ == '__main__':
    main()
