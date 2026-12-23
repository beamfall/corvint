# Design: `swift-shared-memberships`

## Decisions

### D1: every owner counts, not a preferred one (SATS-V0-791)

A preferred owner selects too few tests: the tests of the second module also compile the file. The
graph keeps the first owner where one name is enough, such as a label, and offers all owners to
each use that decides what a change reaches.

### D2: a plugin opts in (SATS-V0-790)

The duplicate owner error finds faults in the other plugins. It stays for them, and for a path that
two plugins claim, because their ownership question is still open.

### D3: a module is not a file (SATS-V0-792)

An import adds an edge to the targets of the module it names. No edge leads from one target to
another because they share a file. A test of the first module is therefore selected for a change to
the shared file, and not for a change to another file of the second module.

### D4: what proves a membership (SATS-V0-793)

A build file without a condition is compiled in every build of its target. A platform filter or a
source setting may leave it out of one, and then the two targets may not share it. That alone would
only widen the plan. The entry stays because the plugin does not know what fills the gap, such as
another file with the same declarations.

The source settings can also stand in an `.xcconfig` file. The plugin reads each file the project
names, and takes an include as unread. A literal SwiftPM `exclude` is not a condition: the plugin
applies it, so the target does not list the file.

### D5: the entry bears where its targets are reached (SATS-V0-793)

It stays a site entry of each target. A change that reaches none of them is not affected by it, as
before this change. The entry's detail starts with a count, so it is never read as the path of a
site file, which could close it.

### D6: limits (SATS-V0-793)

32 targets for one file, and 64 named entries on one target, bound the size of a graph and of a
plan. The application checkout has at most six targets for one file. Past the target limit the
first target keeps the file, which is the rule before this change, and the entry widens the plan.

### D7: a link is followed, not only reported (SATS-V0-794)

An entry for every link would be simpler. It would also keep the whole suite for each project that
links one file. The target owns what the link leads to, since the change stands at that path. The
entry stays for a link that the plugin cannot follow to files it knows. It is plugin-wide, because a
plan for the other path reaches no target that could bear it.

### D8: a copied file is read, not compiled (SATS-V0-795)

Ownership would claim that the target compiles the file and could raise the overlap entry for it.
A path import gives the same selection and claims less.

### D9: an import may name a product (SATS-V0-796)

Two platform targets often make one framework under one product name. An edge to both is the rule
the plugin already has for an ambiguous import. An entry instead would keep the whole suite for
every project of that shape.

## Failure modes

- A condition the plugin does not know about, such as a setting on a command line, is not detected.
- A plugin that opts in and hides an unproven membership would narrow too far. The Swift plugin
  decides every shared path in one function.

## Acceptance evidence

Fixture tests run the Swift plugin through the graph and `Select`. The probes ran on an export of
the application checkout.

## Rollback

See the proposal.
