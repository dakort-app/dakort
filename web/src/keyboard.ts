// keyboard.ts marks the page while a phone's on-screen keyboard is up
// (data-keyboard on <html>), read from how much of the window the visual
// viewport still shows: iOS shrinks that, not the window. The composer
// drops its home-indicator inset then, which would only leave a gap above
// the keys. While it is up the app is pinned to what the keyboard leaves
// of the screen (--vv-top, --vv-height), as the phone terminal is: left
// to iOS's own scroll, the composer stopped short of the keys from the
// second time the keyboard opened. iOS also pans the page to the focused
// box after the resize, and a position read before that pan put the app
// a status bar too high or too low, so the page goes back to the top and
// the position is read again over the next frames.
export function startKeyboard() {
  const vv = window.visualViewport
  if (!vv || !matchMedia('(pointer: coarse)').matches) return
  const root = document.documentElement
  const check = () => {
    // Against the page's own height, not innerHeight: once iOS pans the
    // page for the keyboard it shrinks innerHeight too (932 to 578 on a
    // 932 pt screen), and the keyboard then read as down.
    const up = vv.height < document.documentElement.clientHeight * 0.8
    if (up) {
      if (window.scrollY || vv.offsetTop) window.scrollTo(0, 0)
      root.style.setProperty('--vv-top', vv.offsetTop + 'px')
      root.style.setProperty('--vv-height', vv.height + 'px')
    }
    if (up !== root.hasAttribute('data-keyboard')) root.toggleAttribute('data-keyboard', up)
  }
  let frames = 0
  const settle = () => {
    check()
    if (frames-- > 0) requestAnimationFrame(settle)
  }
  const soon = () => {
    const idle = frames <= 0
    frames = 30 // about half a second, the length of iOS's keyboard and pan animations
    if (idle) settle()
  }
  vv.addEventListener('resize', soon)
  vv.addEventListener('scroll', soon)
  window.addEventListener('scroll', soon)
  document.addEventListener('focusin', soon)
  check()
}
