// 占位本身首帧就可见；扫光随分包到达，不阻塞正文。
export function drawSkeleton(node: HTMLElement | null) {
  if (!node) return
  void import('./skullet-paint')
    .then(({ paint }) => {
      if (node.isConnected) paint(node)
    })
    .catch(() => undefined)
}
