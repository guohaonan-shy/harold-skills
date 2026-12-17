/* Canvas Flow overlay. Loaded beside canvas.js in v<N>.html; works from file://.
   Reads optional attributes on each <template id="..." data-name="...">:
     data-desc="Gray description text shown under the frame"
     data-flow-to="target-id:Trigger label; other-id:Another trigger"
   Skipped completely in ?solo= mode so single-block screenshots and pixel diffs stay untouched. */
;(() => {
  'use strict'
  if (new URLSearchParams(location.search).get('solo') != null) return

  const CSS = `
.tf-layer{position:absolute;left:0;top:0;width:1px;height:1px;overflow:visible;pointer-events:none;z-index:0}
.tc-item{z-index:1}
.tf-edge{fill:none;stroke:var(--canvas-flow,#9a9a95);stroke-width:1.75;stroke-linecap:round;stroke-linejoin:round}
.tf-label-bg{fill:var(--canvas,#efefed);stroke:var(--canvas-line,rgba(0,0,0,.08));stroke-width:1}
.tf-label-text{fill:var(--canvas-ink,#6b6b68);font:500 11.5px/1 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;text-anchor:middle;dominant-baseline:central}
.tf-desc{position:absolute;left:0;top:100%;margin-top:8px;max-width:var(--w);color:var(--canvas-ink,#6b6b68);font:12px/1.45 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;user-select:text;-webkit-user-select:text;white-space:pre-wrap;word-break:break-word}
`

  const NS = 'http://www.w3.org/2000/svg'
  const svgEl = (tag, attrs) => {
    const el = document.createElementNS(NS, tag)
    if (attrs) for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, String(v))
    return el
  }

  function parseEdges(raw) {
    if (!raw) return []
    return raw
      .split(';')
      .map((part) => part.trim())
      .filter(Boolean)
      .map((part) => {
        const idx = part.indexOf(':')
        if (idx < 0) return { to: part, label: '' }
        return { to: part.slice(0, idx).trim(), label: part.slice(idx + 1).trim() }
      })
      .filter((e) => e.to)
  }

  function parsePos(el) {
    const m = (el.style.transform || '').match(/translate\(\s*([-\d.]+)px\s*,\s*([-\d.]+)px\s*\)/)
    if (!m) return { x: 0, y: 0 }
    return { x: +m[1] || 0, y: +m[2] || 0 }
  }

  function boxOf(el) {
    const { x, y } = parsePos(el)
    const frame = el.querySelector('.tc-frame') || el
    return { x, y, w: frame.offsetWidth, h: frame.offsetHeight }
  }

  function route(a, b) {
    const acx = a.x + a.w / 2
    const acy = a.y + a.h / 2
    const bcx = b.x + b.w / 2
    const bcy = b.y + b.h / 2
    const dx = bcx - acx
    const dy = bcy - acy
    const pad = 8
    let x1, y1, x2, y2, c1x, c1y, c2x, c2y

    if (Math.abs(dx) >= Math.abs(dy) * 0.6) {
      if (dx >= 0) {
        x1 = a.x + a.w + pad
        y1 = acy
        x2 = b.x - pad
        y2 = bcy
      } else {
        x1 = a.x - pad
        y1 = acy
        x2 = b.x + b.w + pad
        y2 = bcy
      }
      const bend = Math.max(40, Math.abs(x2 - x1) * 0.45)
      c1x = dx >= 0 ? x1 + bend : x1 - bend
      c1y = y1
      c2x = dx >= 0 ? x2 - bend : x2 + bend
      c2y = y2
    } else {
      if (dy >= 0) {
        x1 = acx
        y1 = a.y + a.h + pad
        x2 = bcx
        y2 = b.y - pad
      } else {
        x1 = acx
        y1 = a.y - pad
        x2 = bcx
        y2 = b.y + b.h + pad
      }
      const bend = Math.max(40, Math.abs(y2 - y1) * 0.45)
      c1x = x1
      c1y = dy >= 0 ? y1 + bend : y1 - bend
      c2x = x2
      c2y = dy >= 0 ? y2 - bend : y2 + bend
    }

    const d = `M ${x1} ${y1} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${x2} ${y2}`
    // Midpoint at t = 0.5 on cubic Bezier
    const mx = 0.125 * x1 + 0.375 * c1x + 0.375 * c2x + 0.125 * x2
    const my = 0.125 * y1 + 0.375 * c1y + 0.375 * c2y + 0.125 * y2
    return { d, mx, my }
  }

  function init() {
    const world = document.querySelector('.tc-world')
    if (!world) return

    const style = document.createElement('style')
    style.textContent = CSS
    document.head.appendChild(style)

    const itemsById = new Map()
    for (const el of world.querySelectorAll('.tc-item[data-id]')) {
      itemsById.set(el.dataset.id, el)
    }

    const edges = []
    for (const tpl of document.querySelectorAll('template[id]')) {
      const el = itemsById.get(tpl.id)
      if (!el) continue
      const desc = (tpl.dataset.desc || '').trim()
      if (desc && !el.querySelector('.tf-desc')) {
        const note = document.createElement('div')
        note.className = 'tf-desc'
        note.textContent = desc
        el.appendChild(note)
      }
      for (const edge of parseEdges(tpl.dataset.flowTo)) {
        if (itemsById.has(edge.to)) edges.push({ from: tpl.id, to: edge.to, label: edge.label })
      }
    }

    if (!edges.length) return

    const svg = svgEl('svg', { class: 'tf-layer', 'aria-hidden': 'true' })
    const defs = svgEl('defs')
    const marker = svgEl('marker', {
      id: 'tf-arrow',
      viewBox: '0 0 10 10',
      refX: '8.5',
      refY: '5',
      markerWidth: '7',
      markerHeight: '7',
      orient: 'auto-start-reverse',
    })
    marker.appendChild(svgEl('path', { d: 'M 0 1.5 L 9 5 L 0 8.5 z', fill: 'var(--canvas-flow,#9a9a95)' }))
    defs.appendChild(marker)
    svg.appendChild(defs)
    const group = svgEl('g')
    svg.appendChild(group)
    world.prepend(svg)

    let raf = 0
    const draw = () => {
      raf = 0
      group.textContent = ''
      for (const e of edges) {
        const fromEl = itemsById.get(e.from)
        const toEl = itemsById.get(e.to)
        if (!fromEl || !toEl) continue
        const { d, mx, my } = route(boxOf(fromEl), boxOf(toEl))
        group.appendChild(svgEl('path', { class: 'tf-edge', d, 'marker-end': 'url(#tf-arrow)' }))
        if (e.label) {
          const text = svgEl('text', { class: 'tf-label-text', x: mx, y: my })
          text.textContent = e.label
          const estW = Math.max(28, [...e.label].reduce((s, ch) => s + (ch.charCodeAt(0) > 127 ? 12 : 7), 0) + 16)
          const rect = svgEl('rect', { class: 'tf-label-bg', x: mx - estW / 2, y: my - 11, width: estW, height: 22, rx: 11 })
          group.appendChild(rect)
          group.appendChild(text)
        }
      }
    }
    const schedule = () => {
      if (!raf) raf = requestAnimationFrame(draw)
    }

    draw()
    const mo = new MutationObserver(schedule)
    mo.observe(world, { attributes: true, attributeFilter: ['style'], subtree: true })
    if (typeof ResizeObserver !== 'undefined') {
      const ro = new ResizeObserver(schedule)
      for (const el of itemsById.values()) {
        const frame = el.querySelector('.tc-frame')
        if (frame) ro.observe(frame)
      }
    }
  }

  document.addEventListener('DOMContentLoaded', () => requestAnimationFrame(init))
})()
