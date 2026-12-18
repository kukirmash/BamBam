const paths = {
  home: 'M3 11 12 3l9 8v10h-6v-7H9v7H3z',
  calendar: 'M5 5h14q2 0 2 2v12q0 2-2 2H5q-2 0-2-2V7q0-2 2-2M7 3v4m10-4v4M3 10h18M8 14h2m4 0h2m-8 3h2',
  route:
    'M7 6a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0M7 6h10a3 3 0 0 1 0 6H7a3 3 0 0 0 0 6h10m5 0a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0',
  team: 'M14 8a4 4 0 1 1-8 0 4 4 0 1 1 8 0M2 21v-2q0-5 8-5t8 5v2M17 5q5 3 0 6m2 4q3 1 3 5',
  bus: 'M5 18V6q0-3 3-3h8q3 0 3 3v12H5zm0-6h14M5 7h14M7 18v3m10-3v3M8 15h1m6 0h1',
  doc: 'M5 3h9l5 5v13H5zM14 3v6h5M9 13h6m-6 4h4',
  money: 'M3 5h18v14H3zM3 10h18M7 15h3',
  star: 'm12 2 3 6.6 7 1-5 5 .9 7-5.9-3.5-6 3.5 1-7-5-5 7-1z',
  chart: 'M4 3v17h17M9 15v-4m5 4V5m5 10V8',
  bell: 'M4 17h16q-2-3-2-8a6 6 0 1 0-12 0q0 5-2 8m6 3q2 2 4 0',
  down: 'm6 9 6 6 6-6',
  right: 'm9 6 6 6-6 6',
  left: 'm15 6-6 6 6 6',
  plus: 'M12 4v16M4 12h16',
  close: 'M5 5l14 14m0-14L5 19',
  menu: 'M3 6h18M3 12h18M3 18h18',
  filter: 'M3 7h4m4 0h10M3 17h10m4 0h4M7 5h4v4H7zM13 15h4v4h-4z',
  search: 'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0M16 16l5 5',
  walk: 'M15 4a1.5 1.5 0 1 1-3 0 1.5 1.5 0 1 1 3 0M5 13l2-4 5-2 3 5 4 1M12 7l-2 8 5 2 1 5M10 15l-4 6',
  reset: 'M4 4v6h6M4 10a8.5 8.5 0 1 1 2 8',
  list: 'M4 6h1m4 0h11M4 12h1m4 0h11M4 18h1m4 0h11',
  pin: 'M12 22S4 14 4 9a8 8 0 1 1 16 0q0 5-8 13M15 9a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
}
const icon = (k) =>
  `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[k]}"/></svg>`
const repeat = (n, fn) => Array.from({ length: n }, (_, i) => fn(i)).join('')
// Architectural silhouettes and reflections along the Neva
function panorama(i = 0, wide = false) {
  const [sky, water, wall, shade, roof, sun] = [
    ['#92c9f3', '#5189bc', '#f9deb0', '#bf7960', '#304f78', '#ffe39c'],
    ['#ffccaf', '#887bad', '#fff1d2', '#bc6271', '#67466b', '#fff5c3'],
    ['#b2d8e9', '#407a8b', '#e2f2d9', '#45867b', '#174b56', '#fff5d0'],
    ['#9a9bdd', '#5754a2', '#f6bca2', '#a65d79', '#383969', '#ffd497'],
    ['#f8deb4', '#7bbdc3', '#feecd2', '#c98147', '#275969', '#fffcdf'],
  ][i % 5]
  const house = (x, y, n) =>
    `<g transform="translate(${x} ${y})"><path fill="${shade}" d="M0 0h${n * 7}v45H0z"/><path fill="${roof}" d="M-1 0l5-6h${n * 7 - 8}l5 6z"/>${repeat(n, (j) => `<path fill="${wall}" d="M${j * 7} 1h2v35h-2zm3 3h2v4h-2zm0 9h2v5h-2z"/>`)}<path stroke="${wall}" stroke-width="2" d="M0 1h${n * 7}M0 11h${n * 7}"/></g>`
  const dome = (x, y, s) =>
    `<g transform="translate(${x} ${y}) scale(${s})"><path fill="${roof}" d="M-13 50V0h26v50M-3-13v-6h6v6"/><path stroke="${roof}" d="M0-26v9"/><path fill="#edaa46" d="M-14 0Q-13-14 0-14T14 0"/><path fill="#fff1ab" d="M-11 0Q-10-12 0-14Q-5-11-5 0"/>${repeat(6, (j) => `<path stroke="${wall}" stroke-width="2" d="M${j * 5 - 12} 1v15"/>`)}<path fill="${wall}" d="M-20 23 0 14 20 23z"/></g>`
  const city =
    house(-4, 49, 9) +
    house(57, 44, 12) +
    dome(44, 23, i % 2 ? 0.6 : 1) +
    house(22, 45, 6) +
    dome(76, 34, 0.48) +
    `<path fill="${roof}" d="M85 62V40h3V26h2L92 3l2 23h2v14h3v22"/>`
  return `<svg aria-hidden="true" class="scene" viewBox="${wide ? '-120 -12 330 100' : i % 2 ? '23 0 100 80' : '0 0 100 80'}" preserveAspectRatio="xMidYMax slice"><rect x="-140" y="-20" width="370" height="120" fill="${sky}"/><circle cx="${i % 2 ? 70 : 18}" cy="23" r="13" fill="${sun}"/><path fill="white" opacity=".55" d="M-80 32q15-13 30-7t48 7M94 15q12-8 16-4t32 4"/>${house(-130, 55, 20) + city + house(124, 50, 14) + dome(168, 29, 0.8)}<path fill="${water}" d="M-140 62h360v40h-360z"/><path fill="${roof}" d="M-130 60h350v4h-350z"/>${repeat(45, (j) => `<path stroke="${wall}" opacity=".6" d="M${((j * 47) % 340) - 125} ${65 + (j % 16)}h${(j % 12) + 5}"/>`)}<path fill="${roof}" d="M-60 71v-5H5V45H7v21h18l3 5h-12Q4 64-9 71h-5q-18-8-35 0M112 70v-4h30l20-13 2 3-19 14z"/><path fill="none" stroke="${roof}" d="M56 12q3-1 5 2 2-4 5-4m-60 9q3 0 4 2 2-3 5-3"/></svg>`
}
