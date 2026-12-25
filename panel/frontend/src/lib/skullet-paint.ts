import { shimmer } from 'skullet/internal'

export function paint(node: HTMLElement) {
  if (node.matches('.boot-skel, .boot-content')) {
    for (const bar of node.querySelectorAll('i')) shimmer(bar)
  } else shimmer(node)
}
