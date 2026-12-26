import Gate

-- Exhaustive #print axioms check for every exported theorem in Gate

-- Gate/Core/Lexer.lean
#print axioms Gate.Core.skipDigits_ge
#print axioms Gate.Core.skipDigits_le
#print axioms Gate.Core.skipSpaces_ge
#print axioms Gate.Core.skipSpaces_le
#print axioms Gate.Core.execRedir_gt

-- Gate/Core/Utf8.lean
#print axioms Gate.Core.decodeUtf8Step_gt

-- Gate/Proofs/Glob.lean
#print axioms Gate.Proofs.execTokenizeLoop_eq
#print axioms Gate.Proofs.execTokenize_eq_specTokenize
#print axioms Gate.Proofs.execMatchTokensExact_iff
#print axioms Gate.Proofs.execHasSubtreeRootSuffix_iff
#print axioms Gate.Proofs.execMatchTokens_iff
#print axioms Gate.Proofs.execMatchKey_iff
#print axioms Gate.Proofs.execMatchKey_eq_specMatchKeyBool
#print axioms Gate.Proofs.execAnyGlobKey_iff
#print axioms Gate.Proofs.execAnyGlobKey_eq_specAnyBool

-- Gate/Proofs/L2.lean
#print axioms Gate.Proofs.l2_handleFrame_unrestricted
#print axioms Gate.Proofs.l2_handleFrame_bounded

-- Gate/Proofs/L3.lean
#print axioms Gate.Proofs.l3_evalPathPolicy_eq
#print axioms Gate.Proofs.l3_aggregatePipelineVerdict_eq
#print axioms Gate.Proofs.l3_handleFrame_eq_specHandleFrame
#print axioms Gate.Proofs.l3_handleFrame_within_caps

-- Gate/Proofs/L4.lean
#print axioms Gate.Proofs.l4_I1_evalPathPolicy
#print axioms Gate.Proofs.l4_I1_protected_dominance
#print axioms Gate.Proofs.l4_I2_evalPathPolicy
#print axioms Gate.Proofs.l4_I2_deny_monotonicity
#print axioms Gate.Proofs.l4_I2_explicit_deny_priority_eval
#print axioms Gate.Proofs.l4_I2_explicit_deny_priority
#print axioms Gate.Proofs.l4_op01_allow_nonvacuous
#print axioms Gate.Proofs.l4_I3_fail_closed
#print axioms Gate.Proofs.l4_I3_allow_complete
#print axioms Gate.Proofs.l4_I4_secret_dominance
#print axioms Gate.Proofs.l4_I4_raw_secret_dominance
#print axioms Gate.Proofs.l4_I4_conjunction

-- Gate/Proofs/Lexer.lean
#print axioms Gate.Proofs.specLexLoop_fuel_indep
#print axioms Gate.Proofs.execLexCommand_eq_specLex
#print axioms Gate.Proofs.countTotalTokens_eq
#print axioms Gate.Proofs.execCheckSegLimits_eq
#print axioms Gate.Proofs.execCheckSegLimits_iff
#print axioms Gate.Proofs.segBytesSum_cons
#print axioms Gate.Proofs.segsBytesSum_cons
#print axioms Gate.Proofs.execLexCommand_bytes_le

-- Gate/Proofs/Lower.lean
#print axioms Gate.Proofs.execLower_eq_specLower

-- Gate/Proofs/PathHelpers.lean
#print axioms Gate.Proofs.hasWildcardByteLoop_eq
#print axioms Gate.Proofs.hasWildcardByte_eq
#print axioms Gate.Proofs.isValidSafeEntryLoop_eq
#print axioms Gate.Proofs.isValidSafeEntry_eq
#print axioms Gate.Proofs.execIsValidPolicy_eq
#print axioms Gate.Proofs.execIsValidPolicy_iff
#print axioms Gate.Proofs.execCheckPathCaps_eq
#print axioms Gate.Proofs.execCanonicalize_eq
#print axioms Gate.Proofs.specCanonicalize_validUtf8
#print axioms Gate.Proofs.execCanonicalize_validUtf8
#print axioms Gate.Proofs.execCanonicalize_size_le
#print axioms Gate.Proofs.keyEqAsciiLoop_eq
#print axioms Gate.Proofs.keyEqAscii_eq
#print axioms Gate.Proofs.execIsSafeKey_eq
#print axioms Gate.Proofs.execProtKey_eq_specProtBool
#print axioms Gate.Proofs.execProtKey_iff

-- Gate/Proofs/Utf8.lean
#print axioms Gate.Proofs.byteArray_toList_length
#print axioms Gate.Proofs.execIsValidUtf8Loop_eq
#print axioms Gate.Proofs.execIsValidUtf8_eq
#print axioms Gate.Proofs.execIsValidUtf8_iff
#print axioms Gate.Proofs.execKeyLoop_eq
#print axioms Gate.Proofs.execKey_eq_specKey
#print axioms Gate.Proofs.execKey_isSome_iff
#print axioms Gate.Proofs.execIsBlankLoop_eq
#print axioms Gate.Proofs.execIsBlank_eq_specIsBlank
#print axioms Gate.Proofs.specIsBlank_iff
#print axioms Gate.Proofs.execIsBlank_iff

-- Gate/Proofs/WireHelpers.lean
#print axioms Gate.Proofs.readU8_eq
#print axioms Gate.Proofs.readU16BE_eq
#print axioms Gate.Proofs.readBytes_eq
#print axioms Gate.Proofs.readBytesListLoop_eq
#print axioms Gate.Proofs.readBytesList_eq
#print axioms Gate.Proofs.readClassesLoop_eq
#print axioms Gate.Proofs.readClasses_eq
#print axioms Gate.Proofs.decodeOp01_eq_spec
#print axioms Gate.Proofs.decodeOp02_eq_spec
#print axioms Gate.Proofs.decodeOp03_eq_spec
#print axioms Gate.Proofs.pushU16BE_toList
#print axioms Gate.Proofs.pushBytes_toList
#print axioms Gate.Proofs.pushTokens_toList
#print axioms Gate.Proofs.pushSegs_toList
#print axioms Gate.Proofs.encodeStatusOnly_toList
#print axioms Gate.Proofs.encodePathOk_toList
#print axioms Gate.Proofs.encodeLexErr_toList
#print axioms Gate.Proofs.encodeLexOk_toList
#print axioms Gate.Proofs.encodeAggOk_toList
#print axioms Gate.Proofs.specDecodeOp01_encodeOp01Req
#print axioms Gate.Proofs.decodeOp01_encodeOp01Req
#print axioms Gate.Proofs.decodeOp03_encodeOp03Req

-- Gate/Spec/Examples.lean
#print axioms Gate.Spec.Examples.ex_s3_lower_A
#print axioms Gate.Spec.Examples.ex_s3_lower_kelvin
#print axioms Gate.Spec.Examples.ex_s3_lower_I_dot
#print axioms Gate.Spec.Examples.ex_s4_01
#print axioms Gate.Spec.Examples.ex_s4_02
#print axioms Gate.Spec.Examples.ex_s4_03
#print axioms Gate.Spec.Examples.ex_s4_04
#print axioms Gate.Spec.Examples.ex_s4_05
#print axioms Gate.Spec.Examples.ex_s4_06
#print axioms Gate.Spec.Examples.ex_s4_07
#print axioms Gate.Spec.Examples.ex_s4_08
#print axioms Gate.Spec.Examples.ex_s4_09
#print axioms Gate.Spec.Examples.ex_s4_10
#print axioms Gate.Spec.Examples.ex_s4_11
#print axioms Gate.Spec.Examples.ex_s4_12a
#print axioms Gate.Spec.Examples.ex_s4_12b
#print axioms Gate.Spec.Examples.ex_s53_01
#print axioms Gate.Spec.Examples.ex_s53_02
#print axioms Gate.Spec.Examples.ex_s53_03
#print axioms Gate.Spec.Examples.ex_s53_04
#print axioms Gate.Spec.Examples.ex_s53_05
#print axioms Gate.Spec.Examples.ex_s53_06
#print axioms Gate.Spec.Examples.ex_s53_07
#print axioms Gate.Spec.Examples.ex_s53_08
#print axioms Gate.Spec.Examples.ex_s53_09
#print axioms Gate.Spec.Examples.ex_s53_10
#print axioms Gate.Spec.Examples.ex_s53_11
#print axioms Gate.Spec.Examples.ex_s53_12
#print axioms Gate.Spec.Examples.ex_s53_13
#print axioms Gate.Spec.Examples.ex_s53_14
#print axioms Gate.Spec.Examples.ex_s53_15
#print axioms Gate.Spec.Examples.ex_s53_allow_01
#print axioms Gate.Spec.Examples.ex_s53_allow_02
#print axioms Gate.Spec.Examples.ex_s53_allow_03
#print axioms Gate.Spec.Examples.ex_s53_allow_04
#print axioms Gate.Spec.Examples.ex_s62_01
#print axioms Gate.Spec.Examples.ex_s62_02
#print axioms Gate.Spec.Examples.ex_s62_03
#print axioms Gate.Spec.Examples.ex_s62_04
#print axioms Gate.Spec.Examples.ex_s62_05
#print axioms Gate.Spec.Examples.ex_s62_06
#print axioms Gate.Spec.Examples.ex_s62_07
#print axioms Gate.Spec.Examples.ex_s62_08
#print axioms Gate.Spec.Examples.ex_s62_09
#print axioms Gate.Spec.Examples.ex_s62_10
#print axioms Gate.Spec.Examples.ex_s62_11a
#print axioms Gate.Spec.Examples.ex_s62_11b
#print axioms Gate.Spec.Examples.ex_s62_12
#print axioms Gate.Spec.Examples.ex_s62_13
#print axioms Gate.Spec.Examples.ex_s62_14
#print axioms Gate.Spec.Examples.ex_s62_15
#print axioms Gate.Spec.Examples.ex_s62_16
#print axioms Gate.Spec.Examples.ex_s62_17a
#print axioms Gate.Spec.Examples.ex_s62_17b
#print axioms Gate.Spec.Examples.ex_s62_18
#print axioms Gate.Spec.Examples.ex_s62_19
#print axioms Gate.Spec.Examples.ex_s62_20
#print axioms Gate.Spec.Examples.ex_s62_21a
#print axioms Gate.Spec.Examples.ex_s62_21b
#print axioms Gate.Spec.Examples.ex_s62_22
#print axioms Gate.Spec.Examples.ex_s62_23
#print axioms Gate.Spec.Examples.ex_s62_24
#print axioms Gate.Spec.Examples.ex_s62_25a
#print axioms Gate.Spec.Examples.ex_s62_25b
#print axioms Gate.Spec.Examples.ex_s64_01
#print axioms Gate.Spec.Examples.ex_s64_02
#print axioms Gate.Spec.Examples.ex_d1_01
#print axioms Gate.Spec.Examples.ex_d1_02
#print axioms Gate.Spec.Examples.ex_d1_03
#print axioms Gate.Spec.Examples.ex_d1_04
#print axioms Gate.Spec.Examples.ex_d1_05
#print axioms Gate.Spec.Examples.ex_d1_06
#print axioms Gate.Spec.Examples.ex_d1_07
#print axioms Gate.Spec.Examples.ex_d1_08
#print axioms Gate.Spec.Examples.ex_d1_09
#print axioms Gate.Spec.Examples.ex_d1_10
#print axioms Gate.Spec.Examples.ex_d1_11
#print axioms Gate.Spec.Examples.ex_d1_root_no_prefix
#print axioms Gate.Spec.Examples.ex_d1_quad_star
#print axioms Gate.Spec.Examples.ex_d1_nonempty_prefix_matches_empty
#print axioms Gate.Spec.Examples.ex_d2_01
#print axioms Gate.Spec.Examples.ex_d2_02
#print axioms Gate.Spec.Examples.ex_d2_03
#print axioms Gate.Spec.Examples.ex_d2_04
#print axioms Gate.Spec.Examples.ex_d2_05
#print axioms Gate.Spec.Examples.ex_d2_06
#print axioms Gate.Spec.Examples.ex_d2_07
#print axioms Gate.Spec.Examples.ex_d3_lex_01
#print axioms Gate.Spec.Examples.ex_d3_lex_02
#print axioms Gate.Spec.Examples.ex_d3_lex_03
#print axioms Gate.Spec.Examples.ex_d3_lex_04
#print axioms Gate.Spec.Examples.ex_d3_lex_05
#print axioms Gate.Spec.Examples.ex_d3_lex_06
#print axioms Gate.Spec.Examples.ex_d3_lex_07
#print axioms Gate.Spec.Examples.ex_d3_lex_08
#print axioms Gate.Spec.Examples.ex_d3_lex_09
#print axioms Gate.Spec.Examples.ex_d3_lex_10
#print axioms Gate.Spec.Examples.ex_d3_lex_11
#print axioms Gate.Spec.Examples.ex_d3_lex_12
#print axioms Gate.Spec.Examples.ex_d3_lex_13
#print axioms Gate.Spec.Examples.ex_d3_agg_01
#print axioms Gate.Spec.Examples.ex_d3_agg_02
#print axioms Gate.Spec.Examples.ex_d3_agg_03
#print axioms Gate.Spec.Examples.ex_d3_agg_04
#print axioms Gate.Spec.Examples.ex_d4_01
#print axioms Gate.Spec.Examples.ex_d4_02
#print axioms Gate.Spec.Examples.ex_d4_03
#print axioms Gate.Spec.Examples.ex_d4_04
#print axioms Gate.Spec.Examples.ex_d4_05
#print axioms Gate.Spec.Examples.ex_d4_06
#print axioms Gate.Spec.Examples.ex_d4_07
#print axioms Gate.Spec.Examples.ex_d4_08
#print axioms Gate.Spec.Examples.ex_d4_09
#print axioms Gate.Spec.Examples.ex_d5_01
#print axioms Gate.Spec.Examples.ex_d5_02
#print axioms Gate.Spec.Examples.ex_d5_03
#print axioms Gate.Spec.Examples.ex_d5_04
#print axioms Gate.Spec.Examples.ex_d5_05
#print axioms Gate.Spec.Examples.ex_d5_06
#print axioms Gate.Spec.Examples.ex_d5_07

-- Gate/Spec/Predicates.lean
#print axioms Gate.Spec.specLower_eq_list_find?
#print axioms Gate.Spec.specMatchTokensBool_iff
#print axioms Gate.Spec.specSubtreeRootPrefix?_eq_some_iff
#print axioms Gate.Spec.specMatchABool_iff
#print axioms Gate.Spec.specMatchKeyBool_iff
#print axioms Gate.Spec.specMatchBool_iff
#print axioms Gate.Spec.specAnyBool_iff
#print axioms Gate.Spec.specProtBool_iff
#print axioms Gate.Spec.list_dropWhile_length_le
#print axioms Gate.Spec.specRedir_length_lt
