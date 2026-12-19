export type Diff = { kind: 'same' | 'remove' | 'add'; text: string }

// 以最长公共子序列对齐版本，插入段落不会让后续所有行都标为差异。
export function difference(previous: string, current: string): Diff[] {
  const lines = (text: string) => text.split(/\r?\n/).filter((x) => x.trim())
  const a = lines(previous),
    b = lines(current)
  const lengths = Array.from({ length: a.length + 1 }, () => new Uint16Array(b.length + 1))
  for (let i = a.length - 1; i >= 0; i--)
    for (let j = b.length - 1; j >= 0; j--) {
      lengths[i][j] =
        a[i] === b[j] ? lengths[i + 1][j + 1] + 1 : Math.max(lengths[i + 1][j], lengths[i][j + 1])
    }
  const out: Diff[] = []
  for (let i = 0, j = 0; i < a.length || j < b.length;) {
    if (i < a.length && j < b.length && a[i] === b[j]) (out.push({ kind: 'same', text: b[j++] }), i++)
    else if (j === b.length || (i < a.length && lengths[i + 1][j] >= lengths[i][j + 1]))
      out.push({ kind: 'remove', text: a[i++] })
    else out.push({ kind: 'add', text: b[j++] })
  }
  return out
}
