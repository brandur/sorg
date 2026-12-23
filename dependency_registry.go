package main

import (
	"bufio"
	"context"
	"html/template"
	"io"
	"os"
	"regexp"
	"sync"

	"golang.org/x/xerrors"

	"github.com/brandur/modulir"
	"github.com/brandur/sorg/modules/scommon"
)

//
// TODO: Extract types/functions below this line to something better, probably
// in Modulir.
//

// DependencyRegistry maps Go template sources to other Go template sources that
// have been included in them as dependencies. It's used to know when to trigger
// a rebuild on a file change.
type DependencyRegistry struct {
	// Maps sources to their dependencies.
	sources   map[string][]string
	sourcesMu sync.RWMutex
}

func NewDependencyRegistry() *DependencyRegistry {
	return &DependencyRegistry{
		sources: make(map[string][]string),
	}
}

func (r *DependencyRegistry) getDependencies(source string) []string {
	r.sourcesMu.RLock()
	defer r.sourcesMu.RUnlock()

	return r.sources[source]
}

func (r *DependencyRegistry) parseGoTemplate(baseTmpl *template.Template,
	path string,
) (*template.Template, []string, error) {
	templateData, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, xerrors.Errorf("error reading template file %q: %w", path, err)
	}

	dependencies := []string{path}

	for _, subTemplatePath := range findGoSubTemplates(string(templateData)) {
		newBaseTmpl, subDependencies, err := r.parseGoTemplate(baseTmpl, subTemplatePath)
		if err != nil {
			return nil, nil, err
		}

		dependencies = append(dependencies, subDependencies...)
		baseTmpl = newBaseTmpl
	}

	newBaseTmpl, err := baseTmpl.New(path).Funcs(scommon.HTMLTemplateFuncMap).Parse(string(templateData))
	if err != nil {
		return nil, nil, xerrors.Errorf("error reading parsing template %q: %w", path, err)
	}

	return newBaseTmpl, dependencies, nil
}

func (r *DependencyRegistry) renderGoTemplate(ctx context.Context, c *modulir.Context,
	source, target string, locals map[string]any,
) error {
	return r.renderGoTemplateRecording(ctx, c, source, target, locals, nil)
}

// renderGoTemplateRecording is like renderGoTemplate, but has the template's
// functions record into rec (see renderRecorder), so the caller can do
// something with what was recorded, like download the images that the
// template asked for.
func (r *DependencyRegistry) renderGoTemplateRecording(ctx context.Context, c *modulir.Context,
	source, target string, locals map[string]any, rec *renderRecorder,
) error {
	file, err := os.Create(target)
	if err != nil {
		return xerrors.Errorf("error creating target file: %w", err)
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	defer writer.Flush()

	return r.renderGoTemplateWriterRecording(ctx, c, source, writer, locals, rec)
}

func (r *DependencyRegistry) renderGoTemplateWriter(ctx context.Context, c *modulir.Context,
	source string, writer io.Writer, locals map[string]any,
) error {
	return r.renderGoTemplateWriterRecording(ctx, c, source, writer, locals, nil)
}

// renderGoTemplateWriterRecording renders a template to writer. Its
// functions record into rec, or if rec is nil, into a recorder of its own,
// in which case the template can't ask for images, because nothing would
// download them.
func (r *DependencyRegistry) renderGoTemplateWriterRecording(ctx context.Context, c *modulir.Context,
	source string, writer io.Writer, locals map[string]any, rec *renderRecorder,
) error {
	recording := rec != nil
	if !recording {
		rec = &renderRecorder{}
	}

	// Functions added to the base are shared by every template parsed into
	// it, so they're available to sub-templates too.
	tmpl, dependencies, err := r.parseGoTemplate(template.New("base_empty").Funcs(rec.htmlFuncs()), source)
	if err != nil {
		return err
	}

	if err := tmpl.Execute(writer, locals); err != nil {
		return xerrors.Errorf("error executing template: %w", err)
	}

	if !recording && len(rec.images) > 0 {
		return xerrors.Errorf("template %q uses `DownloadedImage`, which is only supported in pages", source)
	}

	r.setDependencies(ctx, c, source, append(dependencies, rec.includes...))

	return nil
}

func (r *DependencyRegistry) setDependencies(_ context.Context, c *modulir.Context,
	source string, dependencies []string,
) {
	r.sourcesMu.Lock()
	r.sources[source] = dependencies
	r.sourcesMu.Unlock()

	// Make sure all dependencies are watched.
	c.ChangedAny(dependencies...)
}

var goFileTemplateRE = regexp.MustCompile(`\{\{\-? ?template "([^"]+\.tmpl.html)"`)

func findGoSubTemplates(templateData string) []string {
	subTemplateMatches := goFileTemplateRE.FindAllStringSubmatch(templateData, -1)

	subTemplateNames := make([]string, len(subTemplateMatches))
	for i, match := range subTemplateMatches {
		subTemplateNames[i] = match[1]
	}

	return subTemplateNames
}
