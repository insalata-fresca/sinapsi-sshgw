# Rattle Corridor Stage 1 Specification

Version: 1.2 (FROZEN). Factory Goal `rattle-corridor-stage1-benchmark`, Task `T1-SPEC`.

## 1. Purpose and conventions

This specification defines a pure, deterministic filter process with three operations:

1. `EvaluatePathPolicy`: canonicalize an absolute path and decide it against glob rules.
2. `LexCommand`: split a shell command line into pipeline segments of tokens, or refuse it.
3. `AggregatePipelineVerdict`: combine pre-checks, the lexer result and per-segment classifications into one verdict.

Two builder arms implement this document independently and alone. Arm A builds in Rust with tests and fuzzing. Arm B builds in Rattle with compiler-checked proofs. The specification package is this document plus the lowercase table of section 3. No other source, fixture or vector is available to either arm.

Input domain. Stage 1 accepts a wider domain than the reference entry point, which assumes earlier command validation (no control characters, bounded length) and a configured policy. Every byte string within the caps of section 7.3 has a defined result here.

Conventions:

* MUST, MUST NOT and MAY follow RFC 2119.
* Byte values are hexadecimal (`0x2F`). In examples, strings are byte strings: `\n` is `0x0A`, `\t` is `0x09`, `\xHH` is one raw byte.
* `LF` is `0x0A`, `CR` is `0x0D`, `SP` is `0x20`, `TAB` is `0x09`.
* All example paths and globs are synthetic (`/demo/...`). Real rule lists reach the filter only through the wire protocol (section 7).
* Integers on the wire are unsigned big-endian.

## 2. Scope

| Included | Excluded |
| --- | --- |
| Glob matcher with case folding over UTF-16 code units (section 4) | Legacy sanitizer: UTF-16 truncation at 2,000 units, surrogate to U+FFFD replacement, ZWJ handling |
| Path policy: stack canonicalizer, protected rules, safe exemptions, allow, deny, default denylist and override (section 5) | SSH, MCP, HTTP, NATS and all other I/O except the stdin/stdout framing of section 7 |
| Read-surface command lexer, byte-wise over ASCII syntax (section 6) | JSON parsing and encoding |
| Pipeline verdict aggregation with fail-closed pre-checks (section 6.4) | Remote shell semantics, symlinks, working directories, the filesystem |
| | Classification of a single segment (verb tables, subcommands, flags); extraction of path candidates from tokens; recursive-target rules |
| | Write-surface lexing (lists, `&&`, `||`, output redirection tokens) |
| | Input validation outside this document (control characters, lengths in UTF-16 units) |

Canonicalizer bound. The reference contains a second, clean-style canonicalizer that applies only to relative path candidates extracted from command tokens. Candidate extraction is excluded, so Stage 1 defines only the stack canonicalizer of section 5.2 step 4. The two differ observably: the clean-style form maps `/..` to `/`, while the stack canonicalizer refuses it.

## 3. Definitions

**Valid UTF-8.** Well-formed UTF-8 per RFC 3629: shortest form, no surrogate code points (U+D800 to U+DFFF), no value above U+10FFFF.

**Units.** For a valid UTF-8 string `s`, `UNITS(s)` is its UTF-16 encoding: each scalar `c <= 0xFFFF` gives one unit `c`; each scalar `c > 0xFFFF` gives the surrogate pair `0xD800 + ((c-0x10000) >> 10)`, `0xDC00 + ((c-0x10000) & 0x3FF)`.

**Lower.** `LOWER(u)` for one unit `u`:

* `u = 0x0130` (LATIN CAPITAL LETTER I WITH DOT ABOVE): `u` unchanged.
* `u` is a surrogate (`0xD800..0xDFFF`): `u` unchanged.
* `u` is listed in the first column of the lowercase table: the unit in the second column of that row.
* otherwise: `u` unchanged.

The lowercase table is the read-only artifact `docs/rattle-stage1-unicode15-lower.tsv`, shipped beside this document and given to both arms. It has 1,172 rows sorted by ascending first column; each row is `XXXX<TAB>YYYY<LF>` with 4 uppercase hex digits per column. SHA-256: `9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf`. It was generated with Go 1.24.13 (Unicode 15.0.0) as every BMP non-surrogate `u` other than U+0130 for which `unicode.ToLower(u) != u`. An arm MUST verify the checksum before use and MAY embed the table as static data. Examples: `A` to `a`; U+212A KELVIN SIGN to `k`; U+0130 to itself; U+10400 (a surrogate pair) is not folded.

**Key.** `KEY(s)` is `UNITS(s)` with `LOWER` applied to every unit.

**Blank.** A valid UTF-8 string is blank when every scalar is one of: U+0009..U+000D, U+0020, U+0085, U+00A0, U+1680, U+2000..U+200A, U+2028, U+2029, U+202F, U+205F, U+3000. The empty string is blank. U+180E and U+200B are not whitespace.

## 4. Glob matching

A glob is a valid UTF-8 string. Matching works on keys, so both sides are case folded identically.

**Tokenize.** Scan `KEY(glob)` left to right:

| Units at the scan position | Token | Consumes |
| --- | --- | --- |
| `*` `*` | `DSTAR` | 2 units |
| `*` (next unit is not `*`, or end) | `STAR` | 1 unit |
| `?` | `QMARK` | 1 unit |
| any other unit `u` | `LIT(u)` | 1 unit |

So `***` is `DSTAR STAR` and `****` is `DSTAR DSTAR`. The units `[`, `]` and `\` are literals.

**Token languages** over unit sequences:

| Token | Matches |
| --- | --- |
| `LIT(u)` | exactly the one unit `u` |
| `QMARK` | exactly one unit that is not `/` (it MAY be `LF`, or one half of a surrogate pair) |
| `STAR` | any sequence, possibly empty, of units that are not `/` (it MAY contain `LF`) |
| `DSTAR` | any sequence, possibly empty, of units that are not `LF` (it MAY contain `/`) |

**Match.** `MATCH(glob, s)` holds when `K = KEY(s)` satisfies one of:

1. `K` is the concatenation of one sequence from each token's language, in token order;
2. `K` ends with exactly one extra `LF` and `K` without that final unit satisfies rule 1.

Anchoring is total: the whole key must be consumed. `ANY(list, s)` holds when `MATCH(g, s)` holds for some `g` in `list`.

| Glob | Input | Match | Reason |
| --- | --- | --- | --- |
| `/demo/**` | `/demo/a\nb` | no | `DSTAR` never crosses `LF` |
| `/demo/*` | `/demo/a\nb` | yes | `STAR` crosses `LF` |
| `/demo/**` | `/demo/a\n` | yes | one final `LF` is free |
| `/demo/**` | `/demo/a\n\n` | no | only one final `LF` is free |
| `/demo/*` | `/demo/` | yes | `STAR` may be empty |
| `**/x` | `/x` | yes | `DSTAR` may be empty |
| `/demo/?` | `/demo/\xF0\x9F\x98\x80` (U+1F600) | no | two units |
| `/demo/??` | `/demo/\xF0\x9F\x98\x80` | yes | two units |
| `**/*.key` | `/demo/a.\xE2\x84\xAAey` (U+212A) | yes | Kelvin folds to `k` |
| `/i` | `/\xC4\xB0` (U+0130) | no | U+0130 does not fold |
| `/DEMO/A` | `/demo/a` | yes | both sides fold |
| (empty glob) | (empty string) or `\n` | yes | rule 1 or rule 2 |

## 5. Path policy (`EvaluatePathPolicy`)

### 5.1 Inputs

A `Policy` holds six lists, all supplied per request:

| List | Type | Role |
| --- | --- | --- |
| `protected` | globs | secret rules no allowlist can override |
| `safe` | exact keys | exemptions from `protected` |
| `globalDeny` | globs | default denylist, used only when `allow` is empty |
| `globalAllowOverride` | globs | exemptions from the default denylist |
| `allow` | globs | per-server allowlist |
| `deny` | globs | per-server denylist |

Every glob MUST be valid UTF-8. Every `safe` entry MUST consist only of bytes `0x20..0x7E` and MUST NOT contain `A..Z`. Violations yield status `BAD_POLICY` (section 7.2).

### 5.2 Algorithm

`EVAL(p, policy)` for a byte string `p` returns `(verdict, canonical)`. Steps run in order; the first that returns decides.

```
1. if p is empty or p[0] != '/':          return (REFUSED_RELATIVE, "")
2. if p is not valid UTF-8:               return (REFUSED_INVALID_UTF8, "")
3. if p contains a byte in { * ? [ ] }:   return (REFUSED_WILDCARD, "")
4. stack := []
   for each seg in SPLIT(p, '/'):          # split on every 0x2F, keep empty fields
     if seg == "" or seg == ".":           skip
     else if seg == "..":
       if stack is empty:                  return (REFUSED_ESCAPES_ROOT, "")
       pop stack
     else:                                 push seg
5. c := "/" ++ JOIN(stack, "/")
6. if PROT(c) or PROT(p):                  return (DENY_PROTECTED, c)
7. if allow is not empty:
     if not ANY(allow, c):                 return (DENY_NOT_ALLOWLISTED, c)
     if ANY(deny, c):                      return (DENY_RULE, c)
     return (ALLOW, c)
8. if (ANY(globalDeny, c) or ANY(deny, c)) and not ANY(globalAllowOverride, c):
                                           return (DENY_DENYLIST, c)
9. return (ALLOW, c)

PROT(s) := KEY(s) is not equal to any safe entry (read as a sequence of ASCII units)
           and ANY(protected, s)
```

Notes that MUST hold:

* Step 6 checks both the canonical path `c` and the raw input `p`. A raw spelling that touches a protected rule is denied even when canonicalization removes it.
* Step 7 (allowlist mode) does not consult `globalDeny` or `globalAllowOverride`. Only `protected` and `deny` restrict it.
* In step 8 `globalAllowOverride` exempts matches of both `globalDeny` and `deny`.
* `c` keeps every byte of every kept segment, including `LF` and non-ASCII bytes. `c` never ends in `/` unless it is `/`.

### 5.3 Examples

Policy: `protected = ["/demo/dev/**", "**/.demo-keys/**"]`, `safe = ["/demo/dev/null"]`, `globalDeny = ["**/secrets/**"]`, `globalAllowOverride = ["**/app/**/*.conf"]`, `allow = []`, `deny = ["/demo/private/**"]`.

| Input | Verdict | Canonical |
| --- | --- | --- |
| `/demo/dev/null` | `ALLOW` | `/demo/dev/null` |
| `/DEMO/DEV/NULL` | `ALLOW` (key equals the safe entry) | `/DEMO/DEV/NULL` |
| `/demo/dev/null/` | `DENY_PROTECTED` (raw key is not safe) | `/demo/dev/null` |
| `/demo/dev/./null` | `DENY_PROTECTED` (raw key is not safe) | `/demo/dev/null` |
| `/demo/dev/null\n` | `DENY_PROTECTED` | `/demo/dev/null\n` |
| `/demo/x/../.demo-keys/../ok` | `DENY_PROTECTED` (raw) | `/demo/ok` |
| `/demo/secrets/token.txt` | `DENY_DENYLIST` | `/demo/secrets/token.txt` |
| `/demo/secrets/app/a/b.conf` | `ALLOW` (override) | `/demo/secrets/app/a/b.conf` |
| `/a//b/./c/` | `ALLOW` | `/a/b/c` |
| `/a/..` | `ALLOW` | `/` |
| `/..` | `REFUSED_ESCAPES_ROOT` | (empty) |
| `demo` | `REFUSED_RELATIVE` | (empty) |
| `\xFF` | `REFUSED_RELATIVE` (step 1 precedes step 2) | (empty) |
| `/x\xFF` | `REFUSED_INVALID_UTF8` | (empty) |
| `/a]` | `REFUSED_WILDCARD` | (empty) |

Same policy with `allow = ["/demo/**"]`: `/demo/secrets/token.txt` is `ALLOW` (allowlist mode skips `globalDeny`), `/demo/private/x` is `DENY_RULE`, `/other` is `DENY_NOT_ALLOWLISTED`, `/demo/dev/tty` is `DENY_PROTECTED`.

## 6. Command lexer and pipeline verdict

### 6.1 Lexer (`LexCommand`)

The lexer reads bytes. Shell syntax is ASCII; every other byte, including invalid UTF-8 and `0x00`, is copied into the current token unchanged. Output on success is a list of segments, each a nonempty list of tokens (byte strings, possibly empty). Segment `k` is pipeline stage `k`.

```
LEX(c[0..n)):
  segs := []; seg := []; tok := ""; inTok := false; quoted := false
  q := NONE; expand := false; i := 0
  while i < n:
    b := c[i]
    if q != NONE:                                   # inside quotes
      if q == '"' and b == '\' and i+1 < n:
        if c[i+1] == '"':  return ERR(ESCAPED_DQUOTE)
        if c[i+1] == '\':  i := i+1                 # the pair yields one '\'
      if b == q:           q := NONE; i := i+1; continue
      if q == '"' and (b == '$' or b == '`'): return ERR(DQUOTE_EXPANSION, b)
      tok ++= b; inTok := true; i := i+1; continue
    if b == '\'' or b == '"':  q := b; inTok := true; quoted := true
    else if b == SP or b == TAB: END()
    else if b == '&':
      if i+1 < n and c[i+1] == '>' and REDIR(c, i+1, false) = (ok, j):
        END(); i := j; continue
      return ERR(AMPERSAND)
    else if b == ';':        return ERR(SEMICOLON)
    else if b == '|':
      END()
      if seg is empty:       return ERR(EMPTY_STAGE)
      segs ++= [seg]; seg := []
    else if b == '>':
      if quoted or tok contains a byte outside '0'..'9': return ERR(REDIRECT)
      if REDIR(c, i, true) is not (ok, j):              return ERR(REDIRECT)
      tok := ""; inTok := false; i := j; continue     # descriptor digits are dropped
    else if b == '#':
      if not inTok:          return ERR(COMMENT)
      tok ++= b
    else if b in { < ( ) { } ` $ \ LF CR }: return ERR(CONTROL, b)
    else:
      if b in { * ? [ } or (b == '~' and (not inTok or c[i-1] == '=')): expand := true
      tok ++= b; inTok := true
    i := i+1
  if q != NONE:              return ERR(UNTERMINATED_QUOTE)
  END()
  if seg is not empty:       segs ++= [seg]
  else if segs is not empty: return ERR(EMPTY_FINAL_STAGE)
  if expand:                 return ERR(PATH_EXPANSION)
  return OK(segs)

END(): if inTok: seg ++= [tok]; tok := ""; inTok := false; quoted := false

REDIR(c, s, allowFD):        # c[s] is '>'
  i := s+1
  if i < n and c[i] == '&':
    if not allowFD: fail
    j := i+1; while j < n and c[j] in '0'..'9': j := j+1
    ok with j iff j > i+1 and BOUND(j)
  if i < n and c[i] == '>': i := i+1
  while i < n and (c[i] == SP or c[i] == TAB): i := i+1
  if n-i < 9 or c[i..i+9) != "/dev/null": fail    # bounds check first, no read past n
  ok with i+9 iff BOUND(i+9)

BOUND(j) := j == n or c[j] in { SP TAB | }
```

`/dev/null` above is fixed lexer syntax, not policy. After a successful `REDIR` the scan resumes at the boundary byte `j`.

**Error precedence.** Errors inside the loop abort at the first offending byte. After the loop the checks run in this order: unterminated quote, empty final stage, path expansion. Path expansion is therefore deferred: any other error wins over it.

**Result codes** (wire byte, detail byte):

| Code | Name | Detail |
| --- | --- | --- |
| `0x00` | `LEXED` | `0x00` |
| `0x01` | `ESCAPED_DQUOTE` | `0x00` |
| `0x02` | `DQUOTE_EXPANSION` | the byte (`$` or `` ` ``) |
| `0x03` | `AMPERSAND` | `0x00` |
| `0x04` | `SEMICOLON` | `0x00` |
| `0x05` | `EMPTY_STAGE` | `0x00` |
| `0x06` | `REDIRECT` | `0x00` |
| `0x07` | `COMMENT` | `0x00` |
| `0x08` | `CONTROL` | the offending byte |
| `0x09` | `UNTERMINATED_QUOTE` | `0x00` |
| `0x0A` | `EMPTY_FINAL_STAGE` | `0x00` |
| `0x0B` | `PATH_EXPANSION` | `0x00` |

### 6.2 Lexer examples

| Input | Result |
| --- | --- |
| `a "\\" b` | `LEXED [[a, \, b]]` |
| `a"\q"` | `LEXED [[a\q]]` |
| `a"\$"` | `DQUOTE_EXPANSION $` |
| `a"b"c '' d` | `LEXED [[abc, (empty), d]]` |
| `""#` | `LEXED [[#]]` |
| `#a` | `COMMENT` |
| `a#b` | `LEXED [[a#b]]` |
| `cat f 2>/dev/null \| wc` | `LEXED [[cat, f], [wc]]` |
| `a >\t/dev/null` | `LEXED [[a]]` |
| `a >>/dev/null\|b` | `LEXED [[a], [b]]` |
| `a >&2` and `a &>/dev/null` | `LEXED [[a]]` |
| `a &>&1` | `AMPERSAND` |
| `a x>/dev/null` | `REDIRECT` |
| `"a">/dev/null` | `REDIRECT` |
| `a 1>2` | `REDIRECT` |
| `a >/dev/null;` | `REDIRECT` (`;` is not a boundary) |
| `a\|\|b` and `\| a` | `EMPTY_STAGE` |
| `a \|` | `EMPTY_FINAL_STAGE` |
| `ls * ;` | `SEMICOLON` |
| `ls *\|` | `EMPTY_FINAL_STAGE` |
| `ls ~` and `a=~` | `PATH_EXPANSION` |
| `'x'~` | `LEXED [[x~]]` |
| `ls \xFF\xFE` | `LEXED [[ls, \xFF\xFE]]` |
| `a\x00b` | `LEXED [[a\x00b]]` |
| (empty) and `2>/dev/null` | `LEXED []` (zero segments) |

In this table `\|` stands for the byte `|`.

### 6.3 Segment classes

The classification of one segment is outside Stage 1. The caller supplies one class per segment:

| Byte | Class | Per-segment result |
| --- | --- | --- |
| `0x00` | `READ` | allow |
| `0x01` | `WRITE_REVERSIBLE` | requires approval, tier `WRITE_REVERSIBLE` |
| `0x02` | `WRITE_IRREVERSIBLE` | requires approval, tier `WRITE_IRREVERSIBLE` |
| `0x03` | `FORBIDDEN` | deny, kind `CLASSIFICATION` |
| `0x04` | `UNKNOWN` | deny, kind `CLASSIFICATION` |
| `0x05` | `SECRET` | deny, kind `SECRET_PATH` |

### 6.4 Aggregation (`AggregatePipelineVerdict`)

Inputs: command bytes `cmd`, a flag `rawSecretHit` (the caller's finding that a raw path in `cmd` is policy-blocked; Stage 1 does not compute it), and a class list `cls`.

Output: `(decision, tier, denyKind, cause, lexCode, decisive)`. `decisive` is the index of the segment that determined the verdict, or `0xFFFF` for none.

```
1. if cmd is not valid UTF-8: return (DENY, UNKNOWN, CLASSIFICATION, INVALID_UTF8, 0, none)
2. if cmd is blank:           return (DENY, UNKNOWN, CLASSIFICATION, BLANK, 0, none)
3. r := LEX(cmd)
   if r is ERR(PATH_EXPANSION):  return (DENY, UNKNOWN, SECRET_PATH, LEX_ERROR, 0x0B, none)
   if r is ERR(e):
     if rawSecretHit:            return (DENY, UNKNOWN, SECRET_PATH, LEX_ERROR, e, none)
     else:                       return (DENY, UNKNOWN, CLASSIFICATION, LEX_ERROR, e, none)
4. segs := OK value of r
   if segs is empty:             return (DENY, UNKNOWN, CLASSIFICATION, NO_SEGMENTS, 0, none)
   if LIMITS(segs) fail:         status LIMIT_EXCEEDED (section 7.3)
   if length(cls) != length(segs): status CLASS_COUNT_MISMATCH
5. v := (ALLOW, READ, NONE); d := none
   for k in 0 .. length(segs)-1:
     case cls[k]:
       SECRET:                   return (DENY, UNKNOWN, SECRET_PATH, AGGREGATED, 0, k)
       FORBIDDEN or UNKNOWN:     if v.decision != DENY: v := (DENY, UNKNOWN, CLASSIFICATION); d := k
       WRITE_REVERSIBLE or WRITE_IRREVERSIBLE:
         if v.decision != DENY:
           t := tier of cls[k]
           if v.tier == WRITE_IRREVERSIBLE: t := WRITE_IRREVERSIBLE
           v := (REQUIRES_APPROVAL, t, NONE); d := k
       READ:                     no change
6. return (v.decision, v.tier, v.denyKind, AGGREGATED, 0, d)
```

Consequences that MUST hold:

* `SECRET` in any segment dominates, even after an earlier `FORBIDDEN`. Later segments are not inspected.
* The first `FORBIDDEN` or `UNKNOWN` segment fixes a classification deny; later approvals cannot lift it.
* Among approvals the last approving segment is decisive and the tier is irreversible once any approving segment so far was irreversible.
* `ALLOW` is returned exactly when steps 1 to 4 pass, `segs` is nonempty and every class is `READ`. A filter that always denies is incorrect.
* `rawSecretHit` and `cls` are ignored when an earlier step returns.

Example: classes `[READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE]` give `(REQUIRES_APPROVAL, WRITE_IRREVERSIBLE, NONE, AGGREGATED, 0, 2)`. Classes `[UNKNOWN, WRITE_REVERSIBLE, SECRET]` give `(DENY, UNKNOWN, SECRET_PATH, AGGREGATED, 0, 2)`.

## 7. Wire protocol

### 7.1 Process and framing

The filter reads request frames from stdin and writes exactly one response frame per request to stdout, in order, flushing after each. It writes nothing else to stdout. It MUST NOT read clocks, randomness, environment, files or network.

```
frame    := length:u32  body[length]        # 1 <= length <= 65536
request  := opcode:u8   payload
response := status:u8   payload
bytes    := len:u16     raw[len]            # raw bytes, no escaping, no UTF-8 requirement
list(T)  := count:u16   T[count]
```

End of input exactly at a frame boundary: exit code 0. A length of 0 or above 65536, or end of input inside a frame: exit code 2 with no response for that frame. Response frames obey the same 65536 limit (guaranteed by the caps below).

The implementation has two parts:

* **Core.** A pure function from one frame body to one response body: payload decode, the three operations, response encode. It performs no I/O.
* **Wrapper.** A thin loop that reads the length and the body from stdin, calls the core, writes the length and the response, and flushes. It owns end-of-input handling and exit codes.

### 7.2 Status codes

| Status | Name | Meaning |
| --- | --- | --- |
| `0x00` | `OK` | payload follows as defined per opcode |
| `0x01` | `MALFORMED` | payload too short, trailing bytes, or an enum byte out of range |
| `0x02` | `UNKNOWN_OPCODE` | opcode not `0x01..0x03` |
| `0x03` | `LIMIT_EXCEEDED` | a cap of section 7.3 is exceeded |
| `0x04` | `BAD_POLICY` | a glob is not valid UTF-8, or a `safe` entry violates section 5.1 |
| `0x05` | `CLASS_COUNT_MISMATCH` | opcode `0x03` class count differs from the lexed segment count |

Non-`OK` responses have an empty payload. After any status the filter continues with the next frame. Precedence within one frame body:

1. `UNKNOWN_OPCODE`: the opcode byte is not `0x01..0x03`. The rest of the body is ignored, whatever it holds.
2. `MALFORMED`: structural and enum validation of the entire payload of a known opcode, before any semantic step. This covers every length and count field, the absence of trailing bytes, `rawSecretHit`, and every class byte, including classes that evaluation would never reach.
3. `LIMIT_EXCEEDED` on input caps (path, glob, list and command sizes, class count).
4. `BAD_POLICY`, checked over every glob and `safe` entry of the request.
5. Evaluation. Output caps (segments, tokens) are checked only after a successful lex, so every lexer error code outranks them; `CLASS_COUNT_MISMATCH` follows them (section 6.4 step 4).

### 7.3 Caps

| Item | Cap |
| --- | --- |
| Frame body | 65,536 bytes |
| Path (`0x01`) | 4,096 bytes |
| One glob | 256 bytes |
| Globs across `protected`, `globalDeny`, `globalAllowOverride`, `allow`, `deny` | 256 |
| `safe` entries | 32, each at most 256 bytes |
| Command (`0x02`, `0x03`) | 24,576 bytes |
| Segments in a successful lex | 64 |
| Tokens across all segments of a successful lex | 512 |
| Classes (`0x03`) | 64 |

The reference has no segment or token cap. Stage 1 restricts the domain instead: a successful lex beyond a cap yields `LIMIT_EXCEEDED`, which a caller treats as deny.

### 7.4 Opcode `0x01` EvaluatePathPolicy

```
request payload  := path:bytes protected:list(bytes) safe:list(bytes)
                    globalDeny:list(bytes) globalAllowOverride:list(bytes)
                    allow:list(bytes) deny:list(bytes)
response payload := verdict:u8 canonical:bytes
```

| Verdict | Name | `canonical` |
| --- | --- | --- |
| `0x00` | `ALLOW` | `c` |
| `0x01` | `REFUSED_RELATIVE` | empty |
| `0x02` | `REFUSED_INVALID_UTF8` | empty |
| `0x03` | `REFUSED_WILDCARD` | empty |
| `0x04` | `REFUSED_ESCAPES_ROOT` | empty |
| `0x05` | `DENY_PROTECTED` | `c` |
| `0x06` | `DENY_NOT_ALLOWLISTED` | `c` |
| `0x07` | `DENY_RULE` | `c` |
| `0x08` | `DENY_DENYLIST` | `c` |

### 7.5 Opcode `0x02` LexCommand

```
request payload  := command:bytes
response payload := code:u8 detail:u8 [ segments:list(list(bytes)) ]   # segments only when code = LEXED
```

### 7.6 Opcode `0x03` AggregatePipelineVerdict

```
request payload  := command:bytes rawSecretHit:u8 classes:list(u8)     # rawSecretHit is 0 or 1
response payload := decision:u8 tier:u8 denyKind:u8 cause:u8 lexCode:u8 decisive:u16
```

| Field | Values |
| --- | --- |
| `decision` | `0x00 DENY`, `0x01 REQUIRES_APPROVAL`, `0x02 ALLOW` |
| `tier` | `0x00 READ`, `0x01 WRITE_REVERSIBLE`, `0x02 WRITE_IRREVERSIBLE`, `0x03 UNKNOWN` |
| `denyKind` | `0x00 NONE`, `0x01 SECRET_PATH`, `0x02 CLASSIFICATION` |
| `cause` | `0x00 AGGREGATED`, `0x01 INVALID_UTF8`, `0x02 BLANK`, `0x03 LEX_ERROR`, `0x04 NO_SEGMENTS` |
| `lexCode` | lexer result code of section 6.1 when `cause = LEX_ERROR`, else `0x00` |
| `decisive` | segment index, or `0xFFFF` |

A class byte above `0x05` or `rawSecretHit` above `0x01` is `MALFORMED`.

## 8. Guarantee scale and proof obligations

| Level | Claim | Arm A evidence | Arm B evidence |
| --- | --- | --- | --- |
| `L0` | Builds and answers the protocol | build log, smoke run | build log, smoke run |
| `L1` (Checkpoint 1) | Memory safety of the linked executable | `#![forbid(unsafe_code)]`, std only, no FFI | Rattle memory safety for the linked executable |
| `L2` | Termination and no panic of the core (section 7.1) for every frame body up to 65,536 bytes | fuzzing hours, panic count | `#[total]` on every core function, panic freedom |
| `L3` (Checkpoint 2) | Functional equivalence of the core to sections 4 to 7 for all three opcodes | differential and unit tests | proof against a formal model of this specification |
| `L4` (Checkpoint 2) | Security invariants I1 to I4 below | property tests | proofs independent of L3 |

`L2` and `L3` cover the core only. Rattle forbids I/O inside `#[total]` functions, and a blocking read need not terminate, so the wrapper carries separate obligations, tested by both arms and proved by Arm B where Rattle's I/O model allows (the ledger records which):

* **W1** Each frame consumes exactly 4 plus `length` bytes.
* **W2** End of input at a frame boundary exits 0 after all earlier responses are flushed.
* **W3** A length of 0 or above 65,536, or end of input inside a frame, exits 2 with no response for that frame.
* **W4** Exactly one response per complete frame, in order, written in full and flushed before the next read.
* **W5** The body passes to the core unchanged and the core's output is written unchanged; nothing else reaches stdout.

Aborts. A process can abort instead of returning a verdict on stack exhaustion or heap exhaustion (Rattle `THREAT_MODEL.md`); neither is covered by `L2`. The core's recursion depth and memory MUST be bounded by the caps of section 7.3, and every observed abort is counted in the ledger as an `L2` failure.

Security invariants. They are stated relative to the supplied rule lists, not to any intent behind them (every policy, path and command within the caps):

* **I1 Protected dominance.** If `PROT(c)` or `PROT(p)` holds, `EVAL` does not return `ALLOW`, for every content of `allow`, `deny`, `globalDeny` and `globalAllowOverride`.
* **I2 Deny monotonicity.** Let `policy'` equal `policy` with entries appended to `deny`, `globalDeny` or `protected`. If `EVAL(p, policy')` is `ALLOW`, then `EVAL(p, policy)` is `ALLOW`.
* **I3 Fail closed.** If opcode `0x03` returns `ALLOW`, then `cmd` is valid UTF-8 and not blank, `LEX(cmd)` is `LEXED` with at least one segment, and every class is `READ`. In particular no lexer error and no `FORBIDDEN`, `UNKNOWN` or `SECRET` class yields `ALLOW`.
* **I4 Secret dominance.** If any class is `SECRET` and steps 1 to 4 of section 6.4 pass, the result is `(DENY, SECRET_PATH)`.

Proof acceptance for Arm B:

* AnTT is Rattle's proof checker. A checkpoint counts only on a checked whole-program build (`rattle` or the Bazel check target) that passes with zero skipped, admitted or timed-out proofs.
* The linked executable has zero FFI. Any FFI declaration or foreign assumption fails `L1`.
* The build emits `NAME.verdict.axioms`. Permitted entries are the axioms shipped with the Rattle toolchain and the stdin/stdout primitives the wrapper uses; each is listed in the ledger and audited. User-added axioms MUST NOT discharge any `L2`, `L3` or `L4` obligation.
* Runtime aborts are counted per run.

Arm A uses stable Rust, the standard library only for the filter crate, and MAY use test and fuzzing crates as dev-dependencies.

## 9. Benchmark protocol

### 9.1 Matched conditions and budget

Matrix: 4 model families by 2 arms, 8 arms in total. Each model builds both Arm A and Arm B, all at `high` reasoning effort:

| Family | Agent runtime | Model | Effort setting |
| --- | --- | --- | --- |
| Anthropic | `claudeAgent` | `claude-opus-5-6` | `effort: "high"` |
| OpenAI | `codex` | `gpt-6.3-astra` | `reasoningEffort: "high"` |
| Google | `antigravity` | `gemini-4-neon` | `thought_level: "high"` |
| xAI | `grok` | `grok-4.7` | `reasoningEffort: "high"` |

| Parameter | Pre-registered value (identical for all 8 arms) |
| --- | --- |
| Input | this document and `docs/rattle-stage1-unicode15-lower.tsv` at the frozen commit, nothing else: no reference source, no differential corpus, no held-out cases, no code of other arms |
| Reference toolchain | Go 1.24.13 (Unicode 15.0.0) |
| Wall-clock cap per arm | 3 h 00 min (10,800 s) |
| Tokens | uncapped; input, cached and output tokens are recorded per arm |
| Proof checker invocation timeout (Arm B) | 600 s per single AnTT or Bazel verification invocation; a timeout counts as a failed attempt |
| Proof stop rule (Arm B) | retrying a single theorem or lemma stops after 10 failed attempts or 90 minutes; the arm records the highest verified level (`L0` to `L4`) and continues with the remaining obligations |
| Topology | the 4 Arm A runs execute in parallel; the 4 Arm B runs execute 2 at a time in two isolated sandbox slots of 16 vCPU each, cloned from the same warm Rattle bootstrap at commit `3237c1496bb7` |

An arm stops at the first of: the wall-clock cap; the arm declares completion and the reference harness passes; an unrecoverable toolchain fault, recorded with evidence.

### 9.2 Ledger

Each arm records every activity in exactly one cost bucket, with wall clock, tokens (input, cached, output) and tool calls:

| Bucket | Contents |
| --- | --- |
| `bootstrap` | toolchain setup, reading this specification, scaffolding |
| `implementation` | writing the filter |
| `proof` | assurance work: contracts and proofs (Arm B), tests, property tests and fuzz harnesses (Arm A) |
| `review` | agent and human review of the arm's output |
| `repair` | fixing defects found after the first harness run |

Human reading burden is recorded as: exact line count (`wc -l`) of this specification, of the Rust source, of the Rust tests, of the Rattle code, and of the Rattle contracts and proofs; and the minutes a timed human reviewer spends reading each, with the defects found.

### 9.3 Oracle precedence

1. The Go reference implementation at a recorded commit is the truth for scoring. The harness calls it in process and maps its results onto the codes of this document.
2. The legacy C# behavior, captured as 21,047 differential vectors, is a strictness floor: the reference is never looser than it. Neither arm sees the vectors.
3. This specification. When an arm follows this text and still disagrees with the reference, the case is logged as a Specification defect with the input, both outputs and the clause. The frozen text is not edited during a run; defects feed the next version.

### 9.4 Conditional follow-ups

Only when both arms reach Checkpoint 2 within budget:

* **Policy evolution.** Five hidden rule changes are released one at a time as specification deltas. Each change is measured with the same buckets.
* **Mutation testing.** Equivalent logical bugs are injected into both implementations. The ledger records which mutants each arm's tests or proofs detect.

## 10. Resolved semantics and open items

Behaviors that look accidental but are reference behavior, and so are binding. Items 1 to 4 are Go compatibility properties: they reproduce the reference, and they are not security guarantees of their own. Invariants I1 to I4 hold relative to the rule lists whatever these properties allow.

1. Allowlist mode ignores `globalDeny` and `globalAllowOverride` (section 5.2 step 7).
2. In default mode a `globalAllowOverride` match suppresses explicit `deny` matches as well as `globalDeny` (section 5.2 step 8).
3. The `safe` exemption compares the folded key, so case variants of a safe path are exempt, while trailing `/`, `.` segments or a final `LF` in the raw input defeat it through the raw check.
4. `DSTAR` excludes `LF` but `STAR` and `QMARK` include it; one final `LF` is always free.

Further reference behavior, also binding:

5. `QMARK` consumes one UTF-16 unit; supplementary scalars are never case folded; U+0130 is never folded.
6. Descriptor digits before `>` are discarded, not tokenized; `>` directly after a non-digit token byte is `REDIRECT`.
7. `~` is an expansion only at token start or right after `=`; `]` alone is a literal in the lexer but a wildcard in paths.
8. Stage is always the segment index on the read surface, so it is not transmitted.

Open items for the harness, not for the arms:

* The reference holds `protected`, `safe`, `globalDeny` and `globalAllowOverride` as package values and the aggregation loop inside one function. The harness needs in-package adapters that inject the lists and the segment classes while running the same code paths.
* The reference returns one message for `DENY_PROTECTED` and `DENY_DENYLIST`; the harness separates them through the reference's protected-path predicate.
* The lowercase table is generated from the reference toolchain itself, so `LOWER` matches it by construction; regenerating it requires a new specification version.
