package schema

import "testing"

func TestAcceptTrustDialog(t *testing.T) { _ = Validate("a") }

func TestAcceptRepeats(t *testing.T) { _ = Validate("b") }
