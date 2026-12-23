import Gate.Spec.Model

/-!
  Independent validation of the formal specification (`Gate.Spec`) against
  EVERY printed example in Sections 3, 4, 5.3, 6.2, and 6.4 of `rattle-stage1-spec.md`.
  Evaluated strictly in Lean's kernel (`rfl`), ZERO `native_decide`, ZERO `Gate.Core`.
-/

namespace Gate.Spec.Examples

private def strBytes (s : String) : List UInt8 :=
  s.toUTF8.data.toList

private def strBA (s : String) : ByteArray :=
  s.toUTF8

/-! ### Section 3 & 4 printed examples (12 glob rows) -/

theorem ex_s3_lower_A : specLower 0x0041 = 0x0061 := rfl
theorem ex_s3_lower_kelvin : specLower 0x212A = 0x006B := rfl
theorem ex_s3_lower_I_dot : specLower 0x0130 = 0x0130 := rfl

theorem ex_s4_01 : specMatchBool (strBytes "/demo/**") (strBytes "/demo/a\nb") = false := rfl
theorem ex_s4_02 : specMatchBool (strBytes "/demo/*") (strBytes "/demo/a\nb") = true := rfl
theorem ex_s4_03 : specMatchBool (strBytes "/demo/**") (strBytes "/demo/a\n") = true := rfl
theorem ex_s4_04 : specMatchBool (strBytes "/demo/**") (strBytes "/demo/a\n\n") = false := rfl
theorem ex_s4_05 : specMatchBool (strBytes "/demo/*") (strBytes "/demo/") = true := rfl
theorem ex_s4_06 : specMatchBool (strBytes "**/x") (strBytes "/x") = true := rfl
theorem ex_s4_07 : specMatchBool (strBytes "/demo/?") (strBytes "/demo/" ++ [0xF0, 0x9F, 0x98, 0x80]) = false := rfl
theorem ex_s4_08 : specMatchBool (strBytes "/demo/??") (strBytes "/demo/" ++ [0xF0, 0x9F, 0x98, 0x80]) = true := rfl
theorem ex_s4_09 : specMatchBool (strBytes "**/*.key") (strBytes "/demo/a." ++ [0xE2, 0x84, 0xAA] ++ strBytes "ey") = true := rfl
theorem ex_s4_10 : specMatchBool (strBytes "/i") [0x2F, 0xC4, 0xB0] = false := rfl
theorem ex_s4_11 : specMatchBool (strBytes "/DEMO/A") (strBytes "/demo/a") = true := rfl
theorem ex_s4_12a : specMatchBool [] [] = true := rfl
theorem ex_s4_12b : specMatchBool [] [0x0A] = true := rfl

/-! ### Section 5.3 printed examples (15 default-mode + 4 allowlist-mode) -/

private def s53PolicyDefault : Policy := {
  protectedRules      := [strBA "/demo/dev/**", strBA "**/.demo-keys/**"],
  safe                := [strBA "/demo/dev/null"],
  globalDeny          := [strBA "**/secrets/**"],
  globalAllowOverride := [strBA "**/app/**/*.conf"],
  allow               := [],
  deny                := [strBA "/demo/private/**"]
}

private def s53PolicyAllow : Policy := {
  s53PolicyDefault with allow := [strBA "/demo/**"]
}

theorem ex_s53_01 : specEvalPathPolicy (strBytes "/demo/dev/null") s53PolicyDefault = (.allow, strBytes "/demo/dev/null") := rfl
theorem ex_s53_02 : specEvalPathPolicy (strBytes "/DEMO/DEV/NULL") s53PolicyDefault = (.allow, strBytes "/DEMO/DEV/NULL") := rfl
theorem ex_s53_03 : specEvalPathPolicy (strBytes "/demo/dev/null/") s53PolicyDefault = (.denyProtected, strBytes "/demo/dev/null") := rfl
theorem ex_s53_04 : specEvalPathPolicy (strBytes "/demo/dev/./null") s53PolicyDefault = (.denyProtected, strBytes "/demo/dev/null") := rfl
theorem ex_s53_05 : specEvalPathPolicy (strBytes "/demo/dev/null\n") s53PolicyDefault = (.denyProtected, strBytes "/demo/dev/null\n") := rfl
theorem ex_s53_06 : specEvalPathPolicy (strBytes "/demo/x/../.demo-keys/../ok") s53PolicyDefault = (.denyProtected, strBytes "/demo/ok") := rfl
theorem ex_s53_07 : specEvalPathPolicy (strBytes "/demo/secrets/token.txt") s53PolicyDefault = (.denyDenylist, strBytes "/demo/secrets/token.txt") := rfl
theorem ex_s53_08 : specEvalPathPolicy (strBytes "/demo/secrets/app/a/b.conf") s53PolicyDefault = (.allow, strBytes "/demo/secrets/app/a/b.conf") := rfl
theorem ex_s53_09 : specEvalPathPolicy (strBytes "/a//b/./c/") s53PolicyDefault = (.allow, strBytes "/a/b/c") := rfl
theorem ex_s53_10 : specEvalPathPolicy (strBytes "/a/..") s53PolicyDefault = (.allow, strBytes "/") := rfl
theorem ex_s53_11 : specEvalPathPolicy (strBytes "/..") s53PolicyDefault = (.refusedEscapesRoot, []) := rfl
theorem ex_s53_12 : specEvalPathPolicy (strBytes "demo") s53PolicyDefault = (.refusedRelative, []) := rfl
theorem ex_s53_13 : specEvalPathPolicy [0xFF] s53PolicyDefault = (.refusedRelative, []) := rfl
theorem ex_s53_14 : specEvalPathPolicy [0x2F, 0x78, 0xFF] s53PolicyDefault = (.refusedInvalidUtf8, []) := rfl
theorem ex_s53_15 : specEvalPathPolicy (strBytes "/a]") s53PolicyDefault = (.refusedWildcard, []) := rfl

theorem ex_s53_allow_01 : specEvalPathPolicy (strBytes "/demo/secrets/token.txt") s53PolicyAllow = (.allow, strBytes "/demo/secrets/token.txt") := rfl
theorem ex_s53_allow_02 : specEvalPathPolicy (strBytes "/demo/private/x") s53PolicyAllow = (.denyRule, strBytes "/demo/private/x") := rfl
theorem ex_s53_allow_03 : specEvalPathPolicy (strBytes "/other") s53PolicyAllow = (.denyNotAllowlisted, strBytes "/other") := rfl
theorem ex_s53_allow_04 : specEvalPathPolicy (strBytes "/demo/dev/tty") s53PolicyAllow = (.denyProtected, strBytes "/demo/dev/tty") := rfl

/-! ### Section 6.2 printed lexer examples (all 26 rows) -/

theorem ex_s62_01 : specLex (strBytes "a \"\\\\\" b") = .ok [[strBytes "a", strBytes "\\", strBytes "b"]] := rfl
theorem ex_s62_02 : specLex (strBytes "a\"\\q\"") = .ok [[strBytes "a\\q"]] := rfl
theorem ex_s62_03 : specLex (strBytes "a\"\\$\"") = .error (.dquoteExpansion, 0x24) := rfl
theorem ex_s62_04 : specLex (strBytes "a\"b\"c '' d") = .ok [[strBytes "abc", [], strBytes "d"]] := rfl
theorem ex_s62_05 : specLex (strBytes "\"\"#") = .ok [[strBytes "#"]] := rfl
theorem ex_s62_06 : specLex (strBytes "#a") = .error (.comment, 0x00) := rfl
theorem ex_s62_07 : specLex (strBytes "a#b") = .ok [[strBytes "a#b"]] := rfl
theorem ex_s62_08 : specLex (strBytes "cat f 2>/dev/null | wc") = .ok [[strBytes "cat", strBytes "f"], [strBytes "wc"]] := rfl
theorem ex_s62_09 : specLex (strBytes "a >\t/dev/null") = .ok [[strBytes "a"]] := rfl
theorem ex_s62_10 : specLex (strBytes "a >>/dev/null|b") = .ok [[strBytes "a"], [strBytes "b"]] := rfl
theorem ex_s62_11a : specLex (strBytes "a >&2") = .ok [[strBytes "a"]] := rfl
theorem ex_s62_11b : specLex (strBytes "a &>/dev/null") = .ok [[strBytes "a"]] := rfl
theorem ex_s62_12 : specLex (strBytes "a &>&1") = .error (.ampersand, 0x00) := rfl
theorem ex_s62_13 : specLex (strBytes "a x>/dev/null") = .error (.redirect, 0x00) := rfl
theorem ex_s62_14 : specLex (strBytes "\"a\">/dev/null") = .error (.redirect, 0x00) := rfl
theorem ex_s62_15 : specLex (strBytes "a 1>2") = .error (.redirect, 0x00) := rfl
theorem ex_s62_16 : specLex (strBytes "a >/dev/null;") = .error (.redirect, 0x00) := rfl
theorem ex_s62_17a : specLex (strBytes "a||b") = .error (.emptyStage, 0x00) := rfl
theorem ex_s62_17b : specLex (strBytes "| a") = .error (.emptyStage, 0x00) := rfl
theorem ex_s62_18 : specLex (strBytes "a |") = .error (.emptyFinalStage, 0x00) := rfl
theorem ex_s62_19 : specLex (strBytes "ls * ;") = .error (.semicolon, 0x00) := rfl
theorem ex_s62_20 : specLex (strBytes "ls *|") = .error (.emptyFinalStage, 0x00) := rfl
theorem ex_s62_21a : specLex (strBytes "ls ~") = .error (.pathExpansion, 0x00) := rfl
theorem ex_s62_21b : specLex (strBytes "a=~") = .error (.pathExpansion, 0x00) := rfl
theorem ex_s62_22 : specLex (strBytes "'x'~") = .ok [[strBytes "x~"]] := rfl
theorem ex_s62_23 : specLex (strBytes "ls " ++ [0xFF, 0xFE]) = .ok [[strBytes "ls", [0xFF, 0xFE]]] := rfl
theorem ex_s62_24 : specLex [0x61, 0x00, 0x62] = .ok [[[0x61, 0x00, 0x62]]] := rfl
theorem ex_s62_25a : specLex [] = .ok [] := rfl
theorem ex_s62_25b : specLex (strBytes "2>/dev/null") = .ok [] := rfl

/-! ### Section 6.4 printed aggregation examples -/

theorem ex_s64_01 :
    specAggregatePipelineVerdict (strBytes "a | b | c") false
      [.read, .writeIrreversible, .writeReversible] =
    .ok { decision := .requiresApproval, tier := .writeIrreversible,
          denyKind := .none, cause := .aggregated, lexCode := 0x00, decisive := 2 } := rfl

theorem ex_s64_02 :
    specAggregatePipelineVerdict (strBytes "a | b | c") false
      [.unknown, .writeReversible, .secret] =
    .ok { decision := .deny, tier := .unknown,
          denyKind := .secretPath, cause := .aggregated, lexCode := 0x00, decisive := 2 } := rfl

end Gate.Spec.Examples
