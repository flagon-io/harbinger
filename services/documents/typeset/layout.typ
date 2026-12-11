// The layout every document is set with: our document model (services/documents/client), read as data from
// document.json, never as markup, so no value in it is ever more than text. A change to how documents look is a new
// LayoutVersion (typeset.go).
#let doc = json("document.json")

#set document(title: doc.title)
#set text(font: "Go Noto Kurrent", size: 10pt, lang: doc.lang, region: doc.region)
#set page(paper: doc.paper, margin: (x: 20mm, top: 20mm, bottom: 24mm), footer: context {
  set text(size: 8pt, fill: luma(80))
  grid(
    columns: (1fr, auto),
    column-gutter: 12pt,
    doc.footer,
    counter(page).display("1 / 1", both: true),
  )
})
#set par(justify: false, leading: 0.6em, spacing: 0.9em)
#show heading: set text(weight: 700)
#show heading.where(level: 1): set text(size: 16pt)
#show heading.where(level: 2): set text(size: 12pt)
#show heading.where(level: 3): set text(size: 10pt)
#show heading: set block(above: 1.4em, below: 0.7em)

#for b in doc.blocks {
  if b.kind == "heading" {
    heading(level: b.level, b.text)
  } else if b.kind == "paragraph" {
    let style = b.at("style", default: "")
    if style == "strong" {
      par(strong(b.text))
    } else if style == "small" {
      par(text(size: 8pt, fill: luma(80), b.text))
    } else {
      par(b.text)
    }
  } else if b.kind == "facts" {
    block(grid(
      columns: (auto, 1fr),
      column-gutter: 12pt,
      row-gutter: 0.6em,
      ..b.facts.map(f => (strong(f.label), f.value)).flatten(),
    ))
  } else if b.kind == "table" {
    let ends = b.columns.map(c => c.at("end", default: false))
    let foot = b.at("foot", default: ())
    block(above: 1em, below: 1em, table(
      columns: b.columns.map(c => if c.at("end", default: false) { auto } else { 1fr }),
      align: (x, y) => if ends.at(x) { end + top } else { start + top },
      inset: (x: 5pt, y: 5pt),
      stroke: (x, y) => if y == 0 { (bottom: 0.75pt) } else { (bottom: 0.25pt + luma(200)) },
      table.header(..b.columns.map(c => strong(c.label))),
      ..b.rows.flatten(),
      ..if foot.len() > 0 { (table.footer(repeat: false, ..foot.flatten().map(c => strong(c))),) } else { () },
    ))
  } else if b.kind == "image" {
    block(image(b.path, alt: b.alt, width: b.width * 1mm))
  } else if b.kind == "page_break" {
    pagebreak(weak: true)
  }
}
