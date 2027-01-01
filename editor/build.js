import fs from 'node:fs'
import { build } from 'esbuild'
import { compile } from 'tailwindcss'

const read = (path) => fs.readFileSync(path, 'utf8')
const css = await compile(
  ['theme', 'preflight', 'utilities']
    .map(
      (name) =>
        '@layer ' +
        (name === 'preflight' ? 'base' : name) +
        ' {' +
        read('node_modules/tailwindcss/' + name + '.css') +
        '}',
    )
    .join('\n'),
)
const classes = ['cp', 'frontend'].flatMap((dir) =>
  fs
    .readdirSync('../views/' + dir)
    .flatMap((file) =>
      read('../views/' + dir + '/' + file).split(/[^a-zA-Z0-9_:/.[\]%-]+/),
    ),
)
fs.writeFileSync('../public/panel.css', css.build([...new Set(classes)]))
const result = await build({
  entryPoints: ['index.js'],
  bundle: true,
  minify: true,
  metafile: true,
  outfile: '../public/bard.js',
})
const packages = new Set(
  Object.keys(result.metafile.inputs)
    .map((file) => file.match(/^node_modules\/(?:@[^/]+\/)?[^/]+/g)?.[0])
    .filter(Boolean),
)
const font = 'node_modules/@fontsource-variable/geist'
fs.copyFileSync(
  font + '/files/geist-latin-wght-normal.woff2',
  '../public/geist.woff2',
)
packages.add(font)
let licenses = ''
for (const dir of packages) {
  const file = fs
    .readdirSync(dir)
    .find((name) => /^licen[cs]e(\.\w+)?$/i.test(name))
  if (file) licenses += dir.slice(13) + '\n' + read(dir + '/' + file) + '\n'
  else if (dir === 'node_modules/alpinejs')
    licenses += 'alpinejs\n' + read('alpine-license.txt') + '\n'
  else throw Error('Missing license for ' + dir)
}
fs.writeFileSync('../public/licenses.txt', licenses)
