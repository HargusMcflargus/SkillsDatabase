// templates.go
package main

import (
	"html/template"
	"net/http"
	"path/filepath"
)

type TemplateRenderer struct {
	templates map[string]*template.Template
}

func newTemplateRenderer() (*TemplateRenderer, error) {
	templates := make(map[string]*template.Template)

	// Each file in ui/pages is a "page" template that fills blocks in ui/base.html.
	// We parse base + page together into a per-page template set.
	pages, err := filepath.Glob("ui/pages/*.html")
	if err != nil {
		return nil, err
	}

	for _, page := range pages {
		name := filepath.Base(page) // e.g. "users.html"
		tmpl, err := template.New(name).ParseFiles(
			"ui/base.html",
			page,
		)
		if err != nil {
			return nil, err
		}
		templates[name] = tmpl
	}

	return &TemplateRenderer{templates: templates}, nil
}

func (tr *TemplateRenderer) render(w http.ResponseWriter, name string, data any) {
	tmpl, ok := tr.templates[name]
	if !ok {
		http.Error(w, "template not found: "+name, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "base", data); err != nil {
		http.Error(w, "render failed: "+err.Error(), http.StatusInternalServerError)
	}
}
