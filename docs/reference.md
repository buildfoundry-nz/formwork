# formwork — operator reference

The configuration surface, in full: every rule type and its parameters, every
preprocessor, the `formwork.yaml` schema, the exemption grammar, lane and
file-set semantics, and the exit-code contract.

This is the reference. [`docs/quickstart.md`](quickstart.md) is the narrative
introduction; read that first if you have not adopted formwork yet.

## How completeness is checked

The rule-type and preprocessor lists here are **checked against the binary's
registries, not against memory**. Two ways:

```sh
formwork list types            # every registered rule type
formwork list preprocessors    # every registered preprocessor
```

Both read the registry directly, so a pinned binary cannot misreport its own
vocabulary — which is why they, and not this document, are the authority.

Five assertions in `internal/meta` keep this document level with them, and it
is worth knowing exactly how far they reach, because "the docs are checked" is
a claim that is usually broader than the check behind it:

| assertion | what it fails on |
|---|---|
| `TestReferenceManualCoversEveryRegisteredType` | a registered rule type with no entry here |
| `TestReferenceManualCoversEveryRegisteredPreprocessor` | a registered preprocessor missing from the table below |
| `TestReferenceManualDocumentsEveryParameterOfEveryType` | an entry that omits a parameter the type's factory decodes — read from the struct tags, so a renamed parameter fails here rather than in your config |
| `TestReferenceManualGivesEveryTypeAWorkingExample` | an entry with no `yaml` example, or one `formwork` would refuse: every example below is written out as a rule file and loaded through the real strict decode |
| `TestReferenceManualStatesTheRegistryCountsCorrectly` | any count stated in this file that disagrees with the registry |

What they do NOT assert is the reverse direction — that everything documented
here is a registry entry — because this file legitimately documents things that
are not (the exit-code contract, the `formwork.yaml` schema, the marker
grammar), and enumerating those exceptions would be a list that itself rots.
Prose accuracy inside an entry is likewise not mechanically checkable; a
handful of facts too easy to get wrong are pinned individually.

Counts at the time of writing: **32 rule types, 17 preprocessors.** If your
binary reports different numbers, believe your binary and file an issue against
this document.

---

## The exit-code contract

The strongest guarantee formwork makes, and the one thing it would rather break
a release than get wrong.

| code | meaning |
|------|---------|
| `0` | pass — every selected rule ran and none found a violation |
| `1` | violations found |
| `2` | engine or configuration error — the run did not reach a verdict |

`check-content` applies this contract to its eligible single-file rules only.
Its JSON says which rules were deferred or out of scope and distinguishes zero
eligible rules from a clean evaluated set; exit 0 there is not a repository-wide
pass. See [Single-content checks](#single-content-checks).

The distinction that matters is `1` versus `2`. A crashed, panicking, or
misconfigured rule must **never** read as a pass. Collapsing the two
(`formwork check || true`) discards the difference between "your repo is clean"
and "nothing was ever checked".

This contract does not change in 0.x. See
[VERSIONING.md](../VERSIONING.md).

---

## `formwork.yaml`

Lives at `.formwork/formwork.yaml`. Decoded **strictly**: an unknown field is
exit 2, not a warning. That is deliberate — a typo'd key that silently does
nothing is a guardrail you believe you have and do not.

```yaml
version: 1                      # required
engine: ">= 0.6.0"              # optional; refuse to run below this version
library: [generic]              # optional; opt into engine-shipped rule packs
lanes:                          # optional; see Lanes
  ci:
    all: true
    ci: true
  pre-commit:
    tags: [fast]
    cost: fast
    ci: false
scope:                          # optional; classifier inputs for `formwork scope`
  docs: ["docs/**", "**/*.md"]
  governance: [".formwork/**"]
  languages:
    go: ["**/*.go"]
scan:                           # optional; prune the shared walk
  ignore:
    - glob: "vendor/**"
      reason: "third-party source, not ours to police"   # MANDATORY
  gitignore:
    reason: "build output is large and never committed"  # MANDATORY
```

### `library:`

Named rule packs shipped inside the binary. `generic` is the Go/Dart/SQL
hygiene pack (`stdlib/generic/` in the formwork repo). Unknown names are exit 2
and list the known packs.

Library rules load first. A local `.formwork/rules/` file that restates the same
`id` replaces the library rule — that is how a mixed binding (generic logic,
repo-specific globs) is expressed.

`formwork lint` does not demand local fixtures or a non-empty scope for a
library-sourced rule. Those proofs live in the pack: `formwork test -C
stdlib/generic`.

Opt-in, not default. A repo that never sets `library:` is unchanged.

See `docs/specs/2026-09-02-stdlib-library.md`.

### `engine:`

A semver constraint on the binary. Checked **before any rule file is parsed**,
so an incompatible engine refuses rather than evaluating with unknown
semantics. Declare it: it is half of your protection, the other half being a
pinned binary.

### `scan.ignore`

Doublestar globs pruned from the shared filesystem walk, hiding paths from
**every** rule at once. Each entry's `reason` is mandatory, and `formwork lint`
enumerates every entry with its **live match count** — so a typo'd glob reads
`0 matches` forever instead of silently protecting nothing.

`formwork lint` also fails on any **git-tracked** path a `scan.ignore` glob
hides: pruning is only sound while pruned paths stay uncommitted.

### `scan.gitignore`

Opt-in. Prunes what git reports **ignored** — never what it reports merely
untracked. The distinction is load-bearing: an untracked `.go` file is still
compiled by `go build ./...`, so skipping it would be a rule bypass, whereas
git will not take an ignored path into a commit without an `add -f`.

When git cannot answer, **nothing is pruned** and both `check` and `lint` say
so rather than reporting `0`.

---

## Rule files

Live at `.formwork/rules/*.yaml`. Also strictly decoded.

```yaml
rules:
  - id: no-todo-comments        # required; lowercase-hyphen
    type: forbidden-pattern     # required; see Rule types
    severity: error             # error | warn   (default error)
    preprocess: decomment-go    # optional; see Preprocessors
    scope:
      include: ["**/*.go"]
      exclude: ["**/*_test.go"]
      min_files: 5              # optional floor; see below
    params:                     # type-specific; strictly decoded
      pattern: "TODO"
    cure: "Delete the TODO or file an issue and link it."
    origin: "#412"              # what wound this rule closed
    tags: [fast, go]
    fixture_exempt: "..."       # heavy rules only; see below
```

### A note on quoting `cure` and `origin`

A **plain** (unquoted) YAML scalar ends at ` #`, and the rest becomes a
comment:

```yaml
cure: converted call sites consume the accessor (audit-1 #14)
```

reaches the engine as `converted call sites consume the accessor (audit-1`. The
`prose-not-truncated` lint check reports this. **Quote any prose containing
` #`.** A `#` with no whitespace before it (`issue#14`) is literal and safe.

### `scope`

`include` and `exclude` are doublestar globs, matched against repo-relative
paths. A file is in scope when it matches an `include` and no `exclude`.

**The walk reads every file but two kinds:** `.git` directories, at any depth,
and the root's `.formwork/fixtures` — each fixture is its own rule's proof,
judged by `formwork test` and by no other rule. The rest of the root's
`.formwork` — `formwork.yaml`, the rule YAML, the mutation specs — is scanned,
and a rule reaches it **only through an include glob rooted at `.formwork/`**:
`**` and `**/*.yaml` do not descend into it, because a rule written for
application code was not written for the corpus that defines it, and would
fire on every rule YAML that spells its forbidden token. A rule over the
corpus names the corpus (`.formwork/rules/*.yaml`).

`scope.not_declaring` lists `{marker, holders}` entries. Each place a marker
(a literal) occurs opens a HOME: the declaration that begins on that line, with
the same extents a credential uses. The engine masks each home before the rule
reads the file and judges every other line. `holders` is the exact number of
places in scope that declare the marker; a different count is a finding,
judged on the live tree only, and a rule declaring the key runs over the whole
tree under `--staged`/`--range`. A count of zero is `formwork lint`'s, not the
check's (0.14.3): a pruned or synthetic tree carrying one rule holds none of
the repository's homes, which a check cannot tell from a dead marker, and lint
reports a marker no file declares over the whole tree. A bare-string entry is
refused at load.

`scope.subject: production` makes the rule read no file the repository's
`tests:` names (see Test code and production subjects); the default, `all`,
reads tests.

`scope.generated: true` makes the rule judge files a declared generator wrote
(see Generated output); every other rule never reads them.

`scope.min_files: N` (default 0 = off) turns a shrunken scope from a disclosure
into a verdict: fewer than N in-scope files is an error-severity, path-less
finding naming both numbers. It is a claim about the repository, never about a
changeset — but the set it is measured against differs by mode. Whole-tree
`check` counts the walk; `--staged`/`--range` counts the **tracked** tree,
because untracking a corpus that is still on disk otherwise passes a pre-commit
run and fails a fresh clone of the same commit.

### `severity`

`error` (exit 1 on a finding) or `warn` (reported, does not fail). Anything
else is exit 2.

### `fixture_exempt`

Heavy rules only (`command`, `git-diff`). A rule that cannot be driven by a
fixture tree declares **why**:

```yaml
fixture_exempt: "shells out to git; a fixture tree cannot reproduce the history"
```

Without it, a heavy rule carrying no fixtures is reported by
`fixture-coverage`. The exemption is not inferred from cost, because that made
"cannot be fixtured" and "nobody bothered" the same state. Declared exemptions
are enumerated by the escape-hatch census with their reason.

---

## Rule types

32 registered rule types. Parameters below are the strictly-decoded set — an unknown one is
exit 2. Each entry gives what the type asserts, every parameter it decodes, and
a worked example.

The examples are executable documentation, not illustration:
`TestReferenceManualCoversEveryRegisteredType` and its two companions in
`internal/meta` require every registered type to have an entry here, require
that entry to name every parameter the type's factory decodes, and hand the
entry's example to that factory. An example the engine would refuse, or a
parameter it no longer has, fails the build — which is what "this document
cannot fall behind the engine" has to mean to be worth writing down.

For the exact semantics of a rule as configured in *your* repo, ask the binary:
`formwork explain <rule-id>`.

### Declarative core

#### `forbidden-pattern`
Reports files matching a pattern.

| param | meaning |
|---|---|
| `pattern` | the regex to forbid |
| `all_of` | co-occurrence: violate only if EVERY pattern appears in the file |
| `none_of` | with `all_of`: excusals, same shape and rules as `require_absent` |
| `require_present` | file-level guard on `pattern`: report only if the file contains ALL of these |
| `require_absent` | excusals: each entry is a credential or evidence (see below) |
| `credential` | in a `require_absent`/`none_of` entry: a line pattern anchored with `^` naming the owner declaration |
| `holders` | with `credential`: the exact number of lines in scope that hold it |
| `evidence` | in a `require_absent`/`none_of` entry: a pattern that discharges a trigger it sits near |
| `within` | with `evidence`: how many lines from the trigger it may sit, 0–100 |
| `prefilter` | literal substring gate — a pure optimization (see below) |
| `syntax` | regex flavour |
| `multiline` | match across line boundaries |
| `window` | bounded multiline window |
| `denied_by` | literal markers that SUPPRESS a match whose text denies the topic (see below) |
| `census` | a command detector (`cmd`, `when`, `expect`, `output`) whose verdict is the finding. Exactly one of `pattern`, `all_of`, or `census`. The rule stays fast, so `--skip-escapes` runs it. `cost` inside `census` is refused |

**Excusals are credentials or evidence, never a bare string (0.9).** A bare
`require_absent` entry used to excuse any file containing its text anywhere: a
copy inside a string earned it, any number of files could hold it, and it
excused triggers it had nothing to do with. Each entry now says which of two
things it is.

```yaml
params:
  pattern: '"auto_policy"'
  require_absent:
    # CREDENTIAL: the one declaration of the constant may spell it.
    - {credential: '^const SourceAutoPolicy = "auto_policy"', holders: 1}
```

A **credential** names an owner. It must be anchored at the start of a line
(`^...`, optionally after a flag group such as `(?i)^`), and `holders` is the
exact number of lines in the rule's scope that match it. The count is taken
over every in-scope file, prefiltered or not, and a run whose count differs is
a finding: the set of owners is fixed, and changing it is a reviewed edit to a
number. A count of zero is `formwork lint`'s (0.14.3), as for a not_declaring
marker: lint reports a credential no in-scope line holds.

**A credential sanctions the declaration its line opens, never the file
(0.14).** The engine masks that declaration and judges every other line of the
file, so a second violation beside the owner fires. The extent is read from
the source as written: in Go, the statement the line's first token begins (a
func or method through its closing brace, a const/var/type spec through its
value), with a `package` clause covering the whole file; in Dart and proto, the
declaration through the close of its first top-level block or a top-level
semicolon, with comments and strings blanked. A credential on a comment line
sanctions only that line. A non-code file (Markdown, YAML, SQL) has no
declaration structure, so its credential line declares the document. A file's
import directives (Go `import`; Dart `import`, `export`, `part`, `library`)
serve every declaration in it and cannot sit inside one, so a file that holds
a home owns its directives with it. The count is judged on the live tree only: a fixture proves
the trigger and the excusal, and cannot honestly hold the repository's number,
so prove the count on the real tree (a mutation that duplicates a holder line). A rule carrying a credential is evaluated over the whole tree
even under `--staged`/`--range`. A library rule cannot carry one: its holder
count is a fact about the consuming repo, so declare the rule locally.

```yaml
params:
  pattern: 'INSERT INTO'
  require_absent:
    # EVIDENCE: this INSERT runs against a disposable database.
    - {evidence: 'ephemeralDB\(', within: 5}
```

**Evidence** names a discharge. It excuses only a trigger it starts within
`within` lines of (before or after), at most 100; every trigger needs its own.
Evidence elsewhere in the file excuses nothing, so it cannot become a
file-wide opt-out. A proof that really is file-wide ("a file that does X must
contain Y") is a requirement, not an excusal: write it as `required-pattern`
with `when:`.

**`denied_by` answers polarity, which no pattern can carry.** A
forbidden-pattern matches TOPIC. Whether the matched text asserts that topic or
**denies** it is polarity, and RE2 has no lookbehind, so "except when preceded
by a denial" cannot be written inside `pattern` at all. Without it the rule
fires on the one text stating its own success condition: prose saying the
banned thing did not happen.

```yaml
params:
  pattern: '\b(rewrote|rewriting)\b[^.]{0,60}\b(commits?|history)\b'
  denied_by: [rather than, instead of, not, never, without]
```

Two properties matter more than the spelling:

1. **It may only ever SUPPRESS.** Anything undecidable reaches the verdict the
   rule would have reached anyway — a marker the set does not carry, a denial
   spread beyond the window, a match whose position cannot be located. It
   cannot make an existing rule weaker than it is today.
2. **The clause boundary is carried by the ALPHABET, not by a sentence
   splitter.** Between marker and match only spaces, tabs and at most one short
   word may stand, so punctuation and newlines end the clause by construction.
   `we never ship that. rewriting …` does not suppress, and a marker on the
   previous line does not carry.

The markers are literal text, not patterns — a regex here would reintroduce the
ambiguity the stage exists to remove. The prefix is tested **untrimmed** against
an anchored expression, because a fixed-size tail has to cut somewhere and a cut
inside a word manufactures a marker: `cannot` sliced to its last three letters
is `not`.

`denied_by` applies to `pattern`, not `all_of`: a whole-file co-occurrence has
no single match position, so there is no text "immediately before the match" to
read. Setting it with `all_of` is an error rather than a silent no-op.

**`prefilter` is a contract, not a hint.** It must not change any verdict.
`formwork lint`'s `prefilter-load-bearing` check evaluates the rule with and
without it and reports a disagreement — including a verdict of **unproven**
when it has no evidence either way, because a check that cannot fail is a check
that passes.

```yaml
- id: no-todo-comments
  type: forbidden-pattern
  severity: error
  scope:
    include: ["internal/**/*.go"]
  params:
    pattern: '//\s*(TODO|FIXME|HACK)\b'
  cure: "Resolve the item now or track it in an issue; marker comments rot."
```

**`census` is the command runner under this type.** A hand-built document is
not a line: it is folded across literals, calls, and files, and a pattern that
tries to see that fold false-fires on the composite literals beside it. The
detector that already folds those shapes stays the detector. `census` takes
that detector's params (`cmd`, `when`, `expect`, `output` — the same keys
`command` decodes, except `cost`). The rule does not declare a cost, so it is
fast and `check --skip-escapes` runs it. A `cost` key inside `census` is
refused at load: declaring a slower class would drop the detector at
pre-commit, which is the hole this mode closes. In a changeset mode a census
runs only when the changeset reaches its scope, like every other
forbidden-pattern rule, so its scope must name the files its detector judges
(see File-set modes).

`{{root}}`, `{{repo}}`, the parent-segment lint, the `when.paths_changed`
lint, and fixture isolation apply, because the checker is that runner. A
census cannot combine with `pattern`, `all_of`, `multiline`, `prefilter`,
`window`, `syntax`, `denied_by`, `require_present`, `require_absent`, or
`none_of`.

```yaml
- id: no-hand-built-json
  type: forbidden-pattern
  severity: error
  scope:
    include: ["**/*.go"]
  params:
    census:
      cmd: ["go", "-C", "{{repo}}/scripts/dev/gojsoncensus", "run", ".", "--root", "{{root}}"]
      expect:
        exit: 0
      output: findings-v1
  cure: "Build the body as the declared message. Do not type a JSON document into source."
```

#### `required-pattern`
Requires a pattern to be present. `pattern` is the regex, `syntax` its flavour
(as above), and `mode` chooses the unit: `every-file` (the default) reports
each in-scope file that lacks the pattern, `exists` reports once, at the end,
if no in-scope file carried it. `when` (every-file mode only) applies the
requirement only to files that match it: "a file that does X must contain Y".
It takes one pattern or a list, and a list applies only where every entry
matches.
`multiline` matches `pattern` and `when` over the whole file, so the required
shape may span lines.

```yaml
- id: spec-exists
  type: required-pattern
  scope:
    include: ["docs/specs/*.md"]
  params:
    pattern: 'Formwork — Design Spec'
    mode: exists
  cure: "The design spec is the source of truth; do not remove it."
```

#### `pattern-count`
Asserts how many matching lines the whole scope holds. `pattern` is the regex,
`n` the count, and `op` one of `exactly`, `at-most`, `at-least`. The verdict is
scope-level: the tally runs across every in-scope file, so this says "the repo
has one of these", not "each file has one".

```yaml
- id: one-main-per-binary
  type: pattern-count
  scope:
    include: ["cmd/formwork/*.go"]
  params:
    pattern: '^func main\('
    op: exactly
    n: 1
```

#### `ordering`
Asserts one anchor precedes another within a file: the first line matching
`after` must not come before the first line matching `before`. A file missing
either anchor is not a finding. `within` takes `file` — the only unit — and may
be omitted.

```yaml
- id: license-header-precedes-package
  type: ordering
  scope:
    include: ["internal/**/*.go"]
  params:
    before: '^// SPDX-License-Identifier'
    after: '^package '
    within: file
```

#### `file-size`
Line-count caps. `cap` is the default ceiling, `hard_cap` an absolute one that
clamps every other, and `overrides` is a list of `glob`/`cap` pairs — the first
glob matching the path REPLACES the default cap for it, so an override widens
as readily as it tightens. `hard_cap` still clamps the result, which is what
makes it the one a per-path override cannot widen. A cap of `0` is unlimited.

```yaml
- id: file-size-vendor-cap
  type: file-size
  scope:
    include: ["internal/**/*.go"]
  params:
    hard_cap: 750
    cap: 500
    overrides:
      - glob: "internal/rules/goast/*.go"
        cap: 600
```

#### `file-naming`
Judges the path, not the content. `forbid_ext` is a list of extensions
(`.bak`), `require_match` a regex every in-scope path must match, and
`reserved` a list of globs a path must not match. At least one must be set.

```yaml
- id: migrations-are-timestamped
  type: file-naming
  scope:
    include: ["db/migrations/**"]
  params:
    require_match: '^db/migrations/[0-9]{14}_[a-z0-9_]+\.(?:up|down)\.sql$'
    forbid_ext: [".bak", ".orig"]
    reserved: ["db/migrations/**/tmp_*"]
```

#### `binary-content`
`forbid_binary` reports a file whose content is not text; `max_bytes` reports
one larger than that many bytes. At least one must be set.

```yaml
- id: no-binaries-in-source
  type: binary-content
  scope:
    include: ["internal/**"]
  params:
    forbid_binary: true
    max_bytes: 262144
```

#### `doc-path-exists`
Asserts every path named by `pattern` exists on disk. Uses `os.Stat`, not the
scanned file set, so it also catches a citation of something gitignored. The
pattern must have **exactly one** capturing group, and that group is the path
token; a pattern with none, or with two, is exit 2 rather than a rule that
quietly cites the wrong thing.

```yaml
- id: readme-links-resolve
  type: doc-path-exists
  scope:
    include: ["README.md", "docs/*.md"]
  params:
    pattern: '\]\(((?:docs|internal|cmd)/[A-Za-z0-9_./-]+)\)'
```

#### `pair-consistency`
"If the trigger appears, the companion must too."

| param | meaning |
|---|---|
| `trigger` | the pattern that creates the obligation |
| `requires` | the companion the obligation demands |
| `where` | the unit: `same-file` (default), `same-dir`, `same-func` |
| `also_present` | gate: the obligation applies only to units also matching this |
| `obligation` | `presence` (default) or `countable` |
| `syntax` | `re2` (default) or `regexp2`, exactly as the pattern types spell it |
| `multiline` | match over the unit's whole text rather than line by line |

`syntax` and `multiline` mean what they mean for `forbidden-pattern`. They were
accepted there and refused here until the matcher became shared, which made
converting a `forbidden-pattern` rule into a pair a lossy edit: the params had
to be dropped, and dropping `multiline` leaves a rule that still loads, still
reports OK, and no longer matches anything, because `same-file` scans per line
and the trigger spans lines. Prefer converting with the params intact.

`multiline` changes nothing for `same-func` / `same-dir`: their unit is a span
and has always matched across the lines inside it. It exists for `same-file`,
whose unit is scanned line by line. Under `multiline` a finding still anchors on
the line the match starts on, not the top of the file.

`also_present` needs a unit holding a text span, so it is accepted for
`same-file` and `same-func` and refused for `same-dir`, whose unit is a
directory assembled across files. `obligation: countable` is refused with
`same-dir` for the same reason.

`where: same-dir` is a whole-tree invariant: the verdict waits for the whole
scan, not one file.

```yaml
- id: migrations-are-transactional
  type: pair-consistency
  scope:
    include: ["db/migrations/**/*.sql"]
  params:
    trigger: '(?i)\bALTER TABLE\b'
    requires: '(?i)\bBEGIN\b'
    where: same-file
  cure: "Wrap the migration in BEGIN; … COMMIT; so a failure part-way leaves the schema unchanged."
```

#### `set-relation`
Compares two derived sets. Sides `a` and `b` each take `files` (globs
selecting that side's members), `pattern` (the extractor), `group` (which
capture group is the value, default 1), `min_count` (the minimum cardinality
that side must reach, so a zero-evidence join cannot pass) and `preprocess` (a
per-side content transform, letting the two sides sit on different planes).
`relation` is `subset`, `equal` or `disjoint`.

```yaml
- id: every-rule-has-a-fixture
  type: set-relation
  scope:
    include: [".formwork/rules/*.yaml", "fixtures/**/*.yaml"]
  params:
    relation: subset
    a:
      files: [".formwork/rules/*.yaml"]
      pattern: '^\s*- id: ([a-z0-9-]+)'
      group: 1
      min_count: 1
    b:
      files: ["fixtures/**/*.yaml"]
      pattern: '^rule: ([a-z0-9-]+)'
      group: 1
```

#### `baseline`
Compares extracted values against a committed baseline file. `pattern` and
`group` extract the values, `baseline` is the repo-relative path to the
tracked list, and `mode` is `exact` (report both directions) or `shrink-only`
(removals permitted, additions not).

```yaml
- id: skipped-tests-only-shrink
  type: baseline
  scope:
    include: ["internal/**/*_test.go"]
  params:
    pattern: 't\.Skip\("([^"]+)"\)'
    group: 1
    baseline: .formwork/baselines/skipped-tests.txt
    mode: shrink-only
```

### Go analyzers (`internal/rules/goast`)

Real AST analysis, not regex approximation. Every pattern below is matched
against a NAME the parser produced — a function's name, a call's selector —
never against a line of source.

#### `go/func-line-budget`
Caps a function body's span. `max_lines` is required and counts the lines
between the body's braces; `funcs` is an optional regex confining the rule to
functions whose name matches.

```yaml
- id: factories-stay-readable
  type: go/func-line-budget
  scope:
    include: ["internal/rules/**/*.go"]
  params:
    max_lines: 80
    funcs: '^new[A-Z]'
```

#### `go/call-confined-to-func-name`
`symbol` may only be called from functions whose name matches `allowed_func`.
Both are required regexes: `symbol` matches the call's selector, `allowed_func`
the enclosing function's name.

```yaml
- id: exit-only-in-main
  type: go/call-confined-to-func-name
  scope:
    include: ["cmd/**/*.go"]
  params:
    symbol: '^os\.Exit$'
    allowed_func: '^main$'
```

#### `go/call-order-in-func`
Within each function matching `funcs`, the calls named by `sequence` must
appear in that order. `sequence` needs at least two entries — one is not an
order — and each is a regex over the call selector.

```yaml
- id: config-loads-before-flags-are-read
  type: go/call-order-in-func
  scope:
    include: ["cmd/**/*.go"]
  params:
    funcs: '^run$'
    sequence:
      - '^flag\.Parse$'
      - '^config\.Load$'
```

#### `go/guard-precedes-call`
Every `sink` call must be preceded, by source position within the same
function, by at least one `guard` call. `funcs` optionally confines the rule; a
call matching both patterns does not guard itself.

```yaml
- id: writes-are-permission-checked
  type: go/guard-precedes-call
  scope:
    include: ["internal/**/*.go"]
  params:
    guard: '^auth\.Require'
    sink: '^store\.Write'
    funcs: '^Handle'
```

#### `go/expected-derives-from-actual`
Flags a conformance test whose **expected** value is derived from the very
artifact it is checking. Such a test compares an artifact to itself: it can only
falsify the round trip — ordering, dedup, formatting — never agreement with
whatever the artifact is supposed to track.

| param | meaning |
|---|---|
| `reader` | regex over the selector of a whole-file read |
| `loader` | regex over the selector of a loader that returns parsed content |
| `compare` | regex over the comparison the test asserts on |
| `declare` | comment marker that declares a deliberate round trip |

```yaml
- id: conformance-tests-consult-the-writer
  type: go/expected-derives-from-actual
  scope:
    include: ["**/*_test.go"]
  params:
    reader:  '^os\.ReadFile$'
    loader:  '^(load|read)[A-Z]\w*$'
    compare: '^(bytes\.Equal|reflect\.DeepEqual|cmp\.Diff)$'
    declare: 'self-comparison:'
```

**This cannot be a pattern rule, and that is the whole point.** The correct form
and the defective form are the same TEXT. A golden-file test — read the
committed file, compare it to freshly rendered output — is the RIGHT shape, and
both spell `bytes.Equal(os.ReadFile(p), render(x))`. What separates them is
whether the expected side's data traces back to the same read, a local dataflow
fact with no textual signature. Measured on a live corpus, a grep for the shape
returned 20 candidates, nearly all correct golden tests.

**The trigger is the UNDECLARED self-comparison, not the shape.** A round-trip
normalisation check is legitimate and worth pinning — it is what keeps a large
generated file diffable and merge-friendly. So `declare` names a comment marker,
in the spirit of `# glob-dead:`, and a function carrying it is cleared. The cure
is to state the claim, not to delete the test.

Two properties of the dataflow are load-bearing:

1. **A call's function is not a data origin.** Only its ARGUMENTS carry data.
   Counting the callee would make every `filepath.Join` share an origin with
   every other and collapse the analysis.
2. **Function parameters are not origins**, and the exclusion comes from the
   signature rather than a name list. `*testing.T` reaches every helper in a
   body; counting a parameter as an origin makes two unrelated roots share one,
   and then every comparison in every test reads as a self-comparison.

A variable whose right-hand side yields no operand origins is its own root. Two
reads are the same artifact when the roots their arguments trace to overlap,
which is how a path built with `filepath.Join` from the same root is recognised
as the file a loader was pointed at.

#### `go/per-func-count-relation`
Counts two families of call per function and asserts a relation between the
tallies.

| param | meaning |
|---|---|
| `left` | regex over the call selector, counted on the left |
| `right` | regex over the call selector, counted on the right |
| `relation` | `<=`, `==` or `>=`, required |
| `funcs` | optional: confine the rule to functions whose name matches |
| `require_symbol` | `left`, `right` or `both`: fail if that side's pattern matched no call anywhere in scope — an anchor that stops a typo'd pattern reading as a satisfied relation |
| `require_used` | `left`, `right` or `both`: count a call on that side only when its result is used, so a discarded return does not satisfy the relation |

```yaml
- id: every-lock-is-released
  type: go/per-func-count-relation
  scope:
    include: ["internal/**/*.go"]
  params:
    left: '\.Lock$'
    right: '\.Unlock$'
    relation: '<='
    funcs: '^(?:Check|Finalize)'
    require_symbol: both
    require_used: right
```

#### `go/declared-once`
Holds each listed top-level declaration to one declaration of its identity
across the scope. Each entry names the file that owns the declaration and its
identity; any second func, method, type, const or var of that identity in scope
is a finding that names the owner. Identity is the kind and name, plus the
receiver type for a method, so a var named like a listed func is a different
declaration. A listed declaration its file does not declare is itself a
finding, so the list cannot go stale; a listed file the scope does not hold is
not judged, so a partial tree such as a fixture can leave it out. Duplicates of
unlisted names are not judged.

| param | meaning |
|---|---|
| `declarations` | required: the declarations held to one each |
| `path` | per declaration: the repository path of the file that owns it |
| `decl` | per declaration: its identity, `func Name`, `method Recv.Name`, `type Name`, `const Name` or `var Name` |

```yaml
- id: go-declared-once
  type: go/declared-once
  scope:
    include: ["internal/**/*.go"]
  params:
    declarations:
      - path: internal/render/render.go
        decl: func render
      - path: internal/client/client.go
        decl: method Client.pump
```

### Go type analyzers (`internal/rules/gotypes`)

These rules know what a name refers to. They run under `go vet`, with the
formwork binary itself as the vettool, so the go command builds every
package's type information and caches the result. formwork vets the packages
that hold an in-scope file, once per module, keeps only the diagnostics
positioned in an in-scope file, and needs a `go.mod` above every such file
inside the root. A package that does not build or type-check is an engine
error (exit 2), never a clean result. `check-content` defers these rules, as
it defers every finalizer. Design:
`docs/specs/2026-11-19-go-types-rule-family-design.md`.

#### `go/forbidden-type-in-position`
Reports a listed type wherever it is the type of a listed position, resolved
with `go/types`: written directly, through an alias declared in any package, or
inferred. `any` is the empty interface by any spelling, including a defined
type whose underlying type it is; a type parameter is never it, so `[T any]` is
not a finding. Any other entry in `types` is compared with the type's qualified
spelling, such as `encoding/json.RawMessage`. Generated files are skipped.

| param | meaning |
|---|---|
| `types` | required: the forbidden types |
| `positions` | required: any of `field`, `param` (variadic included), `result`, `var` (declared or inferred), `elem` (slice, array, pointer and channel elements, at any depth), `map` (keys and values, at any depth), `type-arg` (explicit or inferred) |

```yaml
- id: no-empty-interface
  type: go/forbidden-type-in-position
  scope:
    include: ["**/*.go"]
  params:
    types: [any]
    positions: [field, param, result, var, elem, map, type-arg]
```

### Dart analyzers (`internal/rules/dartscan`)

#### `dart/method-delegates`
A method matching `method` must call something matching `must_call`. Both are
required regexes; `method` matches the declaration line, `must_call` any line
of the body.

```yaml
- id: dispose-calls-super
  type: dart/method-delegates
  scope:
    include: ["lib/**/*.dart"]
  params:
    method: '^\s*void dispose\('
    must_call: 'super\.dispose\('
```

#### `dart/declared-once`
The Dart form of `go/declared-once`. Each listed top-level declaration is the
one declaration of its identity across the scope; any second declaration of it
is a finding that names the owner, and a listed declaration its file does not
declare is a finding too (a listed file the scope does not hold is not
judged). A top-level declaration is a column-0 line outside
every string and block comment, so members are never counted. Identity is the
kind (type, function, getter, setter, variable) and the name; a
library-private name (`_Body`) is also keyed on its file.

| param | meaning |
|---|---|
| `declarations` | required: the declarations held to one each |
| `path` | per declaration: the repository path of the file that owns it |
| `decl` | per declaration: its identity, `type Name`, `function Name`, `getter Name`, `setter Name` or `variable Name` |

```yaml
- id: dart-declared-once
  type: dart/declared-once
  scope:
    include: ["lib/**/*.dart"]
  params:
    declarations:
      - path: lib/widgets/app_card.dart
        decl: type AppCard
```

#### `dart/ref-after-await`
Flags a provider read after an `await` in the same method, where the widget may
already be gone. `method` (required) selects the methods to walk; `access` is
the read to catch, defaulting to `ref\.(read|watch)\b`; `guard` is the
liveness check that makes a read safe, defaulting to `mounted` and honoured
both on the read's own line and on an immediately preceding `if` line.

```yaml
- id: no-ref-after-await
  type: dart/ref-after-await
  scope:
    include: ["lib/**/*.dart"]
  params:
    method: '^\s*Future<[^>]*>\s+_?on[A-Z]'
    access: 'ref\.(read|watch)\b'
    guard: 'mounted'
```

#### `dart/numeric-field-validated`
A numeric text field must carry a validator. `numeric_value` (required)
identifies the field; `keyboard_arg` and `validator_arg` name the arguments to
look for, defaulting to `keyboardType` and `validator`; `validator_source` is
the shape a validator expression must have, defaulting to a
dotted-identifier-or-call chain so an inline closure is not mistaken for one.

```yaml
- id: quantity-fields-are-validated
  type: dart/numeric-field-validated
  scope:
    include: ["lib/**/*.dart"]
  params:
    numeric_value: 'TextInputType\.number'
    keyboard_arg: keyboardType
    validator_arg: validator
    validator_source: '^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*(\(.*\))?$'
```

#### `dart/gate-reads-are-listened`
Flags a rebuild-scoped builder whose body decides something from a listenable
it was not given: the builder re-runs only for the listenables in its merge
list, so a decision read from anything else is served from a stale build.

| param | meaning |
|---|---|
| `builders` | the builder widgets to walk, by class name |
| `listen_args` | the arguments carrying the merge list — what the widget listens to |
| `builder_arg` | the argument holding the builder body |
| `read_suffixes` | the accessor suffixes that count as reading a listenable |
| `ignore_readers` | identifiers to exempt: read, but knowingly not gating |

```yaml
- id: gate-reads-are-listened
  type: dart/gate-reads-are-listened
  scope:
    include: ["lib/**/*.dart"]
  params:
    builders: ["AnimatedBuilder", "ListenableBuilder"]
    listen_args: ["animation", "listenable"]
    builder_arg: builder
    read_suffixes: [".text"]
    ignore_readers: ["_debugLabel"]
```

### Rust analyzers (`internal/rules/rustscan`)

#### `rust/declared-once`
The Rust form of `go/declared-once`. Each listed top-level declaration is the
one declaration of its identity across the scope; any second declaration is a
finding that names the owner. A listed declaration missing from its owner file
is a finding too, while a listed file outside the scope is not judged.
Duplicates of unlisted names are not judged.

Declarations are recognized at delimiter depth zero after comments and literal
contents are blanked. Associated items, nested functions, macro bodies, and
return-position `impl Trait` are not top-level declarations. Generic arguments
and where clauses do not change an identity. An inherent impl is listed as
`impl Type`; a trait impl as `impl Trait for Type`, where trait and type are
nominal paths such as `crate::fmt::Display` and `crate::Palette`. Names may be
ordinary ASCII identifiers or raw identifiers such as `r#type`.

| param | meaning |
|---|---|
| `declarations` | required: the declarations held to one each |
| `path` | per declaration: the repository path of the file that owns it |
| `decl` | per declaration: `fn Name`, `struct Name`, `enum Name`, `trait Name`, `impl Type`, `impl Trait for Type`, `type Name`, `const Name` or `static Name` |

```yaml
- id: rust-declared-once
  type: rust/declared-once
  scope:
    include: ["**/*.rs"]
  params:
    declarations:
      - path: src/render.rs
        decl: fn render
      - path: src/palette.rs
        decl: struct Palette
      - path: src/palette.rs
        decl: impl Display for Palette
```

### TypeScript analyzers (`internal/rules/typescriptscan`)

#### `typescript/declared-once`
The TypeScript form of `go/declared-once`. Each listed top-level declaration is
the one declaration of its identity across the scope; any second declaration is
a finding that names the owner. A listed declaration missing from its owner file
is a finding too, while a listed file outside the scope is not judged.
Duplicates of unlisted names are not judged. Files ending in `.ts`, `.tsx`,
`.mts`, or `.cts` are scanned.

Declarations are recognized at delimiter depth zero after comments and literal
contents are blanked. Class and interface members, nested declarations, named
function/class expressions, and type members are not top-level declarations.
`export`, `declare`, `default`, `abstract`, and `async` modifiers, generator
functions, `const enum`, generic arguments, and optional semicolons do not
change an identity. Each simple name in a multi-declarator variable statement
counts under its `const`, `let`, or `var` kind. Names are ASCII identifiers,
including `$` and `_`.

| param | meaning |
|---|---|
| `declarations` | required: the declarations held to one each |
| `path` | per declaration: the repository path of the file that owns it |
| `decl` | per declaration: `function Name`, `class Name`, `interface Name`, `type Name`, `enum Name`, `namespace Name`, `module Name`, `const Name`, `let Name` or `var Name` |

```yaml
- id: typescript-declared-once
  type: typescript/declared-once
  scope:
    include: ["**/*.ts", "**/*.tsx", "**/*.mts", "**/*.cts"]
  params:
    declarations:
      - path: src/render.ts
        decl: function render
      - path: src/palette.ts
        decl: class Palette
      - path: src/palette.ts
        decl: interface PaletteOptions
```

### SQL

Backed by the real PostgreSQL grammar (`libpg_query` compiled to WASM on
wazero — pure Go, no cgo). **The parser is the statement splitter**; there is
no naive `;` split, so a semicolon inside a string literal does not truncate a
statement.

`internal/sqlextract` reassembles SQL from Go string literals, so these rules
see queries composed in Go as well as `.sql` files. A Go string constant is read
as its value wherever the module declares it — in the file, elsewhere in its
package, or in an imported package of the module — so a query composed of
literals and named constants is read whole. A SQL template — a package-level
function whose parameters and result are all `string` and whose body is one
`return` — is read too: a call with constant arguments reads as what it builds,
and the definition is judged once per argument set its callers pass.
An unexported package variable with one value of its own, which no file of its
package assigns, ranges into or takes the address of, reads as that value.
A package-level function with one unnamed `string` result, whose every `return` is a
constant, is read as those values whatever it is passed. The file is judged with every
such call at its first value, with every one at its last, and once more per other value
of each. Worlds are linear, never multiplied, so a rule that needs two particular
clauses together in one statement may not see that pair. A file needing more than 256
worlds stays unread.

**`sql/parses` and `sql/statement-predicate` fail closed.** A Go composition
that carries SQL (a statement, a clause, or a SQL-only token such as a cast or
`$1`) and has an operand that is not a constant — a variable, a call, a field —
is a finding: `SQL could not be read (…), so this rule cannot judge it`. The
rule cannot vouch for text decided at run time. The cure is to compose the
statement from constants and bind what varies as a parameter. A composition
that is not SQL — a log line, a path — is not one.

#### `sql/parses`
Takes **no parameters**. Flags SQL that fails to parse. For `.sql` every
failure is reported; for `.go` only SQL-shaped candidates are, so an ordinary
string literal never fires. A `.go` composition it cannot read is a finding
(see above).

```yaml
- id: sql-parses
  type: sql/parses
  scope:
    include: ["db/**/*.sql", "internal/**/*.go"]
```

#### `sql/locking-select-order`
A locking `SELECT` without a deterministic `ORDER BY` is a deadlock shape.
`unique_key_columns` lists the columns that make a lookup single-row (default
`[id]`), and `order_requires_unique_key` (default true) decides whether an
`ORDER BY` must end in one of them to count as a total order.

```yaml
- id: locking-selects-are-ordered
  type: sql/locking-select-order
  scope:
    include: ["internal/**/*.go", "db/**/*.sql"]
  params:
    unique_key_columns: [id, uuid]
    order_requires_unique_key: true
```

`schemas` names SQL schema files in the repository (`pg_dump --schema-only`
snapshots, say) whose `PRIMARY KEY`, `UNIQUE` constraints and unique indexes
give every relation its own keys, composite ones included. A column list
cannot say that `material_id` identifies a row of one table and not of
another, that `(session_id, row_key)` is one key, or that `org_id` is unique
only `WHERE site_id IS NULL`; the schemas say all three. With them, a locked
relation is safe when the statement pins every column of one of its keys to a
single value, or when every column of a key is either pinned or named by the
`ORDER BY` (`WHERE project_id = $1 ORDER BY ordinal` is a total order on a
`(project_id, ordinal)` key). A column is pinned by `col = $1` (or a constant,
a cast of one, a function of them), by `col IS NULL`, or by a `WHERE` or
`INNER JOIN` equality to a column of a relation that is itself pinned to one
row. An index expression built from columns, constants, casts, `COALESCE` and
function calls is a key column pinned when every column it reads is pinned, so
`org_id = $1 AND site_id IS NULL` pins `(org_id, COALESCE(site_id, …))`; it
never counts as an `ORDER BY` witness, and an index on any other expression is
no key. A partial unique index counts only when the statement repeats its
predicate. An outer join's condition and anything under a top-level `OR` pin
nothing. The schemas add to `unique_key_columns`, never replace it. A listed
file the tree does not hold, or one that does not parse, is exit 2, never an
empty key set.

```yaml
  params:
    schemas: [db/schema.snapshot.sql]
```

#### `sql/statement-predicate`
Per-statement assertions scoped to a table. `require` and `forbid` are lists of
regexes over the statement, and at least one of them is required. A `.go`
composition it cannot read is a finding whatever its text names: the part it
cannot read may be the table (see above).


`table` is an unanchored RE2 regex matched against the whole
**statement text**, so it selects statements rather than naming a relation: a
schema-qualified `app\.projects` works here, and matches any statement
mentioning it anywhere. `sql/locking-target`'s `table` is a different thing —
see its entry below.

`prefilter` is optional. With none, every in-scope file is parsed. With one, a
`.sql` file is read only when its bytes contain that literal. A `.go` file is
still parsed when its bytes contain the literal, when it composes strings (a
`+`, a `Sprint`, or a `strings.Builder` / `WriteString`), or when it names a
SQL template whose body contains the literal. Those template names are learned
from files that contain the literal, and indexing parses the files that spell
the names. A syntax error in a skipped file is not this rule's. The literal
must not change a verdict: `formwork lint` checks that.

```yaml
- id: deletes-name-the-tenant
  type: sql/statement-predicate
  scope:
    include: ["internal/**/*.go"]
  params:
    table: '(?i)\bDELETE\s+FROM\s+app\.orders\b'
    require: ['(?i)\bWHERE\b[^;]*\btenant_id\b']
    forbid: ['(?i)\bWHERE\s+true\b']
    prefilter: app.orders
```

#### `sql/locking-target`
Which relation a locking clause locks, and how strongly, with `FOR UPDATE OF
<alias>` resolved against the statement's `FROM` bindings.

A different hazard from `sql/locking-select-order`, and neither covers the
other: ordering stops two writers taking the same rows in different sequences,
while an exclusive lock on a *specific* row deadlocks against a writer holding
a child row at a weaker strength however well ordered it is.

Alias resolution is why this is a typed rule and not a pattern. `FOR UPDATE OF
p` names an identifier, not a table, so a regex banning the two tokens'
co-occurrence fires on every statement that locks something *else* in a query
mentioning the guarded table.

`strength` is a **list** of the lock strengths to guard, drawn from `update`,
`no-key-update`, `share` and `key-share` — spelled as the SQL reads. `table`
and `strength` are both required: an empty or absent `strength` would match
nothing, which is a rule that cannot fire.

**`table` is an unanchored RE2 regex, matched against the relation NAME
alone** — not a table name, and not the statement text. Unanchored, so
`table: project` fires on the relation `projects`; write `^projects$` if you
mean exactly that one. Against the relation name alone, so a schema-qualified
value can never match, and is refused at exit 2 rather than accepted as a rule
that matches nothing:

```
table: app.projects     # config error — write the two below instead
schema: app
table: projects
```

Note that the same param name means something different one entry up:
`sql/statement-predicate`'s `table` matches the statement TEXT, where
`app\.projects` does work. The two are not interchangeable.

`schema` is an unanchored RE2 regex too, matched against the schema the
SOURCE qualifies the relation with. It is optional, and **an absent `schema`
guards every schema** — `other.projects` and `public.projects` both fire. It
does not default to `public`; there is no schema this rule declines to guard
until you name one.
Name it to tell same-named tables in different schemas apart; a finding always
names the relation the way the source wrote it, so you can see which one fired.

A relation the source does NOT qualify carries no schema at all: PostgreSQL
resolves a bare `projects` through `search_path` at execution time, which no
parse tree can know. Such a relation is reported under any `schema`, because
the guarded table is the likeliest thing it resolves to and a deadlock guard
that goes quiet on the ambiguous case misses the hazard it exists for.

```yaml
- id: no-exclusive-lock-on-orders
  type: sql/locking-target
  scope:
    include: ["internal/**/*.go", "db/**/*.sql"]
  params:
    schema: '^app$'
    table: '^orders$'
    strength: [update, no-key-update]
  cure: "Lock the parent row instead, or take FOR KEY SHARE: an exclusive lock here deadlocks against a writer holding a child row."
```

#### Known limits

The Go-literal fold does not model every control-flow construct. The
`COVERAGE LIMIT` block in `internal/rules/sqlparse/locking.go` is the current
list — it is maintained as a checkable claim, not as prose: every verdict in it
is run through these rules by the package's own tests, so one that stops being
true reddens the build.

One entry reaches you through the finding itself rather than through that
block, so it is written out here in full. Its machine name is
`closure-name-escape`, and the finding names #337 when it fires.

```go
package db

func run(f func()) { f() }

func load() string {
	q := "SELECT id FROM t WHERE s = 'x'"
	add := func() { q += " ORDER BY id" }
	run(add)
	q += " FOR UPDATE"
	return q
}
```

`sql/locking-select-order` reports an unordered locking `SELECT` on that query.
The closure appends the `ORDER BY` and `run` invokes it, so every real path
orders the query — but this rule reads one file and never resolves a callee, so
the value it built has that append missing.

**#337 — DECIDED:** the behaviour is kept, and the measurement is the reason.
Change one identifier:

```go
package db

func register(f func()) {}

func load() string {
	q := "SELECT id FROM t WHERE s = 'x'"
	add := func() { q += " ORDER BY id" }
	register(add)
	q += " FOR UPDATE"
	return q
}
```

To a parse-only pass those two programs are the same text: `run(add)` and
`register(add)` both measure **1 finding** at `unique_key_columns: [id]`. In the
second one nothing ever calls the closure, `SELECT … FOR UPDATE` with no
`ORDER BY` is the value that really executes, and
the finding is the deadlock hazard this rule exists for. Untracking a query
because a closure's name escaped deletes that finding in order to delete the
other one, so both are reported.

What the rule does instead is hand you the question to ask. The finding carries
a NOTE naming the escape as written and the callee it was handed to. That NOTE
is a decision procedure and never a verdict — it says the same thing about both
programs above, because to this rule they are one program. Read the callee it
names:

- If it **CALLS** the closure, every real path orders this query and the
  finding reports a hazard the code does not have. No comment exempts it:
  append the ORDER BY where the query is composed instead of through a closure
  this pass cannot follow.
- If it only **STORES** the closure, nothing runs those appends, the unordered
  locking `SELECT` is the real value, and the finding is the deadlock hazard.

This shape over-reports and does nothing else. With the lock inside the closure
rather than outside it, the rule is silent for every call spelling — a separate
entry in the block above, and one with no marker to reach for.

### Heavy escape hatches

Both shell out, both are `cost: heavy`, and both are enumerated by the
escape-hatch census. These are the rules most worth reviewing.

#### `command`
Runs an external program.

| param | meaning |
|---|---|
| `cmd` | argv, run with the tree under evaluation as its working directory. `{{root}}` and `{{repo}}` name the trees (below); a `..` path segment is refused at load |
| `when` | arming condition; its one key is `paths_changed`, a non-empty glob list, and the rule runs only when a matching in-scope file is in the changeset |
| `expect` | the expected outcome: `exit` (the exit code to accept, default 0) and `output_forbid` (a regex whose match in the output is a violation) |
| `cost` | the escape's class: `range` (reads only a commit range; seconds), `tree` (reads the working tree once) or `heavy` (resolves an AST, replays fixtures, proves mutations). Default `heavy`; `fast` is refused, a command execs. `check --cost-max <class>` keeps the rules at or below a class; `--skip-escapes` drops every command rule whatever it declares |
| `output` | `findings-v1`, declaring that the detector prints LOCATIONS the engine should read. Optional; absent keeps the single pathless message, and an unknown value is refused at load |

**A command rule's finding has no path unless it declares one.** That is the
default because a detector's output is free text, and a finding pointing at a
file that is not there is worse than one pointing nowhere. A rule that opts in
with `output: findings-v1` promises its detector prints the convention every Go
tool already speaks:

```
path: message
path:line: message
```

The engine then reports one finding per line, with `path` and `line` populated.
The discriminator is the TREE, not the punctuation: a candidate is taken only
when it is relative, climbs nowhere, and the tree under evaluation actually has
it — so ordinary output like `go: downloading …` is never mistaken for a
location. Lines that are not locations are not dropped; they join the engine's
own verdict (`exited 1, want 0`, or the forbidden-pattern message) in a single
pathless finding, so a detector's header, summary and cure still arrive.

Both ways a command rule fires — a wrong exit and `expect.output_forbid` —
honour the declaration identically.


**The engine owns the tree a detector reads.** Two tokens are substituted in
every argument, and they are the only way a rule can name a directory outside
its own working directory:

| token | the tree it resolves to |
|---|---|
| `{{root}}` | the tree UNDER EVALUATION: the repository under `check`, a fixture tree under `test`, a scratch under a downstream mutation run |
| `{{repo}}` | the corpus's own tree, so a detector living in the repository is reachable while judging a fixture. Under `check` it is the same directory as `{{root}}` |

The canonical shape for a repository-resident detector is
`go -C {{repo}}/scripts/dev/x run . --root {{root}}`. **Quote a token in YAML**
— a plain scalar cannot begin with a brace, so write `- '{{root}}'`, not
`- {{root}}`.

A `..` path segment anywhere in `cmd` is reported by **`formwork lint`**
(`command-argv-no-parent-segment`), because what such an argv reads is decided
by the caller's working directory rather than by the engine: under `formwork
test` that directory is the fixture tree, and `..` climbs out of it into the
repository, so a pass fixture judged the real tree. The check is about path
SEGMENTS, so a regex like `a..b` is not reported.

It is a lint check rather than a load refusal so that a corpus written before
the tokens stays READABLE. The tools that read an old corpus are the ones that
need it most: a vacuity census loads the corpus as it stood at a change's
merge base to tell an added rule from an edited one, and a base it cannot
parse is a transition it cannot compute. Lint runs on every pull request, so
the shape still cannot merge.

Fixtures for a command rule **that names its tree with a token** are judged in
**isolation**: the arm is copied to a temp directory which is `git init`-ed with
one commit, and that copy is what the engine evaluates. Git discovers a
repository by walking up from the working directory, so without this a detector
running `git rev-parse` inside a fixture found whatever repository enclosed the
corpus — an escape no argv mentions.

An isolated fixture run sets **`FORMWORK_FIXTURE=1`** in the tool's
environment. It is the one thing a detector cannot see for itself: an isolated
fixture IS a real git repository, so "am I in a checkout" answers yes, but it
has no upstream branch for a default range to resolve against. A detector with
a commit-range plane reads this to skip that plane for a fixture while keeping
it mandatory in CI — without it the detector either dies on the missing ref or
skips the range everywhere, which is a gate that fails open. Nothing is ever
removed from the environment (see the refusal above); this is added.

A `--staged` or `--range` run sets **`FORMWORK_FILES`** to the path of a file
listing, one root-relative path per line, the changed files this rule's scope
admits: the files the engine handed it. A detector whose verdict for a file
depends only on that file can judge those and parse nothing else, which turns
a whole-root scan per commit into a scan of the commit. An empty listing is an
empty file, never an unset variable. A whole-tree run sets nothing, so the
detector judges the root there; that run is the backstop every changeset skip
names. A detector that ignores the variable behaves exactly as before.

Isolation arrives **with** the migration, not ahead of it. A rule still naming
paths relative to its caller is asking for the arm-inside-the-repository
layout, and its detector commonly resolves a repo-resident helper by walking up
out of the arm; severing that before the rule can be told which tree to read
breaks a working fixture for no gain. Adopt a token and the rule gets a tree of
its own. Declarative rules are never copied — they cannot ask git anything.

`formwork lint`'s `command-trigger-armable` check reports a `when.paths_changed`
that cannot intersect the rule's own `scope` — a gate that can never fire, in
any mode, on any commit.

```yaml
- id: dart-analyzes-clean
  type: command
  scope:
    include: ["lib/**/*.dart", "test/**/*.dart"]
  params:
    cmd: ["dart", "analyze", "--fatal-infos", "{{root}}"]
    when:
      paths_changed: ["lib/**/*.dart", "test/**/*.dart"]
    expect:
      exit: 0
      output_forbid: '(?i)\bwarning\b'
```

#### `git-diff`
Judges a diff rather than a tree. `range` is required and is passed to git as
written; `forbid_added` and `forbid_removed` are regexes over the CONTENT of a
changed line — the leading `+`/`-` is stripped before matching, so anchor with
`^` for the start of the line itself. At least one of the two is required.

This rule does not consume the scan, but `scope.include` is still required of
every rule, so give it one: an empty scope is a config error, not a rule that
runs over everything.

```yaml
- id: no-new-vendored-binaries
  type: git-diff
  scope:
    include: ["**"]
  params:
    range: origin/main..HEAD
    forbid_added: '^\s*//go:embed .*\.(?:so|dylib|dll)$'
    forbid_removed: '^\s*func TestExitCodeContract\('
```

---

## Preprocessors

17 registered preprocessors. Declared per rule as `preprocess:`, computed once
per file and cached, so several rules sharing a variant pay for it once.

| name | what the rule sees |
|---|---|
| `raw` | the file unchanged (default) |
| `decomment-go` | Go source with comments removed |
| `strings-only-go` | only Go string-literal contents |
| `decomment-destring-go` | Go with both comments and string contents removed |
| `comments-only-go` | only Go comments |
| `decomment-sh` | shell with comments removed |
| `destring-sh` | shell with string contents removed |
| `destring-decomment-sh` | shell with both removed |
| `strings-only-sh` | only shell string contents |
| `decomment-dart` | Dart with only comments removed; literal text and executable interpolation retained |
| `decomment-rust` | Rust with comments and string/character literal contents removed |
| `decomment-typescript` | TypeScript with comments and quoted/template/regular-expression literal contents removed; template interpolation retained |
| `code-only-dart` | Dart with comments and string contents removed |
| `comments-only-dart` | only Dart comments |
| `comments-only-sql` | only SQL comments |
| `comments-only-awk` | only awk comments |
| `qualify-proto-go-alias` | proto with top-level `message Name {` rewritten to `message alias.Name {` using the `go_package` `;alias` |

Choosing one is usually about **where a false positive comes from**. A rule
banning a token in code wants `decomment-go`, so a comment mentioning the token
does not trip it. A rule about what comments claim wants `comments-only-go`.

Note the direction: a `*-only-*` variant blanks everything else, so a rule
reading inside a Dart string literal cannot fire under `code-only-dart`.
For Dart rules that must retain executable `${...}` interpolation, use
`decomment-dart`. It tracks nested interpolation, raw/single/double/triple
strings and nested block comments, and removes actual comments inside
interpolation too. Literal text is deliberately retained; this is not a
code-only projection. `decomment-go` implements Go quoting, not Dart quoting.

For Rust, `decomment-rust` blanks line and nested block comments, including doc
comments, and also blanks ordinary/raw string and character literal contents.
It understands arbitrary raw-string `#` delimiters, byte and C strings, escapes,
and the distinction between character literals and lifetimes. Delimiters and
CR/LF positions are retained, so forbidden-pattern rules do not fire on prose
or literal text and findings keep their original lines.

For TypeScript, `decomment-typescript` blanks line and block comments and the
contents of single/double-quoted strings, template literals, and regular
expressions. Template `${...}` interpolation remains executable code, including
nested templates and comments inside the expression. Regex escapes and
character classes are recognized, and division is not mistaken for a regex.
Delimiters and CR/LF positions are retained.

---

## Exemptions

There is no exemption channel inside a rule's evaluation. No comment, marker,
allowlist or path carve-out forgives a finding: a file the rule covers is
judged, and every error-severity finding fails the run. The `except:` block is
refused at load (exit 2), whichever of its former keys (`paths`, `marker`,
`allowlist`) it carries.

What remains is scope itself — `scope.include`, `scope.exclude`,
`scope.not_declaring` and the repository's generated-output definition — and
every subtraction is enumerated by `formwork lint`'s escape-hatch census, so
none is silent. `scope.not_declaring` reports, per marker, how many home
declarations it removed and how many of those the rule would have fired inside,
so a marker protecting nothing reads `0 would fire` rather than printing like a
live one.

### Generated output

```yaml
generated:
  - {marker: 'Code generated by protoc-gen-go. DO NOT EDIT.', proven_by: [proto-regen-fresh]}
  - {marker: 'GENERATED CODE - DO NOT MODIFY BY HAND', proven_by: [dart-codegen-fresh]}
```

A rule about hand-written code does not judge what a generator wrote; the
generator's output is right when it reproduces from its input. The repository
declares each generator's header once, here, instead of every rule carrying its
own list of output globs. A file is generated when a declared marker appears in
its LEADING comment block (the lines before its first line that is neither
blank nor a comment); a marker in a string, or in a comment after code,
declares nothing. Generated files are outside every rule that does not declare
`scope.generated: true`.

`proven_by` is required and names the rules that prove a file carrying the
header reproduces from its generator. That proof is what keeps the header from
being a self-granted exemption: a hand-written file that copies it fails the
freshness gate, because regenerating does not produce it. `formwork lint`'s
`generated-definition` check fails a proven_by id that names no rule in the
corpus, a proving rule no CI lane selects, and a marker no scanned file
carries, and the census counts each marker's files on every run. A missing
proving rule is a lint finding rather than a load error so that a pruned corpus
— one rule and its fixtures beside the repository's `formwork.yaml` — still
loads.

### Test code and production subjects (0.15)

```yaml
tests:
  - '**/*_test.go'
  - 'packages/*/test/**'
```

Every rule reads tests by default: a test is code. `tests:` declares the
repository's test code once, by path, the way its toolchains define it (`go
build` leaves `*_test.go` out). A rule whose subject only production code can
have — a production import of a testing package, reflection in shipped code, a
request message no production handler consumes — says so:

```yaml
scope:
  include: ['**/*.go']
  subject: production
```

A production subject reads no file `tests:` names; `subject: all` (the
default) reads everything its include reaches. This replaces a per-rule
`scope.exclude` of test globs, which could not be told from an exclude that
forgives a violation. The census prints, for each production-subject rule, how
many test files its subject leaves out, and `formwork lint` refuses a
production subject that leaves out none. A production subject with no `tests:`
definition is refused at load.

---

## Lanes and file-set modes

### Lanes

Named selectors over rules, declared in `formwork.yaml`:

```yaml
lanes:
  pre-commit:
    tags: [fast]      # select by rule tag
    cost: fast        # fast | range | tree | heavy — exact match on the rule's class
    ci: false
  ci:
    all: true
    ci: true
```

`formwork check --lane <name>` runs only that lane. `formwork lint` reports a
lane selecting **zero** rules, and a rule reachable by no CI lane.

Lanes do not select rules for `check-content`, in either single-path or batch
mode. Cost classes likewise do not determine eligibility there: only the
path-aware `ContentOnly` opt-in and the explicit tree-context deferrals below
apply. `check-content` has no `--lane` or `--cost-max` flag.

### File-set modes

| invocation | what is scanned |
|---|---|
| `formwork check` | the whole tree |
| `formwork check --staged` | the staged changeset |
| `formwork check --range A..B` | the changeset in that range |

Both changeset modes intersect git's answer with the scan, and a path git names
that the scan did not produce is **refused** rather than skipped. Whole-tree
invariant rules (`where: same-dir`, `set-relation`, `baseline`) still evaluate
over the tracked tree in changeset modes, because a verdict about the
repository cannot be reached from a diff.

**A rule whose inputs the changeset never reached is not run.** Two kinds of
rule judge more than the changed files: a whole-tree invariant, and a
forbidden-pattern `census`, whose detector reads the whole root. In a changeset
mode each runs only when the changeset adds, edits, deletes or renames a path
its scope admits, or a path under `.formwork/`, where every rule definition
lives. Otherwise its verdict cannot have moved,
so the rule is named in the scan block's `rules_not_run` on the `changeset`
channel, and it is neither rendered as `OK` nor counted as passed. `baseline`
always runs, because its baseline file is an input no scope names. The
whole-tree `check` never gates on a changeset and judges every rule.

`--range` is **one string, tokenized shell-style** — not a list of arguments.
It carries the revisions and, optionally, a `-- <pathspec>` tail, and formwork
splits it into git arguments on unquoted whitespace, honouring `'…'`, `"…"` and
a backslash escape.

**A pathspec containing a space must therefore be quoted.** Unquoted, it splits
into two pathspecs, git matches neither and exits 0 with an empty set — every
per-file rule then sees zero files and the gate passes over an unscanned
changeset. Quoting is the resolution rather than refusal because a tail of
several space-free pathspecs is a supported shape, and is indistinguishable
from one spaced name until the operator quotes it. An unclosed quote or a
dangling escape is **exit 2**, never a guess at what was meant.

```sh
formwork check --range "origin/main..HEAD -- 'docs/design notes'"
```

What this does not make loud is a pathspec that matches nothing: that is git's
honest answer to a legitimate question — scoping a range to a subdirectory that
did not change — and there is no universe to test an arbitrary range's pathspec
against.

`formwork scope` selects a changeset with the same two flags and no
whole-tree mode; its modes are tabled under
[Introspection](#formwork-scope-file-set-modes).

### Scheduling: `--durations`

Phase 2 dispatches its pools **longest-first**. When one rule spans most of a
run, the order the pool starts its rules in decides whether that rule begins at
t+0 or after the cheap ones ahead of it have drained a pool's worth of slots —
and the corpus does not declare its rules in cost order, because nothing asks
it to.

Two things rank a pool, in this order:

1. **A previous run's measured durations**, supplied with
   `check --durations <report>`. The report is one a `check -format json`
   whole-tree run wrote: it already carries a `durations` object (rule id →
   milliseconds), so a CI job can hand the next run its predecessor's report and
   keep no state of its own. A rule the report does not name is *unknown*, not
   fast — it is dispatched after every measured rule rather than ranked against
   them at zero.
2. **The declared `cost:` class**, heaviest first (`heavy` > `tree` > `range` >
   `fast`) — the same ranking `--cost-max` filters by. This needs no previous
   run and is what applies when no report is supplied.

Rules that neither key separates are dispatched exactly as they are declared.

```sh
formwork check -format json > guardrails.json          # run 1 writes the timings
formwork check --durations guardrails.json             # run 2 schedules from them
```

**Ordering is never a verdict.** It cannot change which findings a run reports
(findings are sorted before they are rendered), which engine error it reports
(that is selected by declaration order, not by which rule failed first), or
which rules run. A stale, partial or absent report is therefore always safe —
the worst a wrong duration can do is spend the window in the order the engine
would otherwise have chosen. A rule that depended on dispatch order would
already be broken under the existing pool, and still is.

The flag is refused (exit 2), never ignored, when it cannot be honoured: an
unreadable or unparseable report, a report carrying no `durations` object (a
`human`/`github` report, or one from a `--staged`/`--range` run, which collect
no timings), or the flag combined with `--staged`/`--range`.

### Cost: wall vs CPU

A whole-tree `check --format json` report measures two different things, both in
milliseconds. `durations` is wall time and remains the scheduling hint described
above. `cpu_durations` has exactly the same rule-id keys and is the cost figure:
each rule's user+system CPU on its evaluation threads, plus the metered
goroutines and waited-for child processes it started. `cpu_total` is user+system
CPU for the whole process across the engine run, including waited-for children.

`cpu_total` is at least the sum of `cpu_durations`. The residual is real work no
single rule owns: background garbage collection, git preflights and git-diff
children, and `os/exec` output-copy goroutines. Both per-rule CPU and the total
are lower bounds. In particular, a detached grandchild that the command does not
wait for is charged
to neither figure. CPU time is less sensitive to runner contention than wall
time, not perfectly invariant under every workload.

These fields are observability only: they never change a finding or an exit
code. Platforms without thread/process CPU clocks omit both CPU fields.
`--staged` and `--range` reports omit them just as they omit `durations`.

### Sharding: `--shard K/N`

`check --shard K/N` runs shard K of N of the rules the lane selected, so one
whole-corpus sweep can be spread over N machines — a CI matrix of N jobs, each
passing its own K and the same N.

```sh
formwork check --lane ci --shard 2/4 --durations prior.json -format json > shard-2.json
```

**Every rule id is in exactly one shard.** The partition is computed from the
selected rules, the `--durations` report when one is given, and N — nothing
else — so the N jobs agree on it without talking to each other. Ids are placed
heaviest first (measured duration, then declared `cost:`) onto the least-loaded
shard. Rules that share an id stay together. A rule the report does not name is
weighed at the report's smallest positive duration rather than at zero.

The shard is taken after `--lane` and before `--skip-escapes`/`--cost-max`: a
rule a cost filter drops is still assigned, and named in `rules_not_run`.

A sharded report is a part, and says so. The human and GitHub headlines read
`shard K/N (M of the selected rule id(s); …)`, and the JSON report carries
`scan.shard`: `{"index": K, "count": N, "rules": [<every id assigned, sorted>]}`.
Merging the N reports is the caller's job; the id lists are what let a merge
refuse a rule that appears twice or not at all. An unsharded report omits the
field and is byte-identical to before.

Refused with exit 2: a spec that is not canonical `K/N` with `1 <= K <= N`
(`0/4`, `5/4`, `01/4`, an empty value), and a shard the partition leaves empty
(more shards than selected rule ids).

#### Pinning a lane to one shard: `--shard-pin LANE=K`

Some rules need a toolchain that only one matrix job should pay to install — a
language SDK, a resolved package workspace. `--shard-pin LANE=K` places every
selected rule that lane `LANE` selects on shard K, so that job is the only one
that needs the toolchain:

```sh
formwork check --lane ci --shard 2/8 --shard-pin dart=1 --durations prior.json -format json > shard-2.json
```

The pinned ids are placed first and count toward shard K's load; the rest are
then placed heaviest first exactly as without a pin, so the other shards absorb
the work the pinned shard is already carrying. The partition is still a pure
function of its inputs — now (rules, `--durations`, N, pins) — so **every shard
job must pass the same pins**, and the union of the N shards is still the whole
selection, each id exactly once. The flag repeats, one pin per lane. The report
is unchanged: `scan.shard.rules` already names what each shard ran.

Refused with exit 2, never dropped: a pin without `--shard`; a spec that is not
`LANE=K` with K canonical; K greater than N; an unknown lane, or one lane named
twice; a lane that selects none of the selected rules (the job that set up for
them would set up for nothing); and an id two pins place on different shards.

#### Shards of different sizes: `--shard-capacity C1,...,CN`

When the matrix jobs run on runners of different sizes, an even split of the
measured work leaves the wide runners idle while the narrow ones finish.
`--shard-capacity` gives each of the N shards a relative capacity, for example
each job's vCPU:

```sh
formwork check --lane ci --shard 4/6 --durations prior.json --shard-capacity 8,8,8,4,4,4 -format json > shard-4.json
```

Each id, heaviest first, goes to the shard where its load plus the id, divided
by that shard's capacity, is lowest. Ties go to the shard with fewer ids, then
to the lower index. Pinned ids are placed first and count toward their shard's
load. Equal capacities give exactly the partition without the flag. The list is
part of the partition, so **every shard job must pass the same list**. The
report is unchanged.

Refused with exit 2: the flag without `--shard`; the flag without
`--durations`, since every load is then zero; a list whose length is not N;
the flag given twice; and a capacity that is not a canonical positive integer
up to 1024.

---

## Single-content checks

```sh
formwork check-content [-C <root>] --path <file> [--all-findings] < <file>
```

This evaluates the **complete stdin bytes** as one file under the configuration
at `-C`; it never substitutes the target path's disk contents. Empty stdin is
valid empty content. `--path` is required, positional operands are refused, and
stdin/flag/config/engine failures are exit 2. The path uses `rules-for`
normalization and walk-reachability rules: an intended file that does not exist
yet is valid, a directory or out-of-root path is exit 2, and an ignored or
nonregular path produces `status: "not_scanned"` rather than a clean evaluated
result. `scan.ignore` and `scan.gitignore` retain their ordinary meaning.

The ordinary engine runs over one `scan.NewMemFile` with one worker, so
preprocessors, finding ordering, cures, and analyzer errors are unchanged.
There is no second matcher, daemon, MCP server, or replay store.

### Eligible and deferred rules

Eligibility is an explicit, path-aware checker opt-in, not `cost: fast`. The
current file-local families are:

- `binary-content`, `file-naming`, `file-size`, `ordering`, and
  `forbidden-pattern` without census or credentials;
- `go/expected-derives-from-actual`, `go/func-line-budget`,
  `go/call-confined-to-func-name`, and `go/guard-precedes-call`;
- `dart/ref-after-await`, `dart/numeric-field-validated`, and
  `dart/gate-reads-are-listened`;
- `sql/parses`, `sql/statement-predicate`, `sql/locking-select-order`, and
  `sql/locking-target` **only for `.sql` paths**, with the analyzers'
  case-insensitive extension classification (`.SQL`, `.Sql`, and so on). On
  `.go` these rules defer: their extraction can read siblings, package
  constants, and templates.

Every `Finalizer`/`ErrFinalizer` is deferred, including a wrapped finalizer, as
are whole-tree/cross-file rules, `scope.not_declaring`, generated-only
scopes, external commands, git-diff, census/credential forms, and other tree
readers. Unknown checkers default to ineligible. Running only a finalizing
rule's per-file half would not be its full-check verdict.

A `scope.min_files` floor does not defer a rule. The floor counts the paths the
scope selects and is checked outside the rule's own evaluation, and one file's
content cannot change which paths a scope selects. The rest of the rule decides
whether it is eligible, and `check` still reports the floor.

`not_evaluated` gives each applicable but unevaluated rule a stable reason.
Rules the path scope does not select are counted in `out_of_scope` without
per-rule entries, and a `not_scanned` result carries its path attribution rather
than enumerating the whole corpus:

| reason | meaning | counted as |
|---|---|---|
| `generated_excluded` | declared generated content is outside an ordinary rule's scope | `out_of_scope` |
| `scope_not_declaring` | holder counting/masking needs tree context | `deferred` |
| `generated_only_scope` | generated-only evaluation depends on repository proof context | `deferred` |
| `finalizer` | any finalization phase exists, even behind a wrapper | `deferred` |
| `whole_tree_invariant` | the verdict is not file-local | `deferred` |
| `content_only_not_supported` | the checker has no path-specific opt-in | `deferred` |

### JSON contract (schema 1)

Stdout is one object with these fields:

- `schema_version` (`1`), `engine_version`, normalized `path`, and `status`.
- `corpus_hash`: `sha256:` followed by the digest of the exact loaded
  `formwork.yaml`, embedded-library, and local rule bytes, including library
  files later overridden locally. `content_hash` is the same digest form over
  the exact stdin bytes.
- `coverage`: `rules_total`, `in_scope`, `eligible`, `evaluated`, `deferred`,
  and `out_of_scope`. `evaluated_rule_ids` lists the eligible rules actually
  handed to the engine. `not_evaluated` contains `{rule, reason}` entries as
  above.
- `findings`: `{rule, severity, path, line, message, cure, explain}` entries.
  `explain` is `formwork explain <rule-id>`. Empty cures and line zero remain
  explicit. `findings_total` counts all engine findings and
  `findings_omitted` counts those beyond the default first three.
  `--all-findings` returns the complete array over the same evaluation.
- `replay_handle`: a deterministic SHA-256 fingerprint of the
  schema/engine/corpus/path/content identity and reachability classification.
  A `not_scanned` result's deciding channel and glob/gitignore rule are included,
  so a findings result and a newly ignored or nonregular path cannot share a
  handle. It does not identify stored server state. `elapsed_ms` is
  observational and is not part of that identity.
- `not_scanned`, when applicable, carries the same attribution shape as
  `rules-for` (`by`, relevant glob/gitignore rule and reason, and any external
  tool rules that may re-scan independently).

`evaluated_rule_ids`, `not_evaluated`, and `findings` are always arrays, never
`null`. `status` is `clean` (eligible rules evaluated with no findings),
`findings` (including warn-only findings), `no_eligible_rules`, or
`not_scanned`. There is intentionally no `rules_passed` field: zero eligible
rules cannot become a vacuous pass count.

Exit 0 means no error-severity findings among eligible rules, exit 1 means at
least one, and exit 2 means input/config/engine failure. Severity is evaluated
before output truncation, so an omitted error still exits 1. Any single-content
result — including `clean` — is only a verdict about the supplied bytes and the
eligible rule set, never a whole-repository green.

### Batch mode

```sh
formwork check-content [-C <root>] --batch [--all-findings] < records.jsonl
```

Each stdin line is one JSON object with required `path` and `content` fields;
`content` may be `""`. Unknown fields, missing/null fields, malformed or blank
lines, and multiple JSON values on one line are exit 2. `--path` and `--batch`
are mutually exclusive. An empty batch is exit 2 rather than a vacuous pass.

Output is newline-delimited JSON: one compact object with the exact schema above
per input record, in input order. Configuration is loaded once for the whole
invocation. Every record independently normalizes its path, checks reachability,
plans generated/scope eligibility, and runs the singleton evaluator. Content
hashes and replay handles are independent, `not_scanned` affects only its own
record, and finalizer/cross-file rules never run. `--all-findings` applies per
record.

Results are emitted only after every record has evaluated successfully, so a
later malformed record or engine error cannot leave a partial batch looking
complete. JSON write errors are exit 2. The aggregate exit is 1 if any record
has an error-severity finding, 0 otherwise, and 2 for input/config/engine/output
failure. No batch-wide status replaces each record's `status` and `coverage`.

### Resident server

```sh
formwork check-content [-C <root>] --server <dir> (--path P | --batch) [--all-findings]
formwork serve --socket <path> [--idle <duration>] [-C <root>]
```

A hook that checks one file per edit pays for loading and compiling the whole
corpus on every call. With `--server <dir>`, `check-content` asks a resident
server instead. The socket is `<dir>/formwork-<version>-<root hash>.sock`, so
two engine versions or two roots never share a corpus. When no server answers,
the call evaluates locally as it would without the flag, and a server is started
in the background for the next call. Its stdout, stderr and exit code are the
local ones either way.

`serve --socket` keeps one compiled corpus for `-C <root>`, reloads it on the
same `.formwork` filesystem events as `serve --mcp`, and answers each connection
as one `check-content --batch` run. A second server for a socket another holds
exits 0. The socket is mode 0600, under a directory created 0700. The server
exits after `--idle` without a request (default 15m) once every answer in flight
is written. A request whose root or version differs from the server's is
refused, and the client evaluates locally. The connection protocol between a
client and the server it started is internal to one engine version and is not
API.

### MCP `check_file`

```sh
formwork serve --mcp [-C <root>]
```

This serves the Model Context Protocol over stdin/stdout using the official MCP
Go SDK. It exposes one tool, `check_file`, with a required `path` and optional
`content`. Supplied content is the complete candidate file, including `""`, and
wins over disk. Omitted content reads the on-disk file after path normalization;
a missing file is a tool error. Nonregular paths return `not_scanned` without
following them outside the repository.

The structured result is the same schema-1 document as `check-content`, with all
findings included. A short text summary accompanies it for clients that do not
consume structured content. Findings are ordinary tool results; malformed input,
configuration failures, read failures, and engine failures are tool errors.
Input is decoded and validated by the SDK. The server deliberately emits no
output schema and does not serialize a second full JSON copy into text content.

The compiled corpus is reused between calls. Filesystem write, create, remove,
and rename events under `.formwork` invalidate it; a watcher failure disables
reuse and every call goes through the strict loader. Thus performance does not
depend on file mtimes or on retaining stale rules after an edit.

---

## Introspection

Four commands answer questions **about** a configuration instead of judging a
tree: `list` and `explain` enumerate what is declared, `rules-for` says what
governs a path before it is edited, and `scope` classifies a file set for a CI
router.

Every one takes `-format human|json`, and the flag goes **before** the
operands — Go's flag parsing stops at the first positional argument, so
`formwork list -format json rules` is the working spelling and `formwork list
rules -format json` is exit 2. An unknown id, kind, format, or an out-of-root
path is exit 2 — an empty answer to a wrong question would be a guidance
fail-open.

```sh
formwork list [-format human|json] rules|lanes|types|preprocessors  # enumerate
formwork explain [-format human|json] <rule-id>                     # one rule in full
formwork rules-for [-format human|json] <path>...                   # what governs these paths
formwork scope [-format human|json] <path>...                       # docs | governance | runtime
formwork scope [-format human|json] [--staged | --range A..B]       # the same, for a changeset
```

`list types` and `list preprocessors` read the registries, so a pinned binary
cannot misreport its own vocabulary — which is why they, and not this document,
are the authority.

Every `-format json` answer is one object, and a list is a named member of it:
`list rules` answers `rules`, `list lanes` answers `lanes`, `list types` and
`list preprocessors` answer `types` and `preprocessors`, and `rules-for`
answers `paths`, one entry per asked path in the order asked. A consumer
decodes the answer as one declared document; nothing it reads is a bare
top-level array.

`TestReferenceManualIntrospectionCommandsTakeTheFormatFlag` (in `internal/meta`)
runs each of these lines against the binary, so the two promises above are
executable rather than asserted.

### `formwork scope` file-set modes

Two questions, and the operand decides which. Given paths, scope classifies
**those paths** — the form a CI router uses for a file it already knows changed.
Given none, it classifies a **changeset**, selected the way `check` selects one:

| invocation | what is classified |
|---|---|
| `formwork scope <path>...` | the named paths (which need not exist yet) |
| `formwork scope` | the staged changeset |
| `formwork scope --staged` | the staged changeset |
| `formwork scope --range A..B` | the changeset in that range |

There is no whole-tree mode: scope classifies a change, and a repository is not
a change. The two questions are mutually exclusive — a path operand together
with `--staged` or `--range` is exit 2, and so is a flag written *after* a path,
because flag parsing has already stopped there and the flag would otherwise be
discarded silently.

Output is one `class=` line plus one `<language>_changed=` line per declared
language, or the same under `class` and `languages` in JSON:

```sh
$ formwork scope docs/adr/0001.md
class=docs
go_changed=false
dart_changed=false

$ formwork scope -format json --range origin/main..HEAD
{
  "class": "runtime",
  "languages": { "dart": false, "go": true }
}
```

**scope is fail-closed, and says which answers were assumed.** In the changeset
modes a git error or an empty changeset yields `class=runtime` with every
language flagged changed, at exit 0 — the classifier informs gating, it does not
itself gate, and the costs are not symmetric: a wasted runtime lane is minutes,
a skipped one is a hole. That is an **assumed** classification rather than a
computed one, and it is announced on stderr and carried in JSON as an `assumed`
key, absent when the class was computed. A router that cannot tell the two apart
will eventually skip a lane it owed. Path operands are never assumed: they name
their own file set, so there is no git call to fail and nothing to assume
around.

---

## Self-testing, hooks, and version

These act on a repository rather than answering questions about it, and none of
them takes `-format`. `formwork check` is the command with a machine format
(`-format human|json|github`); its exit codes are the contract at the top of
this page.

```sh
formwork test                    # every rule against its fixtures
formwork lint                    # self-integrity checks
formwork hooks install|verify    # git hook shims
formwork version                 # the stamped release version
```

`test` and `lint` both take `--rule <id>`, which runs one rule's fixtures or one
rule's checks and is fail-closed on an unknown id. `test` accepts several: repeat
the flag (`--rule a --rule b`) or comma-separate (`--rule a,b`); repeats are run
once, and a single unknown id among known ones is exit 2 with nothing run, one
`no rule matches --rule "<id>"` line per unknown id. `lint --rule` takes one id.

`test --rule` with only empty segments (`--rule ""`, `--rule ","`,
`--rule " , "`) selects nothing, so every rule runs, the same as omitting the
flag. An empty occurrence alongside real ids (`--rule a --rule ""`) does not
widen the selection. A caller that builds the list from a variable should guard
against an empty value if it means "test nothing".

`test --format human|json` (default `human`; anything else is exit 2, and `github`
is not a `test` format). `json` writes one object to stdout with a trailing
newline and the same exit code as `human` (0 pass, 1 a rule failed, 2 error); on
exit 2 nothing is written to stdout. Shape:

```json
{"version": 1,
 "rules": [{"rule": "id", "status": "ok|fail|skip", "reason": "…",
            "arms": [{"arm": "fire-1", "kind": "fire|pass",
                      "path": ".formwork/fixtures/id/fire-1",
                      "ok": true, "problems": ["fire-1: …"]},
                     {"arm": "pass-1", "kind": "pass", "ok": true,
                      "vacuity": "judged|vacuous|blind|not-judged",
                      "vacuity_reason": "…"}]}],
 "summary": {"rules": 2, "rules_passed": 1, "fixtures": 4}}
```

**Pass fixtures are judged for vacuity, and a vacuous one fails.** A pass
fixture is green by definition, so green alone proves nothing. For every pass
arm that otherwise passes, `test` asks whether it could ever have failed the
rule, and two answers fail the arm (so the rule, so exit 1) with a problem line
`pass-1: <CODE>: <reason>`:

- `PASS-FIXTURE-VACUOUS` — the rule reaches no file of the fixture AND, with a
  scope that subtracts nothing, would have judged nothing in it. A fixture
  that parks a real violation at an excluded path is not vacuous: it holds the
  exclusion in place. Fix by adding an in-scope file the rule judges and passes,
  or by parking a real violation at the excluded path.
- `PASS-FIXTURE-BLIND` — `go/call-confined-to-func-name` and
  `go/guard-precedes-call` only: the fixture is reached but holds no occurrence
  of the `symbol` / `sink` the rule is anchored on, even with `allowed_func` /
  `guard` defeated. A total ban (`allowed_func` admitting no real name) and a
  `guard-precedes-call` fixture that asserts its `funcs` filter are not blind.

A rule that is neither is `judged`. Rules outside the verdicts' reach — every
cost class other than fast, i.e. `command`, `git-diff` and the like — are
`not-judged`: never failed, never silent. An OK rule with such pass arms prints
`[<rule>] OK — N fixture(s), K pass fixture(s) not vacuity-judged (<reason>)`.
In JSON, `vacuity` (and `vacuity_reason` unless `judged`) appears on pass arms
only, and is omitted on a pass arm that already failed for another reason. A
probe that cannot run (an unreadable or empty anchor param) is exit 2.

`version` bumps on any breaking change to this shape. `rules` is sorted by id and
`arms` by arm name; `arms` is `[]`, never `null`. `status` is `skip` for a rule
with no fixtures and `reason` says why; an orphan fixture dir (matching no rule
id) is a `fail` with a `reason` and no arms. `problems` (omitted when the arm is
fine) are the strings the human output prints, arm-name prefix included.
`summary` mirrors the human summary line: `rules` and `rules_passed` exclude
skipped rules, and `fixtures` is the number of arms run. `hooks install` refuses
rather than taking over hook wiring that is already there; `hooks verify` judges
the installed shims and writes nothing.
