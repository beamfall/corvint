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

A link below a copied folder raises the entry of D7 and is not followed. The edge would need every
file behind it, by its real path, for a shape the application checkout does not have. The same holds
for a link below a declared SwiftPM resource. A link to files that are not Swift raises nothing in
an Xcode project, because a change to one leaves the plan unknown by itself.

### D9: an import may name a product (SATS-V0-796)

Two platform targets often make one framework under one product name. An edge to both is the rule
the plugin already has for an ambiguous import. An entry instead would keep the whole suite for
every project of that shape.

### D10: a module name is settled, open or unstated (SATS-V0-796)

The first form of the rule used the product's file name alone and was silent when a setting names
the module. The positive form collects every name the project files give and asks whether they leave
one open. Reading a name too many only adds an edge, so no configuration has to be chosen.

An import that matches nothing may be a system framework or an open target; the text does not say
which. Then the target that imports gets an edge to each open target and bears an entry. The entry
stands on that target and not on the plugin, since the edges bring every change that matters to it.

A target that nothing names is weaker evidence than an open one: Xcode falls back to the target's
name. It counts only for an import that no known target answers. Four module names are the
toolchain's, so a test that imports only `Testing` keeps a narrow plan. The list is short because
each name on it is an assumption.

### D11: C-family code is searched for names, not parsed (SATS-V0-796)

Such a file names a Swift module through a directive, a generated header, a macro or a flag. A
parser for each spelling would miss the next one. The plugin looks for the words of each known
module name in all that the target reads, so a comment adds an edge and no spelling loses one. Which
header a compiler finds depends on search paths, so every file with the base name counts, and every
header of the tree once there is an import. What cannot be read raises an entry with edges to
every Xcode target. An earlier form left out a target with a settled name and no shared file, which
lost a change to that target in silence. An import that no known target answers raises the entry in
the same way, without the edges, because the name is known and is none of theirs.

### D12: links are read where the source walk does not go (SATS-V0-794)

SwiftPM and Xcode read a `vendor` or `build` directory that the walk skips. The plugin reads the
names and links there, for the places that a target reads as a whole, and no file content.

### D13: a run-script phase counts for a target that an import reaches (SATS-V0-774)

The entry stood only for declared dependencies. A target that a test reaches by an import runs its
scripts too, so the phases are chosen after every edge is known. The search starts at the test and
depended-on targets of every project, since a test bundle may reach a target of another project.

## Failure modes

- A condition the plugin does not know about, such as a setting on a command line, is not detected.
- A plugin that opts in and hides an unproven membership would narrow too far. The Swift plugin
  decides every shared path in one function.

## Acceptance evidence

Fixture tests run the Swift plugin through the graph and `Select`. The probes ran on an export of
the application checkout.

## Rollback

See the proposal.
