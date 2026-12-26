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

-- Updated per D2 (supersedes D0 section 5.3 allowlist `/demo/secrets/token.txt` -> ALLOW; now DENY_DENYLIST)
theorem ex_s53_allow_01 : specEvalPathPolicy (strBytes "/demo/secrets/token.txt") s53PolicyAllow = (.denyDenylist, strBytes "/demo/secrets/token.txt") := rfl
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
set_option maxRecDepth 2000 in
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
-- Updated per D3 (supersedes D0 section 6.2 NUL success example; now LEX_CONTROL_CHAR 0x00)
theorem ex_s62_24 : specLex [0x61, 0x00, 0x62] = .error (.lexControlChar, 0x00) := rfl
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

/-! ### D1 printed examples (all 11 rows + non-prefix/non-recursive boundary checks) -/

private def emptyPolicy : Policy := {
  protectedRules := [], safe := [], globalDeny := [],
  globalAllowOverride := [], allow := [], deny := []
}

theorem ex_d1_01 :
    specEvalPathPolicy (strBytes "/demo") { emptyPolicy with protectedRules := [strBA "/demo/**"] } =
      (.denyProtected, strBytes "/demo") := rfl

theorem ex_d1_02 :
    specEvalPathPolicy (strBytes "/demo/") { emptyPolicy with protectedRules := [strBA "/demo/**"] } =
      (.denyProtected, strBytes "/demo") := rfl

theorem ex_d1_03 :
    specEvalPathPolicy (strBytes "/demo\n") { emptyPolicy with protectedRules := [strBA "/D?mo/**"] } =
      (.denyProtected, strBytes "/demo\n") := rfl

theorem ex_d1_04 :
    specEvalPathPolicy (strBytes "/demo\n\n") { emptyPolicy with protectedRules := [strBA "/demo/**"] } =
      (.allow, strBytes "/demo\n\n") := rfl

theorem ex_d1_05 :
    specEvalPathPolicy (strBytes "/demo/a\nb") { emptyPolicy with protectedRules := [strBA "/demo/**"] } =
      (.allow, strBytes "/demo/a\nb") := rfl

theorem ex_d1_06 :
    specEvalPathPolicy (strBytes "/demo") { emptyPolicy with protectedRules := [strBA "/demo/**/**"] } =
      (.allow, strBytes "/demo") := rfl

theorem ex_d1_07 :
    specEvalPathPolicy (strBytes "/demo") { emptyPolicy with protectedRules := [strBA "/demo/***"] } =
      (.allow, strBytes "/demo") := rfl

theorem ex_d1_08 :
    specEvalPathPolicy (strBytes "/a/../demo") { emptyPolicy with protectedRules := [strBA "/demo/**"] } =
      (.denyProtected, strBytes "/demo") := rfl

theorem ex_d1_09 :
    specEvalPathPolicy (strBytes "/demo/")
      { emptyPolicy with protectedRules := [strBA "/demo/**"], safe := [strBA "/demo"] } =
      (.denyProtected, strBytes "/demo") := rfl

theorem ex_d1_10 :
    specEvalPathPolicy (strBytes "/demo") { emptyPolicy with allow := [strBA "/demo/**"] } =
      (.allow, strBytes "/demo") := rfl

theorem ex_d1_11 :
    specEvalPathPolicy (strBytes "/demo") { emptyPolicy with globalDeny := [strBA "/demo/**"] } =
      (.denyDenylist, strBytes "/demo") := rfl

theorem ex_d1_root_no_prefix :
    specMatchBool (strBytes "/**") [] = false := rfl

theorem ex_d1_quad_star :
    specMatchBool (strBytes "/demo/****") (strBytes "/demo") = false := rfl

theorem ex_d1_nonempty_prefix_matches_empty :
    specMatchBool (strBytes "*/**") [] = true := rfl

/-! ### D2 printed examples (all 7 rows of D2.md) -/

theorem ex_d2_01 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo"], allow := [strBA "/demo"] } =
      (.denyDenylist, strBytes "/demo") := rfl

theorem ex_d2_02 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo/**"], allow := [strBA "/x"] } =
      (.denyDenylist, strBytes "/demo") := rfl

-- Updated per D5 (supersedes D2 row 3: explicit server deny now beats globalDeny -> DENY_RULE)
theorem ex_d2_03 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo"], allow := [strBA "/demo"], deny := [strBA "/demo"] } =
      (.denyRule, strBytes "/demo") := rfl

theorem ex_d2_04 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo"], allow := [strBA "/x"] } =
      (.denyNotAllowlisted, strBytes "/demo") := rfl

theorem ex_d2_05 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo/**"], allow := [strBA "/demo/**"] } =
      (.allow, strBytes "/demo") := rfl

theorem ex_d2_06 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo"], globalAllowOverride := [strBA "/demo"], allow := [strBA "/demo"], deny := [strBA "/demo"] } =
      (.denyRule, strBytes "/demo") := rfl

-- Updated per D5 (supersedes D2 row 7: globalAllowOverride no longer exempts explicit server deny -> DENY_DENYLIST)
theorem ex_d2_07 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalAllowOverride := [strBA "/demo"], deny := [strBA "/demo"] } =
      (.denyDenylist, strBytes "/demo") := rfl

/-! ### D3 printed examples (all 13 lexer rows + all 4 aggregation rows of D3.md) -/

theorem ex_d3_lex_01 : specLex [0x61, 0x00, 0x62] = .error (.lexControlChar, 0x00) := rfl
theorem ex_d3_lex_02 : specLex [0x27, 0x61, 0x1F, 0x62, 0x27] = .error (.lexControlChar, 0x1F) := rfl
theorem ex_d3_lex_03 : specLex [0x22, 0x61, 0x7F, 0x22] = .error (.lexControlChar, 0x7F) := rfl
theorem ex_d3_lex_04 : specLex [0x2A, 0x22, 0x01] = .error (.lexControlChar, 0x01) := rfl
theorem ex_d3_lex_05 : specLex [0x22, 0x5C, 0x7F, 0x22] = .error (.lexControlChar, 0x7F) := rfl
theorem ex_d3_lex_06 : specLex [0x22, 0x5C, 0x22, 0x00] = .error (.escapedDquote, 0x00) := rfl
theorem ex_d3_lex_07 : specLex [0x5C, 0x00] = .error (.control, 0x5C) := rfl
theorem ex_d3_lex_08 : specLex [0x3B, 0x2F, 0x00] = .error (.semicolon, 0x00) := rfl
theorem ex_d3_lex_09 : specLex (strBytes ">/dev/null" ++ [0x00]) = .error (.redirect, 0x00) := rfl
theorem ex_d3_lex_10 : specLex [0x26] = .error (.ampersand, 0x00) := rfl
theorem ex_d3_lex_11 : specLex [0x61, 0x09, 0x62] = .ok [[strBytes "a", strBytes "b"]] := rfl
theorem ex_d3_lex_12 : specLex (strBytes "'a\nb'") = .ok [[strBytes "a\nb"]] := rfl
theorem ex_d3_lex_13 : specLex [0x61, 0x0D, 0x62] = .error (.control, 0x0D) := rfl

theorem ex_d3_agg_01 :
    specAggregatePipelineVerdict [0x27, 0x00, 0x27] false [] =
    .ok { decision := .deny, tier := .unknown, denyKind := .classification,
          cause := .lexError, lexCode := 0x0C, decisive := decisiveNone } := rfl

theorem ex_d3_agg_02 :
    specAggregatePipelineVerdict [0x27, 0x00, 0x27] true [] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .lexError, lexCode := 0x0C, decisive := decisiveNone } := rfl

theorem ex_d3_agg_03 :
    specAggregatePipelineVerdict [0x0B] false [] =
    .ok { decision := .deny, tier := .unknown, denyKind := .classification,
          cause := .blank, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d3_agg_04 :
    specAggregatePipelineVerdict [0xFF, 0x01] false [] =
    .ok { decision := .deny, tier := .unknown, denyKind := .classification,
          cause := .invalidUtf8, lexCode := 0x00, decisive := decisiveNone } := rfl

/-! ### D4 printed examples (all 9 rows of D4.md) -/

theorem ex_d4_01 :
    specAggregatePipelineVerdict (strBytes "a") false [.read] =
    .ok { decision := .allow, tier := .read, denyKind := .none,
          cause := .aggregated, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d4_02 :
    specAggregatePipelineVerdict (strBytes "a") true [.read] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d4_03 :
    specAggregatePipelineVerdict (strBytes "a|b") true [.forbidden, .writeReversible] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d4_04 :
    specAggregatePipelineVerdict (strBytes "a|b|c") true [.forbidden, .secret, .secret] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .aggregated, lexCode := 0x00, decisive := 0x0001 } := rfl

theorem ex_d4_05 :
    specAggregatePipelineVerdict [0x61, 0x00] true [.secret] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .lexError, lexCode := 0x0C, decisive := decisiveNone } := rfl

theorem ex_d4_06 :
    specAggregatePipelineVerdict [0xFF] true [] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .invalidUtf8, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d4_07 :
    specAggregatePipelineVerdict [0x0B] true [.secret] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .blank, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d4_08 :
    specAggregatePipelineVerdict (strBytes "2>/dev/null") true [] =
    .ok { decision := .deny, tier := .unknown, denyKind := .secretPath,
          cause := .noSegments, lexCode := 0x00, decisive := decisiveNone } := rfl

theorem ex_d4_09 :
    specAggregatePipelineVerdict (strBytes "a") true [] =
    .error .classCountMismatch := rfl

/-! ### D5 printed examples (all 7 rows of D5.md) -/

theorem ex_d5_01 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with deny := [strBA "/demo"], globalAllowOverride := [strBA "/demo"] } =
      (.denyDenylist, strBytes "/demo") := rfl

theorem ex_d5_02 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with deny := [strBA "/demo/**"], globalDeny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo/**"] } =
      (.denyDenylist, strBytes "/demo") := rfl

theorem ex_d5_03 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with deny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo/**"], allow := [strBA "/x"] } =
      (.denyRule, strBytes "/demo") := rfl

theorem ex_d5_04 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with deny := [strBA "/demo/**"], globalDeny := [strBA "/demo/**"], allow := [strBA "/demo/**"] } =
      (.denyRule, strBytes "/demo") := rfl

theorem ex_d5_05 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo"], allow := [strBA "/x"] } =
      (.denyNotAllowlisted, strBytes "/demo") := rfl

theorem ex_d5_06 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with globalDeny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo"], allow := [strBA "/demo/**"] } =
      (.allow, strBytes "/demo") := rfl

theorem ex_d5_07 :
    specEvalPathPolicy (strBytes "/demo")
      { emptyPolicy with protectedRules := [strBA "/demo/**"], deny := [strBA "/demo/**"], globalAllowOverride := [strBA "/demo/**"], allow := [strBA "/demo/**"] } =
      (.denyProtected, strBytes "/demo") := rfl

end Gate.Spec.Examples
