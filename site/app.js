const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)]
const calm = matchMedia('(prefers-reduced-motion: reduce)'), night = matchMedia('(prefers-color-scheme: dark)')
const clamp = (x, a = 0, b = 1) => Math.min(b, Math.max(a, x))

// ── letters ─────────────────────────────────────────────────────────────
const h1 = $('h1'), said = h1.textContent
h1.innerHTML = `<span class="sr">${said}</span><span aria-hidden="true">` + said.split(' ').map(w => `<span class="w">${[...w].map(c => `<span class="c">${c}</span>`).join('')}</span>`).join(' ') + '</span>'
const letters = $$('.c', h1)
const wave = (frames, each = 9, o = {}) => { if (!calm.matches) letters.forEach((l, i) => l.animate(frames(i, letters.length), { duration: 900, delay: i * each, easing: 'cubic-bezier(.3,.9,.3,1)', ...o })) }
wave(() => [{ opacity: 0, transform: 'translateY(9px) rotate(7deg)', filter: 'blur(4px)' }, { opacity: 1, transform: 'none', filter: 'none' }], 14, { fill: 'backwards' })
// the headline does what the picture does
const echo = {
  bnw: () => wave(() => [{ opacity: 1 }, { opacity: .25, transform: 'translateY(-3px)' }, { opacity: 1 }]),
  compress: () => wave((i, n) => [{ transform: 'none' }, { transform: `translateX(${(n / 2 - i % (n / 1.2)) * 1.1}px) scaleX(.55)`, offset: .35 }, { transform: 'none' }], 0),
  rotate: () => wave(() => [{ transform: 'none' }, { transform: 'rotate(360deg)' }], 12),
  frames: () => wave((i) => [{ transform: 'none' }, { transform: `translateY(${[-5, 4, -3, 5][(i / 6 | 0) % 4]}px)`, offset: .3 }, { transform: 'none' }], 0, { duration: 1300 }),
  audio: () => wave((i) => [{ transform: 'none' }, { transform: `scaleY(${1.2 + Math.abs(Math.sin(i * 1.7)) * .9})` }, { transform: 'scaleY(.7)' }, { transform: `scaleY(${1.1 + Math.abs(Math.cos(i * 2.3)) * .6})` }, { transform: 'none' }], 6, { duration: 1100 }),
}

// ── words that settle ───────────────────────────────────────────────────
const signs = '·:-/|+=~<>*'
function settle(el, to) {
  cancelAnimationFrame(el.raf)
  if (calm.matches) return void (el.textContent = to)
  const from = el.textContent, t0 = performance.now(), n = Math.max(from.length, to.length)
  const step = t => {
    const k = (t - t0) / 16
    let s = ''
    for (let i = 0; i < n; i++) s += k > i * .75 + 9 ? to[i] ?? '' : k > i * .75 ? signs[Math.random() * signs.length | 0] : from[i] ?? ''
    el.textContent = s
    if (k < n * .75 + 9) el.raf = requestAnimationFrame(step); else el.textContent = to
  }
  el.raf = requestAnimationFrame(step)
}

// ── the print, in slices ────────────────────────────────────────────────
const says = {
  bnw: ['iro bnw fuji.jpg', 'Takes the colour out.'],
  compress: ['iro compress fuji.jpg', '1.3 MB, now 413 KB. It looks the same.'],
  rotate: ['iro rotate fuji.jpg', 'Right, left, or over.'],
  frames: ['iro frames fuji.mp4 --take some', 'Stills: one, a few, or all.'],
  audio: ['iro audio fuji.mp4', 'Keeps only the sound, or takes it out.'],
}
const order = Object.keys(says)
const stage = $('.stage'), cv = $('canvas', stage), cx = cv.getContext('2d'), N = 60
const colour = $('img', stage), grey = new Image
// what a slice has: where its middle is, how large, how far it is turned, how grey, and which part of the print it shows
const P = ['x', 'y', 'w', 'h', 'r', 'g', 'sx', 'sy', 'sw', 'sh'], K = P.length
const now = new Float64Array(N * K), vel = new Float64Array(N * K), goal = new Float64Array(K)
let W = 0, H = 0, big = 1, job = 'rest', was = 'rest', since = 0, from = .5, live = false, seen = true, last = 0
let mx = 0, my = 0, push = 0, hover = false

const loud = i => { const u = i / N; return .16 + .84 * Math.abs(Math.sin(u * 9.4) * Math.sin(u * 3.14)) * (.72 + .28 * Math.sin(i * 2.4)) }
function want(j, i, t) {
  const u = (i + .5) / N - .5, g = goal
  g[0] = u * W; g[1] = 0; g[2] = W / N; g[3] = H; g[4] = 0; g[5] = 0; g[6] = i / N; g[7] = 0; g[8] = 1 / N; g[9] = 1
  if (j === 'bnw') g[5] = 1
  if (j === 'compress') { const k = t < .62 ? .3 : 1; g[0] *= k; g[2] *= k; g[3] *= t < .62 ? .72 : 1 }
  if (j === 'rotate') { const k = H / W; g[4] = Math.PI / 2; g[0] *= k; g[2] *= k; g[3] *= k }
  if (j === 'frames') {
    const n = 4, q = N / n, s = i / q | 0, v = i % q, gap = W * .025, fw = (W - gap * (n - 1)) / n, z = 1 - s * .17
    g[0] = -W / 2 + s * (fw + gap) + (v + .5) * fw / q; g[1] = [-26, 18, -12, 28][s] * W / 560
    g[2] = fw / q; g[3] = fw * H / W * 1.25
    // each still is a little nearer to the top of the mountain
    g[8] = z * .8 / q; g[6] = .74 * (1 - z) + z * .2 * s / 3 + v * g[8]; g[7] = .1 * (1 - z); g[9] = z
  }
  if (j === 'audio') { g[2] = W / N * .5; g[3] = H * .92 * loud(i) * (.62 + .38 * Math.sin(t * 5.2 + i * .42) * Math.sin(t * 2.1 - i * .19)) }
  return g
}
const late = (j, i) => { const d = Math.abs((i + .5) / N - from); return j === 'rotate' ? d * .28 : j === 'compress' ? 0 : j === 'rest' ? d * .2 : d * .62 }

function size() {
  const b = stage.getBoundingClientRect(), d = Math.min(devicePixelRatio || 1, 2)
  W = b.width - 40; H = W * 2 / 3; big = d
  cv.width = b.width * d; cv.height = (b.height + 60) * d
  for (let i = 0; i < N; i++) { const g = want(job, i, 9); for (let k = 0; k < K; k++) { now[i * K + k] = g[k]; vel[i * K + k] = 0 } }
  draw()
}
function draw() {
  const w = cv.width, h = cv.height
  cx.setTransform(1, 0, 0, 1, 0, 0); cx.clearRect(0, 0, w, h)
  const iw = colour.naturalWidth, ih = colour.naturalHeight
  for (let i = 0; i < N; i++) {
    const o = i * K, r = now[o + 4], c = Math.cos(r), s = Math.sin(r), x = now[o], y = now[o + 1]
    const sw = now[o + 2] + .7, sh = Math.max(2, now[o + 3])
    cx.setTransform(big * c, big * s, -big * s, big * c, w / 2 + big * (x * c - y * s), h / 2 + big * (x * s + y * c))
    const a = clamp(now[o + 6]) * iw, b = clamp(now[o + 7]) * ih, p = Math.max(1, Math.min(now[o + 8] * iw + .7 * iw / W, iw - a)), q = Math.max(1, Math.min(now[o + 9] * ih, ih - b)), e = clamp(now[o + 5])
    if (e < 1 || !grey.complete) cx.drawImage(colour, a, b, p, q, -sw / 2, -sh / 2, sw, sh)
    if (e > 0 && grey.complete && grey.naturalWidth) { cx.globalAlpha = e; cx.drawImage(grey, a, b, p, q, -sw / 2, -sh / 2, sw, sh); cx.globalAlpha = 1 }
  }
}
function frame(t) {
  if (!live) return
  const dt = Math.min(.032, (t - last) / 1000 || .016); last = t
  const gone = (t - since) / 1000
  let busy = job === 'audio' || hover
  push *= .9
  for (let n = 0; n < 2; n++) for (let i = 0; i < N; i++) {
    const l = gone - late(job, i), g = l > 0 ? want(job, i, l) : want(was, i, 9), o = i * K
    let near = 0
    if (hover && job !== 'rotate') { const d = (now[o] - mx) / (W * .055); near = Math.exp(-d * d) }
    for (let k = 0; k < K; k++) {
      // slices are stiff, their colour is slow, and near the pointer they part like a curtain
      const stiff = k === 5 ? 60 : k === 4 ? 70 : 150, drag = k === 5 ? 15 : k === 4 ? 9 : 14
      let to = g[k]
      if (k === 1 && near) to += near * (my * .1 - 5)
      if (k === 0 && near) to += near * push * 1.4
      if (k === 3 && near) to *= 1 + near * .035
      const v = o + k, a = (to - now[v]) * stiff - vel[v] * drag
      vel[v] += a * dt / 2; now[v] += vel[v] * dt / 2
      if (Math.abs(vel[v]) > .02 || l < 0) busy = true
    }
    // the colour leaves with a small jump
    if (job === 'bnw' && l > 0 && l < dt * 1.2 && n === 0) vel[o + 1] -= 150
  }
  draw()
  if (busy || gone < 1.6) requestAnimationFrame(frame); else live = false
}
const wake = () => { if (!live && seen) { live = true; last = performance.now(); requestAnimationFrame(frame) } }

const btns = Object.fromEntries($$('.jobs button').map(b => [b.dataset.job, b])), under = $('.jobs .ink')
for (const b of Object.values(btns)) b.innerHTML = [...b.textContent].map((c, i) => `<span style="--i:${i}">${c}</span>`).join('')
const line = $('.line'), what = $('.what')
let whatIn
function mark(j) {
  for (const [k, b] of Object.entries(btns)) b.setAttribute('aria-pressed', k === j)
  const b = btns[j]; under.style.translate = b.offsetLeft + 'px'; under.style.width = b.offsetWidth + 'px'
}
function play(j, at = .74) {
  was = job; from = at; since = performance.now(); job = j
  mark(j); settle(line, says[j][0])
  clearTimeout(whatIn)
  if (calm.matches) what.textContent = says[j][1]
  else { what.animate([{ opacity: 1 }, { opacity: 0, transform: 'translateY(-4px)' }], { duration: 160, fill: 'forwards' }); whatIn = setTimeout(() => { what.textContent = says[j][1]; what.animate([{ opacity: 0, transform: 'translateY(5px)' }, { opacity: 1, transform: 'none' }], { duration: 420, easing: 'cubic-bezier(.2,.8,.2,1)', fill: 'forwards' }) }, 170) }
  document.documentElement.classList.toggle('grey', j === 'bnw')
  if (calm.matches) { for (let i = 0; i < N; i++) { const g = want(j, i, 2); for (let k = 0; k < K; k++) now[i * K + k] = g[k] } draw() } else { wake(); echo[j]() }
}
// It goes round by itself until somebody takes over, and starts again when they have been away.
let tour
const next = ms => { clearTimeout(tour); if (!calm.matches) tour = setTimeout(() => { if (seen && !document.hidden) play(order[(order.indexOf(job) + 1) % order.length]); next(4200) }, ms) }
const take = (j, at) => { play(j, at); next(14000) }

for (const [j, b] of Object.entries(btns)) {
  b.addEventListener('click', () => take(j, (b.offsetLeft + b.offsetWidth / 2) / b.parentNode.offsetWidth))
  b.addEventListener('pointerenter', e => { if (e.pointerType === 'mouse' && job !== j) take(j, (b.offsetLeft + b.offsetWidth / 2) / b.parentNode.offsetWidth) })
}
addEventListener('keydown', e => {
  if (e.metaKey || e.ctrlKey || e.altKey || e.repeat) return
  const j = order.find(o => o[0] === e.key.toLowerCase())
  if (j) take(j)
})
stage.addEventListener('pointermove', e => {
  if (calm.matches || e.pointerType !== 'mouse') return
  const b = stage.getBoundingClientRect(), x = e.clientX - b.left - b.width / 2
  push = clamp(push + e.movementX, -40, 40); mx = x; my = e.clientY - b.top - b.height / 2
  hover = true; wake()
})
stage.addEventListener('pointerleave', () => { hover = false; push = 0 })
stage.addEventListener('click', e => { const b = stage.getBoundingClientRect(); take(order[(order.indexOf(job) + 1) % order.length], (e.clientX - b.left) / b.width) })

async function begin() {
  await colour.decode().catch(() => {})
  size(); stage.classList.add('on')
  grey.src = '/fuji-bnw.webp'; await grey.decode().catch(() => {})
  await document.fonts.ready
  if (calm.matches) { mark('bnw'); return }
  // the slices come up from nothing
  for (let i = 0; i < N; i++) { now[i * K + 3] = 2; now[i * K + 1] = (i % 2 ? 1 : -1) * 40 }
  since = performance.now(); from = .74; wake()
  setTimeout(() => { if (job === 'rest') { play('bnw'); next(4200) } }, 1500)
}
begin()
let wide = innerWidth
addEventListener('resize', () => { if (innerWidth !== wide) { wide = innerWidth; size(); if (job !== 'rest') mark(job) } })
new IntersectionObserver(([e]) => { seen = e.isIntersecting; if (seen) wake(); else live = false }).observe(stage)

// ── install ─────────────────────────────────────────────────────────────
const copy = $('.copy'), code = $('code', copy), tabs = $$('.tabs button')
let cmd = tabs[0].dataset.cmd
for (const [i, t] of tabs.entries()) {
  t.addEventListener('click', () => { tabs.forEach(o => { o.setAttribute('aria-selected', o === t); o.tabIndex = o === t ? 0 : -1 }); cmd = t.dataset.cmd; settle(code, cmd); copy.classList.remove('copied') })
  t.tabIndex = i ? -1 : 0
  t.addEventListener('keydown', e => { const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key]; if (d) { const o = tabs[(i + d + tabs.length) % tabs.length]; o.focus(); o.click() } })
}
copy.addEventListener('pointermove', e => { const b = copy.getBoundingClientRect(); copy.style.setProperty('--x', e.clientX - b.left + 'px'); copy.style.setProperty('--y', e.clientY - b.top + 'px') })
copy.addEventListener('click', async () => {
  try { await navigator.clipboard.writeText(cmd) } catch { const r = document.createRange(); r.selectNodeContents(code); getSelection().removeAllRanges(); getSelection().addRange(r); return }
  cancelAnimationFrame(code.raf)
  copy.classList.add('copied'); copy.setAttribute('aria-label', 'Copied')
  if (!calm.matches) {
    code.innerHTML = ''; [...cmd].forEach((c, i) => { const s = document.createElement('span'); s.textContent = c === ' ' ? '\u00a0' : c; code.append(s); s.animate([{ transform: 'none' }, { transform: 'translateY(-6px)', color: `oklch(var(--li) .15 ${i * 8})` }, { transform: 'none' }], { duration: 520, delay: i * 9, easing: 'cubic-bezier(.3,.8,.3,1)' }) })
    setTimeout(() => { if (copy.classList.contains('copied')) code.textContent = cmd }, 520 + cmd.length * 9)
  }
  clearTimeout(copy.t); copy.t = setTimeout(() => { copy.classList.remove('copied'); copy.setAttribute('aria-label', 'Copy the command') }, 2200)
})

// ── the film ────────────────────────────────────────────────────────────
const film = $('video'), parts = $('.parts'), STARTS = [0, 7.7, 21.4, 28.9, 38.9]
parts.innerHTML = order.map((o, i) => `<button style="--i:${i}">${o}</button>`).join('')
const which = () => { const n = night.matches ? 'dark' : 'light'; film.poster = `/demo-${n}.webp`; film.src = `/demo-${n}.mp4` }
which(); night.addEventListener('change', () => { which(); film.play().catch(() => {}) })
const cells = $$('button', parts)
cells.forEach((b, i) => b.addEventListener('click', () => { film.currentTime = STARTS[i]; film.play().catch(() => {}) }))
const follow = () => {
  const t = film.currentTime, end = film.duration || 47
  cells.forEach((b, i) => { const a = STARTS[i], z = STARTS[i + 1] ?? end; b.style.setProperty('--p', clamp((t - a) / (z - a))); b.classList.toggle('now', t >= a && t < z) })
  if (!film.paused) requestAnimationFrame(follow)
}
film.addEventListener('play', follow); film.addEventListener('seeked', follow)
let stopped = calm.matches
film.addEventListener('click', () => { if (film.paused) { stopped = false; film.play() } else { stopped = true; film.pause() } })
if (calm.matches) film.controls = true
new IntersectionObserver(([e]) => { if (e.isIntersecting) { if (!stopped) film.play().catch(() => {}) } else film.pause() }, { threshold: .35 }).observe(film)

// ── things come in, and ink falls where one clicks ──────────────────────
const rise = new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { e.target.classList.add('seen'); rise.unobserve(e.target) } }), { threshold: .15 })
for (const s of ['.get', '.film', '.notes p', 'footer p']) $$(s).forEach((e, i) => { e.classList.add('rise'); e.style.setProperty('--d', i); rise.observe(e) })
let h = 20
addEventListener('pointerdown', e => {
  if (calm.matches || e.target.closest('video')) return
  h += 70
  for (let i = 0; i < 4; i++) {
    const d = document.createElement('i'), far = i && 16 + Math.random() * 22, a = Math.random() * 6.3
    d.className = 'drop'; d.style.cssText = `--s:${i ? 5 + Math.random() * 9 : 46}px;--h:${h};left:${e.pageX + Math.cos(a) * far}px;top:${e.pageY + Math.sin(a) * far}px`
    document.body.append(d)
    d.animate([{ transform: `scale(.1) rotate(${a}rad)`, opacity: .9 }, { transform: `scale(1) rotate(${a}rad)`, opacity: .7, offset: .3 }, { transform: `scale(1.25) rotate(${a}rad)`, opacity: 0 }], { duration: 1500 + i * 120, easing: 'cubic-bezier(.1,.8,.2,1)' }).onfinish = () => d.remove()
  }
})
