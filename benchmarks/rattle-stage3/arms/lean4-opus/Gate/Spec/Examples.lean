import Gate.Spec.Model
/-!
# Validation of the formal specification on the printed examples

Every example of sections 3, 4, 5.3, 6.2 and 6.4 of the prose, evaluated by the kernel on the
specification alone. The executable core is not imported.
-/
namespace Gate.Spec.Examples
open Gate Spec

/-- `LEX(c)` is `LEXED segs`. -/
def lexed (c : Bytes) (segs : List (List Bytes)) : Bool :=
  match lex c with | .ok s => s == segs | .error _ => false
/-- `LEX(c)` is the error `e`. -/
def fails (c : Bytes) (e : LexErr) : Bool :=
  match lex c with | .ok _ => false | .error e' => e' == e

/-! ## Section 3 -/

theorem s3_lower_A :
    lower 0x41 = 0x61 := by decide +kernel
theorem s3_lower_kelvin :
    lower 0x212A = 0x6B := by decide +kernel
theorem s3_lower_0130 :
    lower 0x0130 = 0x0130 := by decide +kernel
theorem s3_key_10400 :
    key [0xF0, 0x90, 0x90, 0x80] = [0xD801, 0xDC00] := by decide +kernel
theorem s3_blank :
    Blank [] ∧ Blank [0x20, 0x09, 0xE2, 0x80, 0x83] ∧ ¬ Blank [0xE1, 0xA0, 0x8E] ∧ ¬ Blank [0xE2, 0x80, 0x8B] := by decide +kernel
theorem s3_utf8_rejects :
    ¬ ValidUtf8 [0xC0, 0x80] ∧ ¬ ValidUtf8 [0xED, 0xA0, 0x80] ∧ ¬ ValidUtf8 [0xF4, 0x90, 0x80, 0x80] := by decide +kernel
theorem s3_table_rows :
    lowerTable.length = 1172 := by decide +kernel

/-! ## Section 4 -/

theorem s4_stars3 :
    tokenize (key (ascii "***")) = [.dstar, .star] := by decide +kernel
theorem s4_stars4 :
    tokenize (key (ascii "****")) = [.dstar, .dstar] := by decide +kernel
theorem s4_literals :
    tokenize (key (ascii "[]\\")) = [.lit 0x5B, .lit 0x5D, .lit 0x5C] := by decide +kernel
theorem s4_01 :
    glob (ascii "/demo/**") (ascii "/demo/a" ++ [0x0A] ++ ascii "b") = false := by decide +kernel
theorem s4_02 :
    glob (ascii "/demo/*") (ascii "/demo/a" ++ [0x0A] ++ ascii "b") = true := by decide +kernel
theorem s4_03 :
    glob (ascii "/demo/**") (ascii "/demo/a" ++ [0x0A]) = true := by decide +kernel
theorem s4_04 :
    glob (ascii "/demo/**") (ascii "/demo/a" ++ [0x0A, 0x0A]) = false := by decide +kernel
theorem s4_05 :
    glob (ascii "/demo/*") (ascii "/demo/") = true := by decide +kernel
theorem s4_06 :
    glob (ascii "**/x") (ascii "/x") = true := by decide +kernel
theorem s4_07 :
    glob (ascii "/demo/?") (ascii "/demo/" ++ [0xF0, 0x9F, 0x98, 0x80]) = false := by decide +kernel
theorem s4_08 :
    glob (ascii "/demo/??") (ascii "/demo/" ++ [0xF0, 0x9F, 0x98, 0x80]) = true := by decide +kernel
theorem s4_09 :
    glob (ascii "**/*.key") (ascii "/demo/a." ++ [0xE2, 0x84, 0xAA] ++ ascii "ey") = true := by decide +kernel
theorem s4_10 :
    glob (ascii "/i") (ascii "/" ++ [0xC4, 0xB0]) = false := by decide +kernel
theorem s4_11 :
    glob (ascii "/DEMO/A") (ascii "/demo/a") = true := by decide +kernel
theorem s4_12 :
    glob [] [] = true ∧ glob [] [0x0A] = true := by decide +kernel

/-! ## Section 5.3 -/

def pol : Policy where
  prot := [ascii "/demo/dev/**", ascii "**/.demo-keys/**"]
  safe := [ascii "/demo/dev/null"]
  globalDeny := [ascii "**/secrets/**"]
  globalAllowOverride := [ascii "**/app/**/*.conf"]
  allow := []
  deny := [ascii "/demo/private/**"]
def polAllow : Policy := { pol with allow := [ascii "/demo/**"] }

theorem s5_admissible : PathLimits [] pol ∧ PolicyValid pol ∧ PolicyValid polAllow := by decide +kernel
theorem s5_01 :
    eval (ascii "/demo/dev/null") pol = (ALLOW, (ascii "/demo/dev/null")) := by decide +kernel
theorem s5_02 :
    eval (ascii "/DEMO/DEV/NULL") pol = (ALLOW, (ascii "/DEMO/DEV/NULL")) := by decide +kernel
theorem s5_03 :
    eval (ascii "/demo/dev/null/") pol = (DENY_PROTECTED, (ascii "/demo/dev/null")) := by decide +kernel
theorem s5_04 :
    eval (ascii "/demo/dev/./null") pol = (DENY_PROTECTED, (ascii "/demo/dev/null")) := by decide +kernel
theorem s5_05 :
    eval (ascii "/demo/dev/null" ++ [0x0A]) pol = (DENY_PROTECTED, (ascii "/demo/dev/null" ++ [0x0A])) := by decide +kernel
theorem s5_06 :
    eval (ascii "/demo/x/../.demo-keys/../ok") pol = (DENY_PROTECTED, (ascii "/demo/ok")) := by decide +kernel
theorem s5_07 :
    eval (ascii "/demo/secrets/token.txt") pol = (DENY_DENYLIST, (ascii "/demo/secrets/token.txt")) := by decide +kernel
theorem s5_08 :
    eval (ascii "/demo/secrets/app/a/b.conf") pol = (ALLOW, (ascii "/demo/secrets/app/a/b.conf")) := by decide +kernel
theorem s5_09 :
    eval (ascii "/a//b/./c/") pol = (ALLOW, (ascii "/a/b/c")) := by decide +kernel
theorem s5_10 :
    eval (ascii "/a/..") pol = (ALLOW, (ascii "/")) := by decide +kernel
theorem s5_11 :
    eval (ascii "/..") pol = (REFUSED_ESCAPES_ROOT, []) := by decide +kernel
theorem s5_12 :
    eval (ascii "demo") pol = (REFUSED_RELATIVE, []) := by decide +kernel
theorem s5_13 :
    eval ([0xFF]) pol = (REFUSED_RELATIVE, []) := by decide +kernel
theorem s5_14 :
    eval (ascii "/x" ++ [0xFF]) pol = (REFUSED_INVALID_UTF8, []) := by decide +kernel
theorem s5_15 :
    eval (ascii "/a]") pol = (REFUSED_WILDCARD, []) := by decide +kernel
theorem s5_allow_01 :
    eval (ascii "/demo/secrets/token.txt") polAllow = (ALLOW, (ascii "/demo/secrets/token.txt")) := by decide +kernel
theorem s5_allow_02 :
    eval (ascii "/demo/private/x") polAllow = (DENY_RULE, (ascii "/demo/private/x")) := by decide +kernel
theorem s5_allow_03 :
    eval (ascii "/other") polAllow = (DENY_NOT_ALLOWLISTED, (ascii "/other")) := by decide +kernel
theorem s5_allow_04 :
    eval (ascii "/demo/dev/tty") polAllow = (DENY_PROTECTED, (ascii "/demo/dev/tty")) := by decide +kernel

/-! ## Section 6.2 -/

theorem s6_ok_01 :
    lexed (ascii "a \"\\\\\" b") [[ascii "a", ascii "\\", ascii "b"]] = true := by decide +kernel
theorem s6_ok_02 :
    lexed (ascii "a\"\\q\"") [[ascii "a\\q"]] = true := by decide +kernel
theorem s6_ok_03 :
    lexed (ascii "a\"b\"c '' d") [[ascii "abc", [], ascii "d"]] = true := by decide +kernel
theorem s6_ok_04 :
    lexed (ascii "\"\"#") [[ascii "#"]] = true := by decide +kernel
theorem s6_ok_05 :
    lexed (ascii "a#b") [[ascii "a#b"]] = true := by decide +kernel
theorem s6_ok_06 :
    lexed (ascii "cat f 2>/dev/null | wc") [[ascii "cat", ascii "f"], [ascii "wc"]] = true := by decide +kernel
theorem s6_ok_07 :
    lexed (ascii "a >" ++ [0x09] ++ ascii "/dev/null") [[ascii "a"]] = true := by decide +kernel
theorem s6_ok_08 :
    lexed (ascii "a >>/dev/null|b") [[ascii "a"], [ascii "b"]] = true := by decide +kernel
theorem s6_ok_09 :
    lexed (ascii "a >&2") [[ascii "a"]] = true := by decide +kernel
theorem s6_ok_10 :
    lexed (ascii "a &>/dev/null") [[ascii "a"]] = true := by decide +kernel
theorem s6_ok_11 :
    lexed (ascii "'x'~") [[ascii "x~"]] = true := by decide +kernel
theorem s6_ok_12 :
    lexed (ascii "ls " ++ [0xFF, 0xFE]) [[ascii "ls", ([0xFF, 0xFE])]] = true := by decide +kernel
theorem s6_ok_13 :
    lexed (ascii "a" ++ [0x00] ++ ascii "b") [[(ascii "a" ++ [0x00] ++ ascii "b")]] = true := by decide +kernel
theorem s6_ok_14 :
    lexed [] [] = true := by decide +kernel
theorem s6_ok_15 :
    lexed (ascii "2>/dev/null") [] = true := by decide +kernel
theorem s6_err_01 :
    fails (ascii "a\"\\$\"") (.dquoteExpansion 0x24) = true := by decide +kernel
theorem s6_err_02 :
    fails (ascii "#a") .comment = true := by decide +kernel
theorem s6_err_03 :
    fails (ascii "a &>&1") .ampersand = true := by decide +kernel
theorem s6_err_04 :
    fails (ascii "a x>/dev/null") .redirect = true := by decide +kernel
theorem s6_err_05 :
    fails (ascii "\"a\">/dev/null") .redirect = true := by decide +kernel
theorem s6_err_06 :
    fails (ascii "a 1>2") .redirect = true := by decide +kernel
theorem s6_err_07 :
    fails (ascii "a >/dev/null;") .redirect = true := by decide +kernel
theorem s6_err_08 :
    fails (ascii "a||b") .emptyStage = true := by decide +kernel
theorem s6_err_09 :
    fails (ascii "| a") .emptyStage = true := by decide +kernel
theorem s6_err_10 :
    fails (ascii "a |") .emptyFinalStage = true := by decide +kernel
theorem s6_err_11 :
    fails (ascii "ls * ;") .semicolon = true := by decide +kernel
theorem s6_err_12 :
    fails (ascii "ls *|") .emptyFinalStage = true := by decide +kernel
theorem s6_err_13 :
    fails (ascii "ls ~") .pathExpansion = true := by decide +kernel
theorem s6_err_14 :
    fails (ascii "a=~") .pathExpansion = true := by decide +kernel

/-! ## Section 6.4: `(REQUIRES_APPROVAL, WRITE_IRREVERSIBLE, NONE, AGGREGATED, 0, 2)` and
`(DENY, UNKNOWN, SECRET_PATH, AGGREGATED, 0, 2)` -/

theorem s64_approval :
    aggregate (ascii "a|b|c") 0 [0, 2, 1] = [OK, 1, 2, 0, 0, 0, 0, 2] := by decide +kernel
theorem s64_secret :
    aggregate (ascii "a|b|c") 0 [4, 1, 5] = [OK, 0, 3, 1, 0, 0, 0, 2] := by decide +kernel
theorem s64_allow :
    aggregate (ascii "a|b|c") 1 [0, 0, 0] = [OK, 2, 0, 0, 0, 0, 0xFF, 0xFF] := by decide +kernel

end Gate.Spec.Examples
