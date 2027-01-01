// Letters that don't take apart into a plain letter and an accent.
const letters: Record<string, string> = {
  æ: 'ae',
  ø: 'o',
  å: 'a',
  ß: 'ss',
  œ: 'oe',
  đ: 'd',
  ł: 'l',
}
/** Turns a name into a handle. */
export const slug = (text: string, separator = '_') =>
  text
    .toLowerCase()
    .replace(/[æøåßœđł]/g, (c) => letters[c])
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .replace(/[^a-z0-9]+/g, separator)
    .replace(/^[_-]+|[_-]+$/g, '')
