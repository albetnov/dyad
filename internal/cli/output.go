package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/albetnov/dyad/internal/project"
)

type projectOutput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	RootPath string `json:"root_path"`
}

func writeProject(w io.Writer, p project.Project, asJSON bool) error {
	output := projectOutput{
		ID:       p.ID.String(),
		Name:     p.Name,
		RootPath: p.RootPath,
	}

	if asJSON {
		encoder := json.NewEncoder(w)
		encoder.SetEscapeHTML(false)
		return encoder.Encode(output)
	}

	_, err := fmt.Fprintf(w, "Registered %s (%s) at %s\n", p.Name, p.ID, p.RootPath)
	return err
}
