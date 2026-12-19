# The golangci-lint plugin

gosloplint is a golangci-lint
[module plugin](https://golangci-lint.run/docs/plugins/module-plugins/) named
`gosloplint`: `golangci-lint custom` builds a golangci-lint binary with it
compiled in, and `.golangci.yml` enables it like any other linter.

1. Add a `.custom-gcl.yml` next to your `.golangci.yml`. Its top-level
   `version` is the golangci-lint release to build; the plugin's `version`
   must be a released gosloplint tag.

   ```yaml
   version: v2.12.2
   name: custom-gcl
   plugins:
     - module: github.com/chrisrob11/gosloplint
       import: github.com/chrisrob11/gosloplint/plugin
       version: v0.14.0
   ```

2. Build the binary (it needs Go and git, and writes `./custom-gcl`):

   ```sh
   golangci-lint custom
   ```

3. Enable the plugin in `.golangci.yml`:

   ```yaml
   version: "2"
   linters:
     enable:
       - gosloplint
     settings:
       custom:
         gosloplint:
           type: module
           description: Reports AI slop that compiles and passes its tests.
           settings:
             # A file written by gosloplint baseline; see baseline.md.
             # Default: none.
             baseline: gosloplint-baseline.json
             # Analyzers to turn off, by name. Default: none, so all of them run.
             disable: [testhelper]
             cannotfail:
               # Checks to turn off, and off-by-default checks to turn on.
               disable: [dead-err]
               enable: [empty-loop]
               # Functions that fail a test without being passed one.
               assert-funcs: [example.com/app/testkit.Expect]
             comment:
               # Checks to turn off: length, field, inline, body, narrates, density.
               disable: [density]
               # Per-kind block limits, in lines; an unset kind keeps its
               # default (package 60, file 20, type 10, func 8, field 4,
               # value 8, inline 3).
               limits: {func: 12, inline: 4}
               density: 25            # percent; default 20
               density-min-lines: 200 # default 100
             ctxthread:
               # Check another capability instead of context.Context; see
               # analyzers/ctxthread.md. Default: none, so context.Context.
               capability: example.com/app/db.Tx
               openers: [example.com/app/db.DB.Transact]
               nested-only: true # default false
             decodeindex:
               # Decoders whose result is read by position; default [Unpack].
               decoders: [Unpack, example.com/app/keys.Decode]
             dupl:
               min-nodes: 80      # default 60
               min-statements: 3  # default 1
               tests: true        # default false
               # Import path patterns or file name globs not read.
               exempt: [example.com/app/internal/gen/..., "*_cases.go"]
             emptyid:
               # Final name words that mark an ID; replaces the default
               # [id, ids, key, keys, name]. Each entry is one name word.
               suffixes: [id, ids, key, keys, name, ref]
             errorigin:
               # Directories where errors may originate. Default: none, so
               # errorigin reports nothing.
               allow: [internal/errs/...]
             errtemplate:
               # The templated error constructor. Default: none, so
               # errtemplate reports nothing. The rest are its defaults
               # except optional and reserved.
               ctor: example.com/app/errcode.Table.New
               code-arg: 0
               field: Message
               placeholder: '\{([A-Za-z_][A-Za-z0-9_]*)(?::[A-Za-z0-9_]+)?\}'
               optional: "[]"     # default none
               reserved: [op, err] # default none
               attrs: [log/slog.String, log/slog.Int, log/slog.Any]
             fileplace:
               # Rules to turn off, and off-by-default rules to turn on.
               disable: [tiny]
               enable: [typefile]
               tiny-lines: 30    # default 40
               long-lines: 2000  # default 1500
               # Replaces the default grab-bag name parts.
               grab-bag: [util, utils, helpers, misc]
               # Per rule, import path patterns or file name globs it skips.
               exempt:
                 testname: [example.com/app/internal/e2e/...]
                 receiver: ["*_gen.go"]
             loopwait:
               # Methods that start a read, and that wait on one; default
               # [Get] and [Get, MustGet].
               create: [Get, Load]
               resolve: [Get, MustGet, Await]
             narration:
               # Checks to turn off: history, warnsign, restate, hedge, temporary, uncertain.
               disable: [warnsign]
             oneowner:
               # Decisions and the directories that own them. Default: none,
               # so oneowner reports nothing.
               rules:
                 - type: example.com/app/errs.Code
                   owners: [internal/errs/...]
                 - ints: [1007, 1020]
                   subject: code
                   owners: [internal/store/...]
             steer:
               # Checks to turn off: returns-any (with returns-any-shape
               # and returns-any-pairs), returns-interface,
               # returns-one-concrete, sole-implementation, typed-nil,
               # unguarded-recursion, twin-wrapper, alias.
               disable: [returns-interface]
               # Packages unguarded-recursion reads; default none.
               recursion-packages: [example.com/app/parse/...]
             vocab:
               # Banned words; a word may have parts ("legacy client") and
               # a replacement the finding suggests (old=new).
               # Default: none, so vocab reports nothing.
               words: [legacy client, TableID=RelationID]
               # What is read: idents, literals (struct tags included),
               # comments. Default: [idents].
               scope: [idents, literals, comments]
   ```

4. Run it in place of `golangci-lint`:

   ```sh
   ./custom-gcl run ./...
   ```

Every finding is reported under the `gosloplint` linter, its message
prefixed with the analyzer's name, and for cannotfail, steer, comment,
fileplace and narration, with the check's. Every setting is optional, and a zero number means its
default. A missing or malformed baseline file, a misspelt or unknown field,
an unknown analyzer, check or rule, a malformed directory glob, capability,
constructor or decision rule, a
blank word, a suffix of more than one word (`user_id`), a negative or
out-of-range number, a malformed exemption pattern, and settings for a
disabled analyzer are errors when golangci-lint loads the configuration, not
silently ignored.

[`example/`](../example) is a working setup that builds against this checkout;
`make plugin-e2e` builds it and checks its findings against
`example/want.txt`.
