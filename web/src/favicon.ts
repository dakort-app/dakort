// The browser tab's icon says what the agents are doing, each state by a
// shape and a tone of its own, so it reads at 16 px among other sites'
// icons and not by hue alone: the lime OK hand on Dakort's ink square when
// all is quiet (dark), inverted to an ink hand on a lime square while a
// turn runs in this tab's folder (light), and a round green disc, the app's
// accent (--primary), when one finished there that nobody has looked at
// yet (see showIcon in store.ts). Done is the one that asks for you, so it
// is the one that changes shape. In a dark browser the disc is a brighter
// green with a dark hand, so it does not sink into a dark tab strip and still
// differs in tone from the idle lime. It was cobalt until the redesign
// made green the one accent.

export type IconState = 'idle' | 'run' | 'done'

const lime = '#c7f24f'
const ink = '#14170e'
const green = '#4d7c0f'
const greenDark = '#84cc16'

// The mark: an OK hand, the ring and three fingers in one stroke width
// (2026-12-12, it replaced the d). public/favicon.svg is the idle one,
// drawn alike.
const D =
  'M29.61 25.11 29.56 25.55 29.44 25.97 29.26 26.36 29.01 26.72 28.71 27.03 28.36 27.29 27.97 27.49 27.51 27.63 27.08 27.69 26.60 27.67 26.26 27.60 25.12 27.27 24.33 27.09 23.16 26.94 22.16 26.90 21.17 26.94 19.99 27.10 19.01 27.31 17.88 27.68 17.15 27.98 16.43 28.33 15.74 28.73 15.08 29.17 14.45 29.66 13.85 30.18 13.28 30.75 12.76 31.35 12.16 32.14 11.63 32.98 11.17 33.86 10.78 34.78 10.47 35.72 10.20 36.88 10.06 37.87 10.00 38.86 10.03 39.85 10.13 40.84 10.32 41.82 10.58 42.78 10.92 43.71 11.34 44.62 11.83 45.48 12.39 46.31 13.15 47.23 14.14 48.20 15.07 48.94 16.08 49.59 17.32 50.22 18.44 50.64 19.79 50.99 20.97 51.16 22.16 51.22 44.17 51.21 45.20 51.09 46.20 50.81 47.15 50.39 48.03 49.83 48.56 49.40 49.05 48.91 49.49 48.37 49.82 47.89 50.16 47.28 50.43 46.65 50.61 46.10 50.77 45.43 53.98 22.59 53.99 22.09 53.90 21.57 53.73 21.10 53.45 20.65 53.24 20.40 52.98 20.16 52.72 19.98 52.41 19.81 52.12 19.69 51.77 19.60 51.46 19.56 51.10 19.55 50.75 19.60 50.44 19.67 50.10 19.80 49.79 19.97 49.53 20.16 49.27 20.40 49.04 20.67 48.86 20.94 48.66 21.39 48.54 21.87 46.97 33.10 46.83 33.46 46.58 33.79 46.25 34.03 45.86 34.16 45.59 34.18 45.29 34.14 45.02 34.05 44.78 33.90 44.56 33.71 44.40 33.48 44.28 33.21 44.23 32.94 44.22 32.69 45.26 17.64 45.23 17.25 45.14 16.88 45.01 16.52 44.83 16.18 44.60 15.86 44.34 15.58 44.05 15.34 43.76 15.15 43.14 14.89 42.52 14.78 41.86 14.81 41.25 14.98 40.66 15.29 40.18 15.70 39.78 16.23 39.52 16.81 39.43 17.17 39.39 17.51 38.31 32.92 38.25 33.22 38.13 33.49 37.95 33.73 37.71 33.94 37.40 34.10 37.07 34.18 36.72 34.18 36.39 34.09 36.09 33.93 35.83 33.69 35.64 33.41 35.53 33.06 35.50 32.78 35.49 15.43 35.41 15.00 35.28 14.59 35.08 14.21 34.83 13.86 34.54 13.54 34.19 13.27 33.82 13.06 33.46 12.92 32.89 12.80 32.32 12.79 31.75 12.89 31.21 13.10 30.73 13.42 30.31 13.82 29.99 14.29 29.76 14.82 29.65 15.24 29.62 15.67 29.61 25.11ZM28.44 39.16 28.40 39.78 28.30 40.39 28.14 40.98 27.92 41.56 27.65 42.11 27.32 42.63 26.95 43.12 26.53 43.57 26.06 43.98 25.56 44.34 25.03 44.64 24.47 44.90 23.89 45.10 23.29 45.24 22.67 45.32 22.06 45.34 21.44 45.30 20.84 45.20 20.24 45.04 19.66 44.82 19.11 44.55 18.59 44.22 18.10 43.85 17.65 43.43 17.24 42.96 16.89 42.46 16.58 41.93 16.32 41.37 16.13 40.79 15.99 40.19 15.91 39.57 15.89 38.96 15.93 38.34 16.03 37.74 16.19 37.14 16.40 36.56 16.67 36.01 17.00 35.49 17.38 35.00 17.80 34.55 18.26 34.14 18.76 33.79 19.29 33.48 19.85 33.22 20.44 33.03 21.04 32.89 21.65 32.81 22.26 32.79 22.88 32.83 23.49 32.93 24.08 33.09 24.66 33.30 25.21 33.57 25.73 33.90 26.22 34.28 26.67 34.70 27.08 35.16 27.44 35.66 27.74 36.19 28.00 36.75 28.20 37.34 28.34 37.94 28.42 38.55 28.44 39.16Z'
const d = (color: string) => `<path fill="${color}" fill-rule="evenodd" d="${D}"/>`

const tile = (fill: string) => `<rect width="64" height="64" rx="14" fill="${fill}"/>`

const bodies: Record<IconState, string> = {
  idle: tile(ink) + d(lime),
  run: tile(lime) + d(ink),
  // The hand a little smaller, to sit inside the round edge.
  done:
    `<style>.b{fill:${green}}.f{fill:#fff}@media (prefers-color-scheme:dark){.b{fill:${greenDark}}.f{fill:${ink}}}</style>` +
    `<circle class="b" cx="32" cy="32" r="32"/><path class="f" fill-rule="evenodd" transform="translate(5.12 5.12) scale(.84)" d="${D}"/>`,
}

export function faviconSVG(st: IconState): string {
  return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">' + bodies[st] + '</svg>'
}

let shown: IconState = 'idle' // what index.html's favicon.svg shows
export function showFavicon(st: IconState) {
  if (st === shown) return
  shown = st
  const link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) return
  link.href = 'data:image/svg+xml,' + encodeURIComponent(faviconSVG(st))
  link.dataset.state = st // for the browser checks
}
