# Parity validation ownership

V1-5775 failed the ownership and confined build checks in CI run 50327670643
at 7dd8eb06a. The example README lacked a documentation owner. The new parity
package was missing from the documentation binary's qualification inputs and
from three test readers that load its Go dependencies.

The documentation declaration now names the example README. The qualification
trigger covers the parity package's Go files. The docs MCP, MCP CLI and currency
readers each gained access to that package directory. The ownership baseline and
the confinement rules remain unchanged.

The ownership audit, production owner check on all three release targets,
static read scope check and declaration compatibility check passed with Go 1.27.4.
The macOS host cannot exercise Linux Landlock. A fresh confined CI run is still
needed to validate those builds.

The documentation gate at d261b5b2b exposed a missing generator entry. The
parity guide now survives regeneration. A fixture stages the guide alongside
the sync script and checks that only the guide is declared. It failed with
an empty list before the generator fix.
