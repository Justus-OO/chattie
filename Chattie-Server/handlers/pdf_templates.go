package handlers

import (
	"bytes"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type pdfTemplateDocument struct {
	Title       string
	AccountID   string
	ExportedAt  string
	DocumentRef string
	Payload     interface{}
}

var pdfTemplateCache = struct {
	sync.Mutex
	templates map[string]*template.Template
}{templates: make(map[string]*template.Template)}

func renderPDFHTML(name string, document pdfTemplateDocument) (string, error) {
	if filepath.Base(name) != name || !strings.HasSuffix(name, ".html") {
		return "", fmt.Errorf("invalid PDF template name %q", name)
	}

	pdfTemplateCache.Lock()
	tmpl := pdfTemplateCache.templates[name]
	if tmpl == nil {
		root, err := findPDFTemplateRoot()
		if err != nil {
			pdfTemplateCache.Unlock()
			return "", err
		}
		tmpl, err = template.ParseFiles(
			filepath.Join(root, "partials", "layout.html"),
			filepath.Join(root, "partials", "header.html"),
			filepath.Join(root, "partials", "footer.html"),
			filepath.Join(root, name),
		)
		if err != nil {
			pdfTemplateCache.Unlock()
			return "", fmt.Errorf("parse PDF template %s: %w", name, err)
		}
		tmpl = tmpl.Option("missingkey=error")
		pdfTemplateCache.templates[name] = tmpl
	}
	pdfTemplateCache.Unlock()

	var output bytes.Buffer
	if err := tmpl.ExecuteTemplate(&output, "layout", document); err != nil {
		return "", fmt.Errorf("execute PDF template %s: %w", name, err)
	}
	return output.String(), nil
}

func findPDFTemplateRoot() (string, error) {
	for _, root := range []string{
		filepath.Join("templates", "pdf"),
		filepath.Join("..", "templates", "pdf"),
	} {
		if _, err := os.Stat(filepath.Join(root, "partials", "layout.html")); err == nil {
			return root, nil
		}
	}
	return "", fmt.Errorf("PDF templates not found from the current working directory")
}
