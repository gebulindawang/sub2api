import { readFileSync } from 'node:fs'
import ts from 'typescript'
import type { Plugin } from 'vite'
import { DOCS_DEFAULT_PAGE, getApiDocs, type DocsSection } from '../src/data/apiDocs'
import { docsSeo, modelFamilies, plazaSeo, publicHomepage } from '../src/data/publicSeo'

function routerPaths(source: string): string[] {
  const file = ts.createSourceFile('records.ts', source, ts.ScriptTarget.Latest, true)
  const statement = file.statements.filter(ts.isVariableStatement)
    .flatMap(item => [...item.declarationList.declarations])
    .find(item => item.name.getText(file) === 'routes')
  if (!statement?.initializer || !ts.isArrayLiteralExpression(statement.initializer)) {
    throw new Error('Expected a literal Vue router route array')
  }
  const paths = new Set<string>()
  function collect(list: ts.ArrayLiteralExpression) {
    for (const item of list.elements) {
      if (!ts.isObjectLiteralExpression(item)) throw new Error('Expected a literal Vue route')
      for (const prop of item.properties) {
        if (!ts.isPropertyAssignment(prop)) continue
        const key = prop.name.getText(file)
        if (key === 'children' && ts.isArrayLiteralExpression(prop.initializer)) collect(prop.initializer)
        if (key !== 'path' && key !== 'alias') continue
        const values = ts.isArrayLiteralExpression(prop.initializer) ? prop.initializer.elements : [prop.initializer]
        for (const value of values) {
          if (!ts.isStringLiteral(value) || !value.text.startsWith('/')) throw new Error('Expected an absolute Vue route')
          if (!value.text.startsWith('/:pathMatch')) paths.add(value.text)
        }
      }
    }
  }
  collect(statement.initializer)
  return Array.from(paths).sort()
}

function publicSection(section: DocsSection) {
  return {
    id: section.id,
    title: section.title,
    paragraphs: [...(section.paragraphs ?? []), ...(section.note ? [section.note] : [])],
    example: section.examples?.curl ?? section.examples?.toml ?? section.examples?.shell ?? '',
    links: (section.links ?? []).flatMap(link => link.page ? [{ label: link.label, page: link.page, agent: link.agent }] : []),
  }
}

export function publicSeoManifest(recordsPath: string): Plugin {
  return {
    name: 'public-seo-manifest',
    apply: 'build',
    generateBundle() {
      const docs = getApiDocs('zh', 'https://example.invalid').map(page => ({
        id: page.id,
        title: docsSeo[page.id]?.title ?? page.title,
        heading: page.title,
        description: docsSeo[page.id]?.description ?? page.description,
        intro: page.description,
        sections: page.sections.map(publicSection),
      }))
      this.emitFile({
        type: 'asset',
        fileName: 'public-seo.json',
        source: JSON.stringify({
          generatedAt: new Date().toISOString().slice(0, 10),
          routes: routerPaths(readFileSync(recordsPath, 'utf8')),
          home: publicHomepage('{site}'),
          plaza: plazaSeo,
          families: modelFamilies.map(({ id, name, pattern, guide }) => ({ id, name, pattern: pattern.source, flags: pattern.flags, guide })),
          defaultDoc: DOCS_DEFAULT_PAGE,
          docs,
        }),
      })
    },
  }
}
