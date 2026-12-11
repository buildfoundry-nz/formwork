# Changelog

## Unreleased

### Added

- **TypeScript comment-aware matching and single-home declarations.** The
  `decomment-typescript` preprocessor blanks comments and quoted, template and
  regular-expression literal contents while preserving template interpolation,
  byte offsets and line endings. The `typescript/declared-once` rule holds listed
  `function`, `class`, `interface`, `type`, `enum`, `namespace`, `module`,
  `const`, `let`, and `var` declarations to one owner across `.ts`, `.tsx`,
  `.mts`, and `.cts` files. Adopting corpora should raise their `engine:` floor
  to the minor release that first ships these types.

- **Rust comment-aware matching and single-home declarations.** The
  `decomment-rust` preprocessor blanks nested block comments, line/doc comments,
  and ordinary/raw string and character literal contents while preserving byte
  offsets and line endings. The `rust/declared-once` rule holds listed `fn`,
  `struct`, `enum`, `trait`, `impl`, `type`, `const`, and `static` declarations
  to one owner across the scope, including generic impls with where clauses.
  Adopting corpora should raise their `engine:` floor to the minor release that
  first ships these types.

### Fixed

- **A panicked SQL extraction stays a failure for every other rule on that file.**
  The walk memo used `sync.Once`, which treats a panic as completion and leaves
  a nil error, so the next rule on the same unchanged file saw no candidates
  and no error. The panic is still raised for the caller that hit it, and every
  other caller receives that failure.

## 0.24.4

### Changed

- **SQL rules share extraction of a walk's unchanged Go files.** Each extractor
  mode computes a file's candidates and unreadable sites once per walk, including
  errors. Masked or otherwise changed sources are extracted independently, and
  returned slices stay isolated between callers.

- **`go/declared-once` and `dart/declared-once` replace the marked types.**
  Each takes `declarations`, a list of `{path, decl}` naming the file that
  owns a declaration and its identity, and holds that identity to one
  declaration across the scope. Nothing is read from comments. A listed
  declaration its file does not declare is a finding, so the list cannot go
  stale. `go/marked-single-home` and `dart/marked-single-home` are removed;
  list each marked declaration under the new type instead.

### Added

- **`check --shard-capacity C1,...,CN` sizes the shards.** A sharded run on
  runners of different sizes can name each shard's relative capacity, such as
  its vCPU. Ids go where load over capacity is lowest, so an 8-vCPU shard takes
  twice the measured work of a 4-vCPU one. Equal capacities give the partition
  without the flag. It needs `--shard` and `--durations` and one capacity per
  shard.

- **`sql/statement-predicate` takes an optional `prefilter`.** A Go file is
  still parsed when it contains that literal, composes strings, or calls a SQL
  template whose body contains it. Template indexing parses the files that
  spell the template's name.

### Fixed

- **Text only the SQL parser reads is not an unread site.** A composition handed
  only to pg_query's `Parse`, `ParseToJSON`, `ParsePlPgSqlToJSON`, `Scan`,
  `Fingerprint`, `FingerprintToUInt64` or `IsUtilityStmt` was an unknown call, so
  `sql/parses` and `sql/statement-predicate` reported it as SQL that could not be
  read. Its result is a tree, tokens, a hash or a classification, so the text ends
  there. `Normalize`, `NormalizeUtility`, `SplitWithParser` and `SplitWithScanner`
  return statements, so text they return is still followed to wherever it goes. The
  parser is known by import path (`github.com/pganalyze/pg_query_go`, any major
  version, and `github.com/wasilibs/go-pgquery`), so it is known under any alias,
  and another package imported under its name is not. `Parse` and `Deparse`
  preserve the composition's provenance, so a tree that returns to SQL and reaches
  a driver is still reported.

## 0.24.0

### Added

- **`go/forbidden-type-in-position`, the first `go/types` rule.** It reports a
  listed type wherever it is the type of a listed position (struct fields,
  params, results, vars, slice, array, pointer and channel elements, map keys
  and values, type arguments), resolved with `go/types`: written directly,
  through an alias declared in another package, or inferred. `[T any]` is not a
  finding. The rule runs under `go vet` with the formwork binary as the
  vettool, once per module, so the go command builds and caches the type
  information. A package that does not type-check is an engine error.
  `check-content` defers the rule, as it does every finalizer. Design:
  `docs/specs/2026-11-19-go-types-rule-family-design.md`.

### Fixed

- **`check-content` defers a `sql/locking-select-order` rule that reads
  `params.schemas`.** Such a rule judges a `.sql` file against schema files
  beside it, but it claimed a content-only verdict, so a single-content check of
  any `.sql` file holding a statement stopped with an engine error ("… has no
  tree to read them from") instead of judging the file. The rule now opts into
  content-only evaluation only when it reads no schemas; with schemas it is
  deferred as `content_only_not_supported`, and the file's other rules still
  run.

## 0.23.1

### Changed

- **A single-file check asks git its three questions at once.** Deciding
  whether one path is gitignored took three git calls in turn — whether the root
  is the top level, `core.ignorecase`, and the index entries at the path. They
  do not depend on one another, so they now run concurrently, and the index is
  listed case-insensitively and folded afterwards as before. On a downstream Go
  file a resident `check-content` answer fell from 163-195 ms to 113-132 ms at a
  load average of 44. The answer is unchanged.

## 0.23.0

### Added

- **A resident `check-content` server.** `formwork serve --socket <path>` keeps one
  compiled corpus for a root and answers each Unix-socket connection as one
  `check-content --batch` run, reloading on `.formwork` changes as `serve --mcp`
  does. `check-content --server <dir>` asks it and prints exactly what local
  evaluation prints; when none answers it evaluates locally and starts one for
  the next call. A per-edit hook stops paying for loading and compiling the
  corpus on every call.

## 0.22.1

### Fixed

- **`check-content` evaluates rules that declare `scope.min_files`.** It deferred
  every one of them as `scope_min_files`, although the floor is checked outside
  the rule's evaluation and one file's content cannot move it. On four downstream
  files (a Go route, a Go tool, two Dart files) the rules evaluated went from 277
  to 309, 50 to 55, 158 to 173 and 124 to 140; 295 files sampled from that tree
  gave no finding. The per-file verdict is the one `check` gives. `check` still
  reports the floor, and `scope_min_files` is no longer a `not_evaluated` reason.

## 0.22.0

### Added

- **`formwork serve --mcp` exposes `check_file` over stdio.** The official MCP Go
  SDK validates the typed input and carries the same structured report as
  `check-content`, with supplied unsaved content or the confined on-disk file.
  Filesystem events invalidate the resident compiled corpus, watcher failures
  force strict reloads, and a short text summary avoids serializing the full
  report twice. On a downstream corpus, 50 warm calls measured 186 ms p50 and
  210 ms p95.

## 0.21.1

### Performance

- **`check-content` and `rules-for` ask git about the paths they were given, not the
  whole tree.** Both resolved `scan.gitignore` by listing every ignored path in the
  working tree (`ls-files --others --ignored --directory`), about 7 s on an 83,000-file
  checkout, to answer for one file. They now ask `check-ignore` and the index about the
  queried paths and the directories above them, and reproduce the listing's own
  decisions there: the `--directory` collapse, tracked files under an ignored
  directory, nested `.gitignore` files, negations, symlinks, nested repositories and
  gitlinks. The prune set holds exactly the records the whole listing held for those
  paths. A nested repository that is not ignored, a `dir/*`-style pattern that matches
  only the slash spelling of an untracked directory, and a root below the top level
  still take the whole listing. A one-file `check-content` on a downstream repository went from
  6.7 s to 0.4 s with an identical report. `check` and `lint` walk the whole tree and
  keep the whole listing.

## 0.21.0

### Added

- **`sql/locking-select-order` reads relation keys from schema files.** `params.schemas`
  names SQL schemas in the repository, and their `PRIMARY KEY`, `UNIQUE` constraints and
  unique indexes give each relation its own keys, composite, partial and expression ones
  included. A locked relation is safe when the statement pins every column of a key, or
  when every column of a key is pinned or ordered on. Pins come from `col = $1`, `col IS
  NULL`, and inner-join equalities to a relation already pinned to one row. A partial
  index counts only when the statement repeats its predicate. `unique_key_columns` still
  applies alongside. A missing or unparseable schema is exit 2.

## 0.20.0

### Added

- **`check --shard-pin LANE=K` runs every rule a lane selects on one shard.** A CI matrix
  can now install a toolchain (a language SDK, a resolved package workspace) in one shard
  job instead of all N: the pinned ids are placed on shard K first and count toward its
  load, then the rest are balanced around them, heaviest first, as before. The partition
  is a pure function of (rules, `--durations`, N, pins), so every shard job passes the same
  pins, and the N shards still cover the selection exactly once. The flag repeats, one pin
  per lane. A pin without `--shard`, a K past N, an unknown or repeated lane, a lane that
  selects none of the selected rules, and an id two pins place on different shards are
  exit 2. The JSON report is unchanged.

## 0.19.2

### Fixed

- **A method call reaches its receiver type's method, not every method of its name.**
  The unread-composition census followed text into a method by the method's name alone,
  so every method of one name across the tree shared one node. Two same-named methods of
  different arity on unrelated types, in unrelated packages, poisoned each other's
  parameters, and generator text that only lands in a file was reported as SQL that
  could not be read. A method's node is now its receiver type's (directory, type,
  name). A call whose receiver is declared with, or is a literal of, a package-level type
  that declares the method reaches that method only; any other call (an interface, a
  promoted method, a receiver the walk cannot type) reaches every method of its name
  whose parameters can take its arguments. Text that reaches a driver through any of
  them is still reported.

## 0.19.1

### Fixed

- **A capitalised clause word joined to the next word by a hyphen is not SQL.** The
  unread-composition census read `fmt.Sprintf("SET-%d-%s", …)`, a product code, as a
  `SET` clause and reported it as SQL it could not read. SQL separates a clause keyword
  from what follows with whitespace or a parenthesis, so `SET-…`, `FOR-…` and the like
  are now prose; `--` after a keyword still reads as a comment.

## 0.19.0

### Added

- **Whole-tree `check --format json` reports CPU cost beside wall time.** `cpu_durations`
  carries each rule's user+system CPU in milliseconds, with the same keys as `durations`;
  `cpu_total` carries process CPU across the engine run, including waited-for children.
  Wall `durations` remains the `--durations` scheduling hint. The CPU fields are
  observability only and are omitted on unsupported platforms and in `--staged`/`--range`
  reports. **Strict JSON readers must declare both new keys before upgrading.**

## 0.18.0

### Added

- **`check --shard K/N` runs one of N disjoint shards of the selected rules.** A CI matrix
  of N jobs can now split one whole-corpus sweep over N machines instead of contending
  for one machine's cores. The partition is a pure function of the selected rules, the
  `--durations` report and N, balanced heaviest first, so every rule id lands in exactly
  one shard. A sharded report names its shard and rule ids in `scan.shard` so a merge can
  prove each rule ran once. A malformed spec or an empty shard is exit 2.

## 0.17.13

### Changed

- **Built with Go 1.27.3.** The toolchain moves from 1.26.4. `make test`, `make vet`, `make fmt`
  and the parser's concurrency test under `-race` pass on it.

### Fixed

- **A tool's ignored output can no longer shadow a command fixture's next run.** Dart's
  implicit `pub get` inside a fixture wrote an ignored package config there, a file inside
  the fixture and not a path in this repository, which then shadowed the workspace's
  resolver on every later run. An isolated arm is now copied without the files git
  ignores. An arm judged in place loses the ignored files under `.dart_tool` before its
  command runs. A tracked or not-yet-committed file stays.

## 0.17.12

### Fixed

- **A regexp2 match that times out gets a second attempt before the run fails.** The 1 s
  limit is a wall clock, so a stalled goroutine or a late clock tick could put a match of
  a few milliseconds past it, and that one error discarded every rule's verdict. A timed
  out match now runs once more with a 10 s limit (20 s hard bound). A pattern that runs
  out of that too still fails closed with exit 2, after about 11 s instead of 1 s.

## 0.17.11

### Fixed

- **`check-content --batch` asks git for the ignored files once.** It listed them once per
  input, so a batch's cost grew with its size: about 12 s per file on an 80,000-file
  worktree. A run now resolves the snapshot once and every input reads it.

## 0.17.10

### Fixed

- **A SQL rule with a `not_declaring` home keeps the file's imports.** The home's mask
  took them too, so another package's constant in the file's other statements read as
  unread and the rule failed a statement it could read. A pattern rule still has them
  masked.

## 0.17.9

### Changed

- **A helper that only returns its text is judged at each call.** A function whose
  parameters reach nothing but its own return is summarised, so text given to it at one
  call no longer comes back at every other. Methods, and functions with a builder, writer
  or unnamed parameter, are not summarised.
- **A selector whose receiver spells its struct uses that struct's own field.** The
  spelling can come from a parameter, a variable, a literal, a same-package function's
  result or a range over a spelled collection. Any other selector still reaches every
  field of its name in reach.
- **The inert flow reads more of Go exactly.** A recursive local closure, a `*os.File`
  parameter, `pkg.Name` as no field read, a type in a parameter list as no value, and a
  file outside any module reaching only what it can import. More pure standard-library
  calls are known.

### Fixed

- **Text written by index into a slice or map parameter is now bad.** It read as ending
  there, though the caller's slice holds it. A tree can gain sites from this.

## 0.17.8

### Changed

- **The inert flow follows unexported package variables.** Only their package can touch
  them, and every read is visible. An exported variable stays a site.
- **An exported field's node belongs to its declaring package.** A selector reaches the
  fields of its name in its own package or anything that package imports, so text in a
  field no longer inherits what an unrelated package does with a field of that name.
- **The inert flow follows three more shapes exactly.** A local closure only ever called,
  a positional row of a struct the file spells, and an `io.Writer` parameter, which holds
  what its callers hand it. Go's types also end text at anything but `+`, at `!`, `-`,
  `+x` and `^x`, and at a field read from a value. More pure standard-library calls are known.

### Fixed

- **Four ways text read as inert when it could still reach a driver.** Each is now
  followed or reported: text written to a struct field no module code read badly (a type
  outside the tree, a generated message, another package's exported variable, a field
  nothing in reach declares); text inside a call inside a consumed expression; a closed
  helper's arguments; and a map key built from a composition. A tree can gain sites from these.

## 0.17.7

### Changed

- **The inert flow follows more text to where it lands.** Map-literal values and comma-ok
  map reads, a stream's or opened file's own write methods, `filepath.Join`,
  `go/parser` calls. An unexported field now shares a node only within its package.

## 0.17.6

### Added

- **Text that only lands in a file is not an unread site.** A greatest fixpoint over
  the module follows a composition through returns, locals, parameters, builders,
  slices, struct fields and methods. It is inert when every path ends in a comparison,
  a message, a file or a standard stream. A driver name, an unknown call, an `io.Writer`,
  a closure, a package variable, a function used as a value, and a function nothing
  calls all keep it a site. Program files are judged without their tests.
- **A composition consumed where it is built is not an unread site.** Text compared
  with `==`, compiled as a regexp, passed to a `strings` predicate, or reported in an
  error, log line or test message ends there, so no driver can run it. A local counts
  when its one write is the composition and every read is such a use. Any other use
  keeps it a site.
- **`::name::` is not a cast.** A CI runner command such as `::add-mask::` no longer
  makes a composition read as SQL.

## 0.17.5

### Added

- **An EXPLAIN wrapper is not an unread composition.** `"EXPLAIN (…) " + q` adds no
  statement of its own, and `q` is judged where it is built. Only EXPLAIN and its
  options around one whole hole qualifies; anything more stays unread.

## 0.17.4

### Added

- **SQL rules read the String of a parsed uuid.** A local whose one write is
  `uuid.Parse` or `uuid.MustParse` from `github.com/google/uuid` renders as hex and
  dashes, so it cannot carry statement text. A statement spelling one as a literal
  reads the way a statement holding an integer does.

- **SQL rules read a helper whose every return is a constant.** A package-level
  function with one string result, returning only constants, can produce nothing
  else, so a composition calling it reads once per value. Worlds are linear, never
  multiplied: all-first, all-last, and each other value on its own. A helper that
  returns another closed helper's result has that helper's values.

## 0.17.3

### Added

- **SQL rules read an unexported package variable nothing writes.** A `var` set
  once from constants or a constant SQL template call, and never assigned, ranged
  into or addressed in its package, reads as its initialiser. Everything else stays
  a composition the rule cannot read.

### Removed

- **`sql/statement-predicate` no longer takes `unread`.** It let a rule stop failing
  on SQL it cannot read, which is an exemption. Added in 0.17.1 and used by no
  released corpus. A rule naming it is now refused: cure the composition instead.
- **`sql/statement-predicate` no longer takes `seam_constants`.** It told the parser
  to skip text it could read, which is an exemption. Added in 0.17.2 and used by no
  released corpus. A rule naming it is now refused: write the rule's patterns to
  judge what the statement says.

## 0.17.2

### Added

- **`sql/statement-predicate` takes `seam_constants`.** A rule names the package
  directories meant to mint the text it bans. Their exported constants and SQL
  templates read as an opaque hole, the statement around them is still judged, and the same text
  anywhere else still fires.

## 0.17.1

### Added

- **`sql/statement-predicate` takes `unread: census`.** A rule naming it lists SQL
  it cannot read in `formwork lint` instead of failing on it, and still judges
  every statement it can read. The default stays `unread: fail`.

## 0.17.0

### Changed (breaking)

- **`formwork test` now fails a pass fixture that could never have failed its
  rule.** `PASS-FIXTURE-VACUOUS` (the rule reaches no file of the fixture and
  would have judged nothing in it) and `PASS-FIXTURE-BLIND` (a
  `go/call-confined-to-func-name` or `go/guard-precedes-call` fixture holding no
  occurrence of the anchored symbol/sink) fail the arm and the rule, exit 1, by
  default. A corpus with such fixtures that passed before fails now; fix the
  fixture so it exercises the rule (#49).

### Changed

- **`sql/parses` and `sql/statement-predicate` read an integer hole.** A `%d`
  verb, `strconv.Itoa`, `strconv.FormatInt` and `strconv.FormatUint` read as a
  number, because an integer cannot carry statement text. A composition with no
  other non-constant operand is now judged rather than reported as unread. A
  hole that could carry text (`%s`, `%v`, `strconv.Quote`) stays unread. The
  locking types' reassembly keeps its placeholder.
- **`sql/parses` and `sql/statement-predicate` read a constant local and a
  constant `strings.Join`.** A local declared with a value and never written
  again reads as that value, and so does `strings.Join` over a `[]string` literal,
  or a local holding one that nothing else uses. Any other write, `&x`, a range
  target or a non-constant element stays unread. The locking types' reassembly
  keeps its own fold.
- **A keyword followed by a colon is a label, not SQL.** `"FROM: " + name` is no
  longer reported as SQL the rule could not read.

### Added

- `formwork test` reports each pass arm's `vacuity` (`judged`, `vacuous`,
  `blind`, `not-judged`) in `--format json`, and an OK rule with `not-judged`
  pass arms (`command`, `git-diff`, any non-fast rule) says so in the human
  output instead of staying silent. The verdicts live in the new
  `internal/vacuity`, which the vacuity census now calls for
  `PASS-FIXTURE-VACUOUS` (#49).
- `formwork test --rule` takes several rules in one call, repeated
  (`--rule a --rule b`) or comma-separated (`--rule a,b`), so one corpus load
  serves the whole selection. Any unknown id is exit 2 with nothing run (#49).
- `formwork test --format json` writes a versioned (`version: 1`) per-rule,
  per-arm result document; the human output is rendered from the same
  structured results and changes only by the `not-judged` note above (#49).

### Fixed

- **Globs follow the `doublestar` fix for a doublestar inside a brace.** A
  pattern like `x{**/a,b}` now treats the `**` as mid-pattern, so it matches like
  `x*/a` and `xb`. `doublestar` is now 4.10.4, and `pg_query_go` is 6.2.5.
- **The darwin verify and release builds run on `macos-15`,** because GitHub
  retired the `macos-14` runner images.

## 0.16.0

### Added

- **`formwork check-content --batch`: one corpus load for an NDJSON file set.**
  Each stdin line is a strict `{path, content}` object and each output line is
  the existing schema-1 result for that record, in input order. Reachability,
  generated state, findings, content hashes, and replay handles are independent
  per record; finalizers and cross-file rules stay deferred. Empty or malformed
  input fails closed, and the aggregate exit is 1 when any record has an
  error-severity finding. `--path` and `--batch` are mutually exclusive.
- **`formwork check-content --path P`: stateless single-content evaluation.** The
  command reads complete file bytes from stdin and runs only proven file-local
  rules through the existing engine. Its versioned JSON report carries corpus
  and content hashes, evaluated rule ids, applicable deferred reasons and
  out-of-scope counts, bounded findings with cures and explain handles, and a deterministic
  replay fingerprint. Zero eligible rules is distinct from eligible rules
  passing; ignored and nonregular paths are `not_scanned`. Whole-tree,
  finalizing, external-tool, census/credential, and tree-reading rules are
  deferred, and SQL analyzers opt in only for `.sql` paths. Full `check` is
  unchanged.
- **`FORMWORK_FILES`: a changeset run tells a detector which files changed.**
  Under `--staged` and `--range`, a command or census detector runs with
  `FORMWORK_FILES` naming a listing of the changed files its rule's scope
  admits. A detector that judges each file on its own can read that and parse
  nothing else. A whole-tree run sets nothing, so the detector judges the root
  as before. On a 4,300-rule corpus, nine Go census detectors re-parsed about
  22,700 Go files on every Go commit, roughly 170 CPU-seconds, to judge the
  handful of files the commit changed.
- **`dart/marked-single-home`: the Dart form of `go/marked-single-home`.** A
  top-level declaration whose comment run carries `params.marker` is the one
  declaration of its identity in scope; any second declaration of it is a
  finding naming the home. Declarations are column-0 lines outside strings and
  block comments, so members never count, and a library-private name is keyed
  on its file. On a 4,300-rule corpus, 48 Dart `pattern-count` rules each
  pinned one such name to `n: 1`, and each one's mutation proof planted a
  second declaration.

## 0.15.1

### Fixed

- **A release names its repository.** v0.14.3 and v0.15.0 were tagged but
  never published: the release runner fetched through a git mirror, whose URL
  rewrite (`url.<mirror>.insteadOf`) is what `git remote get-url` reports, and
  GoReleaser read the repository from that URL — owner `github.com` — so every
  GitHub API call 404'd. `.goreleaser.yaml` now names
  `buildfoundry-nz/formwork`. 0.15.1 is 0.15.0 (and so 0.14.3) published.

## 0.15.0

### Added

- **`tests:` and `scope.subject: production`.** A repository declares its test
  code once in `formwork.yaml` (`tests:`, path globs). A rule whose subject only
  production code can have says `scope.subject: production` and reads no file
  `tests:` names; every other rule reads tests. This replaces a per-rule
  `scope.exclude` of test globs, which could not be told from an exclude that
  forgives a violation. The escape-hatch census counts the test files each
  production subject leaves out, `formwork lint` refuses one that leaves out
  none, and a production subject with no `tests:` definition is refused at
  load.

### Changed

- **The walk reads the repository's `.formwork`, except its fixtures.** The
  root `.formwork` was pruned whole, so no rule could read `formwork.yaml`,
  the rule YAML or the mutation specs, and every check over the corpus itself
  had to shell out (`type: command`). Only the root's `.formwork/fixtures` is
  pruned now — each fixture is its own rule's proof, judged by `formwork
  test`. The rest is scanned, and reached only by an include glob rooted at
  `.formwork/`: `**` does not descend into it, so a rule written for
  application code never reads the definitions that spell its own token. A
  root `.formwork` symlink (a shared rule set) is still skipped, and now
  recorded as a link the walk declined to follow. A `scan.ignore` glob hiding
  tracked rule YAML is reported like any other hidden tracked path.
- **The SQL rules read SQL template functions.** A repository keeps a
  predicate in one place as a function of the aliases and placeholders it is
  spliced with — `VisibleWhere("p")`, `OverdueSQL("$1")` — and both its body
  and every query calling it were compositions no rule could read. A
  *template* — a package-level function whose parameters and result are all
  `string` and whose body is one `return` — is now read: a call with constant
  arguments reads as the instance it builds, at the call, and the definition
  is judged once per distinct argument set the walk calls it with. Its body is
  then not unread SQL. A template some call feeds a non-constant, or that
  nothing calls, stays unread at the definition, and the non-constant call is
  unread where it stands.
- **`sql/parses` and `sql/statement-predicate` fail closed.** A Go composition
  carrying SQL that the extractor cannot read — an operand that is a variable,
  a call or a field — is a finding, `SQL could not be read (…), so this rule
  cannot judge it`, where it was a census line and a pass. For
  `sql/statement-predicate` it is a finding whatever the `table` pattern says,
  since the unread operand may be the table. The escape-hatch census no longer
  lists these two types. **Migration:** compose such statements from Go
  constants and bind what varies as a parameter; `formwork lint` on the
  previous release lists every site.
- **The SQL rules read Go string constants.** A query composed from a named
  constant — `"SELECT " + cols + " FROM t"`, `scanvault.Cols + " WHERE …"`,
  `fmt.Sprintf("… %s …", cte)` — was a composition no SQL rule could read,
  so it was judged as fragments or not at all. Both extractors now read a Go
  constant expression of string type whole: literals, constants declared in
  the file, elsewhere in its package, or in an imported package of the module
  (located by `go.mod`, its module path and its directory `replace`s), `+`,
  conversions to a string type, and `fmt.Sprint*` calls of constants with
  plain `%s`/`%v` verbs. A name declared more than once in a package is not
  read. On one corpus this took the census from 1,909 unreadable SQL
  compositions to 1,025, and its SQL rules found 22 violations the fragments
  had hidden. A rule now reads a sibling file on a `--staged`/`--range` run
  even when only the composing file changed.
- **The escape-hatch census lists only SQL it could not read.** For
  `sql/parses` and `sql/statement-predicate` it listed every `+` chain and
  `fmt.Sprint*` call it could not fold as "SQL … could not be read", whatever
  the string held. One corpus's SQL rules were each told this about 22,693
  lines, 2,040 of which carried SQL; the rest were log messages, paths,
  regular expressions and e-mail text. A composition is now listed when its
  text carries a statement, a clause or a SQL-only token (a cast, a positional
  parameter, `IS NULL`); `internal/rules/sqlparse/sqlbearing.go` states the
  test and what it misses. A composition nested in another is listed once, as
  the whole.
- **The `generic` pack carries no generated, vendored, build or test
  excludes.** Its rules read every file the adopting repository does not
  declare as generated (`generated:`), test code for a production subject
  (`tests:`), or ignored (`scan.ignore`, `scan.gitignore`). The per-rule
  globs that stood in for those facts are gone, with the paths one adopter
  had pinned into a portable pack (`gcs/`, `blobstore/`, `internal/vendorjson/`,
  `internal/lockdowntests/`, `tools/formwork/`). Three pack rules state
  `scope.subject: production`, so an adopter loading `library: [generic]`
  declares `tests:`; without it the load names what is missing. The one
  exclude left is typed: markdown under `.husky/` is documentation, not a
  hook script.

## 0.14.3

### Fixed

- **A pruned tree runs beside a rule with homes.** A synthetic or scratch tree
  that carries one rule beside only the files its own proof needs holds none
  of the repository's not_declaring homes or credential holders. `formwork
  check` reported each as a holder count of zero, so a synthetic test could
  not run any rule that names a home outside its scratch tree. A count of zero
  is now `formwork lint`'s: lint reports a not_declaring marker no file
  declares (as before) and, new, a require_absent credential no in-scope line
  holds. A count above zero that differs from the declaration is still a
  `formwork check` finding.

### Performance

- **A credential's holder count skips files that cannot hold it.** 0.14
  counts every credential over every in-scope file, ahead of any prefilter,
  and the line scan was about a third of a credential rule's CPU. Each
  credential now carries the literal gate `autoPrefilter` already derives for
  a pattern: a file holding none of the credential's guaranteed literals holds
  none of its lines, so it is skipped without changing the count. On
  a downstream repository's 243 home-carrying rules over the whole tree, CPU went from 128 s
  to 82 s.

## 0.14.2

### Fixed

- **A pruned corpus loads beside a `generated:` definition.** 0.14.0 refused
  to load a `formwork.yaml` whose `generated:` `proven_by` named a rule absent
  from the loaded corpus. Tools that load one rule and its fixtures beside the
  repository's `formwork.yaml` (a mutation-proof scratch tree, a benchmark
  harness, a synthetic test) therefore could not evaluate anything. The check
  now lives in `formwork lint`'s `generated-definition`, which reads the whole
  corpus: a proven_by that names no rule is a lint failure, not a load error.

## 0.14.1

### Added

- **`go/marked-single-home`: a home is declared at the declaration.** A
  top-level func, method, type, const or var whose doc comment carries
  `params.marker` is the one declaration of its identity in scope: a second
  declaration of the same kind and name (and receiver type, for a method),
  marked or not, is a finding that names the home. A marker that documents no
  top-level declaration is a finding too. It is the abstract form of the
  `pattern-count` rule-per-name family (`'^func offerFor\('`, `n: 1`): on a
  4,300-rule corpus, 67 of the 125 Go rules in that family have mutation proofs that plant exactly the
  second declaration this one rule catches.

## 0.14.0

### Changed (breaking)

- **A credential sanctions the declaration it opens, never the file.** A
  forbidden-pattern `require_absent`/`none_of` credential used to excuse the
  whole file that held it, so a second violation anywhere else in an owner's
  file was invisible. The engine now masks only the declaration the credential
  line opens (`internal/declspan`): in Go, the statement its first token begins
  (a func or method through its body, a const/var/type spec through its value;
  a `package` clause is the whole file), in Dart and proto the declaration
  through its first top-level block or semicolon, in non-code files the
  document. A credential on a comment line sanctions only that line. A file
  that holds a home also owns its import directives (Go `import`; Dart
  `import`/`export`/`part`/`library`), which serve every declaration in it and
  cannot sit inside one. Holders are counted as before. Migration: an owner file that also uses the pattern
  outside the owner declaration now fires there; move that use into the owner,
  or give it its own credential and raise `holders`.
- **`scope.not_declaring` entries are `{marker, holders}` and name a home
  declaration.** A bare-string entry is refused at load. Each place a marker
  occurs opens a home, the declaration that begins on that line (the same
  extents a credential uses); the engine masks it and judges the rest of the
  file, where it used to skip the whole file. `holders` pins the number of
  places in scope that declare the marker, judged on the live tree, and a rule
  declaring the key is a whole-tree invariant, so it runs over the tracked tree
  under `--staged`/`--range`. The census reports declarations removed rather
  than files.

### Added

- **One definition of generated output.** `formwork.yaml` `generated:` lists
  `{marker, proven_by}` entries. A file whose leading comment block carries a
  declared marker is outside every rule that does not declare
  `scope.generated: true`, replacing per-rule lists of generator output globs.
  `proven_by` is required and must name corpus rules: the freshness gates that
  prove a file carrying the header reproduces from its generator. `formwork
  lint`'s `generated-definition` check fails a proving rule no CI lane selects
  and a marker no scanned file carries, and the escape-hatch census counts each
  marker's files.
- `scan.File.Raw()` returns the source a preprocessor variant was computed
  from.

## 0.13.2

### Changed

- **A `.formwork/` change runs only what it can affect.** Under `--staged`
  and `--range`, any path under `.formwork/` used to run every
  changeset-gated rule. Now `formwork.yaml` still runs every rule, and an
  edited rule file runs the rules it declares. Fixtures, mutation specs and
  the durations hint run nothing extra, because `check` loads only
  `formwork.yaml` and `rules/*.yaml` and its walk never enters the
  directory. For the same reason, a path under a root `.formwork/` no longer
  reaches a scope-bound invariant whose globs happen to match it. A census
  detector reads the root itself, so an admitted path still runs it. Each rule
  now records its source file (`Rule.File`). On a 4,300-rule corpus a range
  touching one mutation spec took 494 s, against 33 s for one touching a
  docs file.

## 0.13.1

### Changed

- **forbidden-pattern skips files that cannot match.** A forbidden-pattern
  rule with no declared `prefilter` now derives one from its RE2 pattern:
  literals at least one of which every match contains, taken from the
  pattern's guaranteed runs. A file whose content holds none of them is not
  scanned line by line. The gate tests the same preprocessed variant the
  lines come from, so no verdict changes. It declines whenever it cannot
  prove that: regexp2, case-folded literals, an alternation branch with no
  guaranteed run, literals under 3 bytes, more than 8 branches, or U+FFFD
  (Go's regexp matches invalid UTF-8 as U+FFFD, and a byte search would miss
  it). On a 4,300-rule corpus a whole-tree `check --skip-escapes` went from
  273 s to 153 s wall and 1,365 to 996 CPU-seconds, with identical findings,
  and its fixture suite passed unchanged (13,894 fixtures).

## 0.13.0

### Removed (breaking)

- **No finding can be exempted.** The `except:` block is gone from the rule
  schema, so a rule declaring `except.paths` or `except.marker` is refused at
  load (exit 2, `field except not found`) instead of running with the excusal
  ignored. A `formwork:allow` comment is now ordinary text: the finding on its
  line fails the run like any other. Gone with them: `internal/marker`,
  `finding.Suppressed`/`SuppressedBy`, `finding.Unsuppressed` and
  `corpus.Unsuppressed`; the `suppressed` array and `summary.suppressed` in
  `-format json`, the `::notice` suppressed lines in `-format github` and the
  `N suppressed` summary tail; `exemption-hygiene`'s reasonless-marker arm; the
  census's `marker enabled`, `suppressed` and `except.paths` lines; `explain`'s
  `except_paths` and `marker` fields; and the vacuity census's DEAD-EXCEPT-GLOB
  and INERT-EXCEPT arms with their `# except-declaration:` vocabulary.
  `config.New` and `corpus.New` drop their except-paths argument.
  Migration: cure each excused file, or narrow `scope.include` to what the rule
  is about.
- **`sql/locking-select-order` names a recomposition, not a marker, as its cure** for
  the disclosed #42 and #337 worlds: compose the ORDER BY where this pass can
  read it on every path.

### Fixed

- **The escape-hatch census reports `scope.not_declaring`.** It printed nothing
  for the one scope subtraction keyed on file content, although its own
  documentation said it was reported with live match counts. Each marker now
  prints how many in-scope files it removed and how many of those the rule
  would have fired on. `explain` shows the markers too.
- **A dead `scope.not_declaring` marker beside a live sibling is reported.**
  `exemption-hygiene` asked whether any of a rule's markers matched a file,
  so one declared marker made every sibling read as live.

## 0.12.2

### Fixed

- **The engine's git calls no longer wait on core.fsmonitor.** git consults
  fsmonitor on every index read and waits for its answer, so a wedged
  fsmonitor daemon stalled `formwork check --staged` indefinitely. On one
  adopter machine that check held a machine-wide pre-commit lock for ten
  minutes and stopped every commit behind it. Both of internal/vcs's exec sites
  now run git with `-c core.fsmonitor=false`. fsmonitor only changes how git
  finds changed paths, not what it answers, so every answer is unchanged.
  The ignored-path listing was also faster without it: 8 s against 11 to 16 s
  on a 66,000-file worktree under load.

## 0.12.1

### Changed

- **Scope matching skips re-validating stored globs.** `Rule.Applies` runs for
  every (file, rule) pair the engine considers, and almost every pair is a
  miss. `doublestar.Match` re-validates the whole pattern on each miss, which
  was about a third of `check`'s in-process CPU on a 4,300-rule corpus.
  `scope.include` and `scope.exclude` are validated once by `config.New` and
  cannot be reassigned outside the package, so they now match unvalidated;
  `except.paths`, an exported field, keeps the validating matcher.
  `BenchmarkRuleAppliesMostlyMisses`: about 2.15 µs to 1.43 µs. Verdicts are
  unchanged.

## 0.12.0

### Changed (breaking)

- **A changeset run skips the whole-tree rules its change cannot reach.**
  Under `--staged`/`--range`, every whole-tree invariant evaluated over the
  tracked tree and every forbidden-pattern `census` ran its whole-root
  detector, whatever the change touched: a one-file commit on a 4,300-rule
  corpus ran 1,413 invariants and nine whole-root detectors. A rule whose
  checker declares that its inputs are its scope (`rules.ScopeBound` for an
  invariant, `rules.SubjectScoped` for a census) now runs only when the
  any-status changeset reaches a path its scope admits or a path under
  `.formwork/`. Otherwise it is named in `rules_not_run` on the new
  `changeset` channel, and is neither rendered as `OK` nor counted as passed.
  `invariant_rules` counts only the invariants that ran. `baseline` does not
  declare it and always runs. The whole-tree `check` is unchanged.

  Breaking for a hook that relied on a changeset run to report a whole-tree
  violation the change did not touch: that run now passes, and only the
  whole-tree run reports it. A census whose scope does not name every file its
  detector reads is now judged only when a changeset reaches that scope; widen
  the scope to the detector's subject.

## 0.11.0

### Removed (breaking)

- **`except.allowlist` is gone.** A file of paths whose findings a rule
  forgives carries a violation instead of curing it, so the engine no longer
  offers one. A rule declaring `except: {allowlist: …}` is now refused at load
  (exit 2, `field allowlist not found`) rather than run with the list ignored.
  The exemption channels left are inline `formwork:allow` markers and
  `except.paths`. Gone with it: the `allowlist:<file>:<line>` suppression
  attribution, `exemption-hygiene`'s stale/absent allowlist-entry arm, the
  escape-hatch census's allowlist line, `explain`'s `allowlist` field and
  `rules-for`'s `suppressed_by`. A finalizer finding is now unexemptable, as
  the census line for a marker-enabled finalizer rule says. Migration: cure
  each listed path, or move a genuinely out-of-scope path to `except.paths`.
- **The rule-corpus censuses read no known-debt list.**
  `formwork-subject-census` and `formwork-universal-cure-census` no longer open
  `.formwork/allowlists/*.txt`. Every flagged arm is a finding, as
  `formwork-anchor-census` already had it. `census.ReadDebtList` and
  `Finding.Key` are removed, and `census.Reconcile` takes no debt map.
- **`generic`'s `concurrent-tests-use-sync-primitives` has no opt-out
  comment.** `// audit-16-#5-concurrent-allowlist: <reason>` no longer
  satisfies the rule. A `*Concurrent*` test must coordinate real concurrency.

## 0.10.2

### Added

- `internal/rules/pairconsistency.SameFuncUnits(path, content)` exports the
  engine's own same-func unit geometry (name, byte span, first line) for Go,
  Dart and proto, so an instrument that reasons about which unit holds a match
  reads the engine's units instead of re-deriving them.

### Fixed

- **`pair-consistency` `where: same-func` treats an annotated Dart class as a
  container.** An annotation with arguments on the line before a class —
  `@Riverpod(keepAlive: true)` — joined the accumulated header, and the
  container test did not allow `(…)` in a leading annotation, so the class read
  as ONE function unit: every method in it shared one obligation, and a
  companion in one method answered for a sibling's trigger. Leading annotations
  are now stripped before the container and header tests, which also stops an
  annotated function (`@Deprecated('x') void f()`) being named after its
  annotation.

## 0.10.1

### Fixed

- **`pair-consistency` `where: same-func` sees Dart functions with named
  parameters.** A multi-line signature whose parameter list opens a named
  block — `String id, {` … `}) async {` — and the one-line
  `void f({int a = 1}) {` were never units: the walker took the
  named-parameter `{` for a body opener and set the real body's open depth
  before counting the `}` that closes the named block on the same line, so
  the unit closed where it opened. Every same-func rule was blind to every
  such function's body, and stayed green with its companion deleted. Only a
  `{` at parenthesis depth 0 now opens a body, braces inside a parameter list
  keep the signature accumulating, and a unit's open depth is the depth at
  its opener.

## 0.10.0

### Changed (breaking)

- **Every `-format json` answer is one object.** `list rules`, `list lanes`,
  `list types`, `list preprocessors` and `rules-for` used to print a bare
  top-level array, a shape a consumer can only decode by framing it in code.
  Each now answers an object whose one member is the list: `rules`, `lanes`,
  `types`, `preprocessors`, and `paths` (one entry per asked path, in the
  order asked). The entries are unchanged. The JSON writer refuses any other
  top-level value, so no answer can regress to an array. Migration: read the
  member instead of the document.

## 0.9.1

### Added

- `forbidden-pattern` takes `params.census`: the command runner (`cmd`,
  `when`, `expect`, `output`) whose verdict is the finding, while the rule
  type stays `forbidden-pattern` and the rule stays fast, so
  `check --skip-escapes` runs the detector. Set exactly one of `pattern`,
  `all_of`, or `census`. A `cost` key inside `census` is refused. `{{root}}`,
  `{{repo}}`, and fixture isolation apply as they do for `command`.

## 0.9.0

### Changed (breaking)

- **An excusal is a credential or evidence, never a bare string.** A
  `forbidden-pattern` `require_absent` entry (and, in `all_of` mode, a `none_of`
  entry) used to excuse any file containing its text anywhere. That made each
  one an exemption any file could claim: a copy of the text inside a string
  earned it, any number of files could hold it, and it excused triggers it had
  nothing to do with. Each entry is now exactly one of:
  - `{credential: '^…', holders: N}`: an owner. The pattern must be anchored at
    the start of a line, and `holders` is the exact number of lines in scope
    that match it. The count runs over every in-scope file, before the
    prefilter, and a difference is a finding. A rule carrying a credential is a
    whole-tree invariant, so `--staged`/`--range` evaluate it over the whole
    tree. A library rule cannot carry one, because the count belongs to the
    consuming repo.
  - `{evidence: '…', within: N}`: a discharge. It excuses only a trigger it
    starts within N lines of (N ≤ 100), and each trigger needs its own.

  A bare string, an unanchored credential, a missing or non-positive `holders`,
  or a missing or out-of-range `within` is refused at load. Migration: name each
  entry's role. An entry that proves something about the whole file is a
  requirement, not an excusal; see the next entry.

### Added

- `required-pattern` takes `when` (every-file mode only; one pattern, or a list
  that must all match) and `multiline`. "A file
  that does X must contain Y" is now a requirement in its own right instead of
  an `all_of` plus `none_of` pair.

## 0.8.2

### Fixed

- regexp2 matches now have a 2s Go-runtime outer bound in addition to the 1s
  `MatchTimeout`. Under CPU load regexp2's userspace fastclock can starve so
  `MatchTimeout` never fires and a match flatlines for tens of minutes; the
  outer bound still fails closed (exit 2).

## 0.7.1

### Changed

- The parent-segment check moved from a load refusal to `formwork lint`
  (`command-argv-no-parent-segment`) — see the 0.7.0 entry below, which this
  amends before anyone depends on the refusal. A corpus written before the
  tokens loads again, which is what a tool reading history needs; lint runs
  on every pull request, so the shape still cannot merge.

## 0.7.0

### Changed (breaking)

- **The engine owns the tree a `command` rule reads (#28).** A rule used to
  name its tree with a path relative to the caller's working directory
  (`--root ../../..`). That is correct under `check`, where the cwd is the
  repository; under `test` the fixture runner makes the fixture tree the cwd
  and the same argv resolved to the repository again, so a pass fixture judged
  the real tree — one missing commit trailer on a branch turned into a red on
  the rule, a red from the vacuity census reporting the pair "has stopped
  discriminating", and often a third from the mutation proof.

  Three parts:

  - **`{{root}}` and `{{repo}}` argv tokens.** `{{root}}` is the tree under
    evaluation (the repository under `check`, a fixture under `test`, a scratch
    under a downstream mutation run); `{{repo}}` is the corpus's own tree, so a
    detector that lives in the repository stays reachable while judging a
    fixture. Canonical shape:
    `go -C {{repo}}/scripts/dev/x run . --root {{root}}`. Both resolve to
    ABSOLUTE paths, whatever the caller spelled — a relative one would be
    resolved by the tool against its own working directory, which is the tree
    under evaluation, so `{{repo}}` would point back at the fixture. Quote a
    token in YAML — a plain scalar cannot begin with a brace.
  - **Isolated fixtures.** A command rule's fixture arm is copied to a temp
    directory, `git init`-ed with one commit, and that copy is evaluated. Git
    discovers a repository by walking UP, so a detector running `git rev-parse`
    inside a fixture previously found whatever repository enclosed the corpus:
    an escape no argv mentions and no argv rule could close. Declarative rules
    are not copied. Isolation applies to a rule that has ADOPTED a token:
    one still naming paths relative to its caller is asking for the
    arm-inside-the-repository layout, and its detector commonly resolves a
    repo-resident helper by walking up out of the arm, so isolating it first
    would break a working fixture for no gain. An isolated run sets
    `FORMWORK_FIXTURE=1` in the tool's environment — the one fact a detector
    cannot see for itself, since an isolated fixture is a real repository with
    no upstream branch, so a commit-range plane can skip a fixture while
    staying mandatory in CI.
  - **A `..` path segment in `cmd` is reported by `formwork lint`**
    (`command-argv-no-parent-segment`). Once a rule can name its tree exactly,
    naming it relatively has no legitimate use. The check is about path
    segments: a regex like `a..b` is not reported.

    It began as a load refusal, which is stronger — a rule that does not load
    cannot read the wrong tree even once — and moved to lint because refusing
    at load makes every pre-token corpus unreadable, including to a vacuity
    census loading the corpus at a change's merge base to tell an added rule
    from an edited one. Lint runs on every pull request, so the shape still
    cannot merge; history stays readable.

  **Migration:** rewrite each `..`-bearing argv to the token form. A corpus
  that does not is refused at load with the cure in the message, so nothing
  fails silently.

## 0.6.4

### Added

- Phase 2 dispatches each pool **longest-first** (#26). A pool sends its rules
  to an unbuffered channel, so the first `width` it sends are the first
  `width` that start — and in declaration order a corpus with one dominant
  rule spends its opening slots on cheap rules while the long pole waits.
  Measured downstream over 12+ CI runs on a 4 vCPU runner: `check` is 72-80%
  of the guardrail step, two rules span 241-429s and 238-462s of a window
  whose mean concurrency is 3.1-3.3 of 4 slots, and one of the two does not
  begin until t+59/72/75s. Rules are now ranked by a previous run's measured
  duration when one is supplied, then by declared `cost:`
  (`heavy` > `tree` > `range` > `fast` — the ranking `--cost-max` already
  filters by), then not at all: the sort is stable, so rules neither key
  separates dispatch exactly as they did before.

  `check --durations <report>` supplies the measured half. The report is one a
  `check -format json` whole-tree run wrote — v0.6.2 already put a `durations`
  object in it — so a CI job feeds the next run its predecessor's report and
  keeps no state of its own. A rule the report does not name is *unknown*, not
  fast: it is dispatched after every measured rule rather than ranked against
  them at zero. The flag is refused (exit 2), never ignored, when it cannot be
  honoured — an unreadable, unparseable or timing-less report, or the flag
  alongside `--staged`/`--range`, which collect no timings and evaluate
  through a path that takes no hint.

  **Ordering is not a verdict.** Findings are sorted before they are rendered,
  the engine error is selected by declaration index rather than by which rule
  failed first, and the ordering is a permutation — so verdicts, findings and
  error selection are byte-identical with and without a hint, under any hint.
  Proved over this repository's own corpora, including the 704-rule
  `examples/sample-corpus-full`, against an inverted hint
  (`TestDispatchOrderChangesNoVerdictOnTheRepoCorpora`). Without the flag,
  output is byte-identical to 0.6.3 across all seven corpora and all three
  formats. Pool widths, the heavy gate and the cost partition are unchanged
  (#67, #81, #83), as is phase 1, whose pools dispatch file indices and so
  have no rule order to recover.

  `engine.RunTimedHinted` is `RunTimed` plus the hint; `Run` and `RunTimed`
  are unchanged wrappers, so no existing caller moves.

## 0.6.3

### Added

- Cost classes are ordered, not binary (#22): `rules.Cost` gains `range` and
  `tree` between `fast` and `heavy`, with `rules.Rank`. A `command` rule
  declares its class with `params.cost` (`range` | `tree` | `heavy`); absent
  is `heavy`, so every existing corpus loads and runs unchanged, and `fast` is
  refused because a command execs. `check --cost-max <class>` runs the rules
  at or below that rank and discloses the dropped ones on the `cost-max`
  skip channel; it is exclusive with `--skip-escapes`, which keeps dropping
  every escape regardless of declared class. `rules-for` and lint's
  fixture-exemption now key on "not fast" rather than "heavy", so a declared
  `range` rule is still an external tool to both. A lane's `cost:` accepts
  the four classes and stays an exact match.

  Strict-decoding caveat (VERSIONING.md): a corpus that declares `cost:` on a
  command rule fails to load on an older binary — raise the `engine:` floor
  when you adopt it.

## 0.6.2

### Added

- `check` reports per-rule wall-clock timing. `engine.RunTimed` is `Run` plus
  per-rule durations (phase 1 summed over files, plus the phase-2 finalizer)
  and an optional per-finalizer completion callback; `Run` is an unchanged
  wrapper, so every existing caller sees identical findings and no caller is
  forced onto the new signature. `-format json` renders the timings as a
  top-level `durations` object (rule id → whole milliseconds; `omitempty`,
  so consumers that never asked keep their exact old shape), and the new
  `check -progress` flag streams one stderr line per completed finalizer
  (rule id + cumulative ms) — liveness for whole-corpus runs that otherwise
  sit silent for minutes. Timing is observability only: no finding, sort
  order, or exit code reads it. Whole-tree runs only; `--staged`/`--range`
  keep their 0.6.1 shape.

### Fixed

- `internal/cli/cli.go` exceeded the vendored 750-line cap at 764 (the
  dogfood `make check` gate, added and violated by the same commit, which the
  branch's cancelled CI run never surfaced). `rangeValueUsable` and
  `workersValueUsable` moved to `internal/cli/flags.go` — pure code motion.

## Unreleased (carried)

### Added

- `library: [generic]` in `.formwork/formwork.yaml` opts into a rule pack
  shipped inside the binary. The `generic` pack is the full portable
  Go/Dart/SQL/shell/proto hygiene inventory (`stdlib/generic/` — weak types,
  format/analyze, migrations, no committed binaries, no `skip:` in tests,
  and the rest of the inventory-generic set), proven by
  `formwork test -C stdlib/generic`. Local rules override pack rules by id.
  Unknown pack names are exit 2. `LoadRules` lives in `internal/config/library.go`
  so `config.go` stays under the 750-line vendor cap.

## 0.5.0

### Breaking

- `formwork test`: a `.formwork/fixtures/<id>/` directory that matches no live
  rule id is a FAIL verdict counted in the failed total (exit 1), not a
  repo-wide abort (exit 2), when at least one rule is configured. Other rules
  still run. Zero rules configured plus orphan dirs remains exit 2 and still
  names the dead trees. Symlink refusals and unreadable dirs remain exit 2.

  CI that treated this shape as an engine error (exit 2) will now see findings
  (exit 1). Widen or re-pin `engine:` if you constrain to a 0.4.x series.

### Fixed

- A leftover fixture directory after a rule deletion, or a TDD RED commit that
  lands the fixture dir before the rule, no longer blackouts unrelated rules'
  proofs. The orphan is still a failure; it is not a blackout.
