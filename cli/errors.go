package cli

import (
	"errors"

	"github.com/tamnd/biorxiv-cli/biorxiv"
)

func isNotFound(err error) bool {
	return errors.Is(err, biorxiv.ErrNotFound)
}
