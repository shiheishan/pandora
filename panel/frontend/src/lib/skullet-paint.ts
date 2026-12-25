import { Ghost, shimmer } from 'skullet/internal'

export { fadeIn } from 'skullet/internal'

export function paint(node: HTMLElement) {
  if (node.hasAttribute('skullet-loading')) {
    for (const button of node.querySelectorAll('button, [data-slot="button"]')) button.setAttribute('skullet-block', '')
    return new Ghost(node, { exact: true })
  }
  if (node.matches('.boot-skel')) {
    for (const bar of node.querySelectorAll('i')) shimmer(bar)
  } else shimmer(node)
}
