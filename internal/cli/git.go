package cli

import "github.com/albetnov/dyad/internal/app"

// gitCLI is the production Git adapter, shared with the other front-ends
// through internal/app.
type gitCLI = app.GitCLI
