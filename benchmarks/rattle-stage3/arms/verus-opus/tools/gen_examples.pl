#!/usr/bin/perl
# Generates core/examples.rs: every printed example of sections 4, 5.3, 6.2 and 6.4, evaluated by the prover.
use strict; use warnings;
my $n=0; my @out;
sub un { my $s=shift; $s =~ s/\\x([0-9A-Fa-f]{2})|\\(n|t|\\|p)/defined $1 ? chr(hex $1) : {n=>"\n",t=>"\t","\\"=>"\\",p=>"|"}->{$2}/ge; $s }
sub sq { my $s=un(shift); length $s ? 'seq!['.join(', ',map{sprintf '0x%02Xu8',ord}split //,$s).']' : 'Seq::<u8>::empty()' }
sub ls { my @l=@_; @l ? 'seq!['.join(', ',map{sq($_)}@l).']' : 'Seq::<Seq<u8>>::empty()' }
sub ex { my($sec,$text,$prop)=@_; $n++; $text =~ s{\\\\}{\\}g; push @out, "// $sec: $text\nproof fn example_$n()\n    ensures $prop,\n{\n    assert($prop) by (compute_only);\n}\n\n"; }
my @g=( # glob, input, match
 ['/demo/**','/demo/a\nb',0],['/demo/*','/demo/a\nb',1],['/demo/**','/demo/a\n',1],['/demo/**','/demo/a\n\n',0],['/demo/*','/demo/',1],['**/x','/x',1],
 ['/demo/?','/demo/\xF0\x9F\x98\x80',0],['/demo/??','/demo/\xF0\x9F\x98\x80',1],['**/*.key','/demo/a.\xE2\x84\xAAey',1],['/i','/\xC4\xB0',0],['/DEMO/A','/demo/a',1],['','',1],['','\n',1]);
ex('4',"glob `$_->[0]` on `$_->[1]`: ".($_->[2]?'match':'no match'), ($_->[2]?'':'!').'glob_match('.sq($_->[0]).', '.sq($_->[1]).')') for @g;
ex('4','`***` is DSTAR STAR','tokenize(seq![0x2Au16, 0x2Au16, 0x2Au16]) =~= seq![Tok::DStar, Tok::Star]');
ex('4','`****` is DSTAR DSTAR','tokenize(seq![0x2Au16, 0x2Au16, 0x2Au16, 0x2Au16]) =~= seq![Tok::DStar, Tok::DStar]');
ex('3','`A` to `a`','lower(0x41) == 0x61'); ex('3','U+212A to `k`','lower(0x212A) == 0x6B'); ex('3','U+0130 to itself','lower(0x0130) == 0x0130');
ex('3','U+10400 is not folded','key(seq![0xF0u8, 0x90u8, 0x90u8, 0x80u8]) =~= seq![0xD801u16, 0xDC00u16]');
sub pol { my $a=shift; "Policy {\n        protected: ".ls('/demo/dev/**','**/.demo-keys/**').",\n        safe: ".ls('/demo/dev/null').",\n        global_deny: ".ls('**/secrets/**').",\n        global_allow_override: ".ls('**/app/**/*.conf').",\n        allow: ".ls(@$a).",\n        deny: ".ls('/demo/private/**').",\n    }"; }
my $A=0; my %v=(ALLOW=>0,REFUSED_RELATIVE=>1,REFUSED_INVALID_UTF8=>2,REFUSED_WILDCARD=>3,REFUSED_ESCAPES_ROOT=>4,DENY_PROTECTED=>5,DENY_NOT_ALLOWLISTED=>6,DENY_RULE=>7,DENY_DENYLIST=>8);
my @p=(['/demo/dev/null','ALLOW','/demo/dev/null'],['/DEMO/DEV/NULL','ALLOW','/DEMO/DEV/NULL'],['/demo/dev/null/','DENY_PROTECTED','/demo/dev/null'],['/demo/dev/./null','DENY_PROTECTED','/demo/dev/null'],
 ['/demo/dev/null\n','DENY_PROTECTED','/demo/dev/null\n'],['/demo/x/../.demo-keys/../ok','DENY_PROTECTED','/demo/ok'],['/demo/secrets/token.txt','DENY_DENYLIST','/demo/secrets/token.txt'],
 ['/demo/secrets/app/a/b.conf','ALLOW','/demo/secrets/app/a/b.conf'],['/a//b/./c/','ALLOW','/a/b/c'],['/a/..','ALLOW','/'],['/..','REFUSED_ESCAPES_ROOT',''],['demo','REFUSED_RELATIVE',''],['\xFF','REFUSED_RELATIVE',''],['/x\xFF','REFUSED_INVALID_UTF8',''],['/a]','REFUSED_WILDCARD','']);
ex('5.3',"`$_->[0]` gives $_->[1] and canonical `$_->[2]`",'eval('.sq($_->[0]).', policy_53()) =~= ('.sprintf('0x%02Xu8',$v{$_->[1]}).', '.sq($_->[2]).')') for @p;
my @q=(['/demo/secrets/token.txt','ALLOW'],['/demo/private/x','DENY_RULE'],['/other','DENY_NOT_ALLOWLISTED'],['/demo/dev/tty','DENY_PROTECTED']);
ex('5.3 with allow = ["/demo/**"]',"`$_->[0]` gives $_->[1]",'eval('.sq($_->[0]).', policy_53_allow()) =~= ('.sprintf('0x%02Xu8',$v{$_->[1]}).', '.sq($_->[0]).')') for @q;
sub segs { my @s=@_; @s ? 'seq!['.join(', ',map{ls(@$_)}@s).']' : 'Seq::<Seq<Seq<u8>>>::empty()' }
my @l=(['a "\\\\\\\\" b',[['a','\\\\','b']]],['a"\\\\q"',[['a\\\\q']]],['a"b"c \'\' d',[['abc','','d']]],['""#',[['#']]],['a#b',[['a#b']]],['cat f 2>/dev/null \p wc',[['cat','f'],['wc']]],['a >\t/dev/null',[['a']]],['a >>/dev/null\pb',[['a'],['b']]],
 ['a >&2',[['a']]],['a &>/dev/null',[['a']]],["'x'~",[['x~']]],['ls \xFF\xFE',[['ls','\xFF\xFE']]],['a\x00b',[['a\x00b']]],['',[]],['2>/dev/null',[]]);
ex('6.2',"`$_->[0]` is LEXED with ".scalar(@{$_->[1]})." segment(s)",'lex('.sq($_->[0]).') =~~= LexResult::Lexed('.segs(@{$_->[1]}).')') for @l;
my @e=(['a"\\\\$"',2,0x24,'DQUOTE_EXPANSION'],['#a',7,0,'COMMENT'],['a &>&1',3,0,'AMPERSAND'],['a x>/dev/null',6,0,'REDIRECT'],['"a">/dev/null',6,0,'REDIRECT'],['a 1>2',6,0,'REDIRECT'],['a >/dev/null;',6,0,'REDIRECT'],['a\p\pb',5,0,'EMPTY_STAGE'],['\p a',5,0,'EMPTY_STAGE'],
 ['a \p',10,0,'EMPTY_FINAL_STAGE'],['ls * ;',4,0,'SEMICOLON'],['ls *\p',10,0,'EMPTY_FINAL_STAGE'],['ls ~',11,0,'PATH_EXPANSION'],['a=~',11,0,'PATH_EXPANSION']);
ex('6.2',"`$_->[0]` is $_->[3]",'lex('.sq($_->[0]).') =~~= LexResult::Error('.sprintf('0x%02Xu8, 0x%02Xu8',$_->[1],$_->[2]).')') for @e;
ex('6.4','classes [READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE]','aggregate('.sq('a|b|c').', false, seq![0u8, 2u8, 1u8]) == AggResult::Decided(Verdict { decision: 1, tier: 2, deny_kind: 0, cause: 0, lex_code: 0, decisive: 2 })');
ex('6.4','classes [UNKNOWN, WRITE_REVERSIBLE, SECRET]','aggregate('.sq('a|b|c').', false, seq![4u8, 1u8, 5u8]) == AggResult::Decided(Verdict { decision: 0, tier: 3, deny_kind: 1, cause: 0, lex_code: 0, decisive: 2 })');
ex('5.2 step 3 (not a printed example)',"`$_->[0]`: braces are set notation in the prose, not wildcards",'eval('.sq($_->[0]).', policy_53()) =~= ('.sprintf('0x%02Xu8',$_->[1]).', '.sq($_->[2]).')') for (['/a{b}',0,'/a{b}'],['/a*',3,''],['/a?',3,''],['/a[',3,'']);
print "// GENERATED by tools/gen_examples.pl. Every printed example of sections 3, 4, 5.3, 6.2 and 6.4 of the\n// specification, evaluated on the formal definitions by the prover (`compute_only`: no SMT, no trust in the core).\n// In the comments `\\p` stands for the byte `|`.\nuse vstd::prelude::*;\nuse crate::defs::*;\nuse crate::model::*;\n\nverus! {\n\n";
print "/// The policy of section 5.3.\npub open spec fn policy_53() -> Policy {\n    ".pol([])."\n}\n\n/// The same with allow = [\"/demo/**\"].\npub open spec fn policy_53_allow() -> Policy {\n    ".pol(['/demo/**'])."\n}\n\n";
print @out, "} // verus!\n";
