// SPDX-License-Identifier: Apache-2.0

// Package integrations holds the instruction-loading profiles of the agent hosts, for
// the read-only check of `corvint agent doctor` (AGT-V1-020).
package integrations

import _ "embed"

// InstructionProfiles is instruction-profiles.json (corvint-instruction-profiles/0).
//
//go:embed instruction-profiles.json
var InstructionProfiles []byte
