# PDF templates

Every PDF uses the shared `partials/layout.html`, `partials/header.html`, and
`partials/footer.html`. A report template defines a `content` block and uses
`.Payload` for its report-specific data; the layout uses the document metadata
fields `.Title`, `.AccountID`, `.ExportedAt`, and `.DocumentRef`.

To add a report:

1. Add a content template in this directory using `{{define "content"}}`.
2. Render it through `renderPDFHTML` with a `pdfTemplateDocument`.
3. Keep print styles in the shared layout unless a report needs a small,
   report-specific adjustment.

The renderer sends the resulting HTML to the configured private PDF endpoint.
Keep templates self-contained: avoid remote fonts, stylesheets, scripts, and
images.
