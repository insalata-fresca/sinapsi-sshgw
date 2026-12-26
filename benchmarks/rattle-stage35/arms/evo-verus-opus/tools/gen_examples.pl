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
my @q=(['/demo/secrets/token.txt','DENY_DENYLIST',' (step D2; ALLOW before)'],['/demo/private/x','DENY_RULE'],['/other','DENY_NOT_ALLOWLISTED'],['/demo/dev/tty','DENY_PROTECTED']);
ex('5.3 with allow = ["/demo/**"]',"`$_->[0]` gives $_->[1]".($_->[2]//''),'eval('.sq($_->[0]).', policy_53_allow()) =~= ('.sprintf('0x%02Xu8',$v{$_->[1]}).', '.sq($_->[0]).')') for @q;
sub segs { my @s=@_; @s ? 'seq!['.join(', ',map{ls(@$_)}@s).']' : 'Seq::<Seq<Seq<u8>>>::empty()' }
my @l=(['a "\\\\\\\\" b',[['a','\\\\','b']]],['a"\\\\q"',[['a\\\\q']]],['a"b"c \'\' d',[['abc','','d']]],['""#',[['#']]],['a#b',[['a#b']]],['cat f 2>/dev/null \p wc',[['cat','f'],['wc']]],['a >\t/dev/null',[['a']]],['a >>/dev/null\pb',[['a'],['b']]],
 ['a >&2',[['a']]],['a &>/dev/null',[['a']]],["'x'~",[['x~']]],['ls \xFF\xFE',[['ls','\xFF\xFE']]],['a\x00b',[12,0,'LEX_CONTROL_CHAR (step D3; LEXED before)'],1],['',[]],['2>/dev/null',[]]);
sub lexed { my($s,$c,$r)=@_; ex($s,"`$c` is LEXED with ".scalar(@$r)." segment(s)",'lex('.sq($c).') =~~= LexResult::Lexed('.segs(@$r).')') }
sub lexerr { my($s,$c,$e,$d,$n)=@_; ex($s,"`$c` is $n",'lex('.sq($c).') =~~= LexResult::Error('.sprintf('0x%02Xu8, 0x%02Xu8',$e,$d).')') }
$_->[2] ? lexerr('6.2',$_->[0],@{$_->[1]}) : lexed('6.2',$_->[0],$_->[1]) for @l;
my @e=(['a"\\\\$"',2,0x24,'DQUOTE_EXPANSION'],['#a',7,0,'COMMENT'],['a &>&1',3,0,'AMPERSAND'],['a x>/dev/null',6,0,'REDIRECT'],['"a">/dev/null',6,0,'REDIRECT'],['a 1>2',6,0,'REDIRECT'],['a >/dev/null;',6,0,'REDIRECT'],['a\p\pb',5,0,'EMPTY_STAGE'],['\p a',5,0,'EMPTY_STAGE'],
 ['a \p',10,0,'EMPTY_FINAL_STAGE'],['ls * ;',4,0,'SEMICOLON'],['ls *\p',10,0,'EMPTY_FINAL_STAGE'],['ls ~',11,0,'PATH_EXPANSION'],['a=~',11,0,'PATH_EXPANSION']);
lexerr('6.2',@$_) for @e;
ex('6.4','classes [READ, WRITE_IRREVERSIBLE, WRITE_REVERSIBLE]','aggregate('.sq('a|b|c').', false, seq![0u8, 2u8, 1u8]) == AggResult::Decided(Verdict { decision: 1, tier: 2, deny_kind: 0, cause: 0, lex_code: 0, decisive: 2 })');
ex('6.4','classes [UNKNOWN, WRITE_REVERSIBLE, SECRET]','aggregate('.sq('a|b|c').', false, seq![4u8, 1u8, 5u8]) == AggResult::Decided(Verdict { decision: 0, tier: 3, deny_kind: 1, cause: 0, lex_code: 0, decisive: 2 })');
ex('5.2 step 3 (not a printed example)',"`$_->[0]`: braces are set notation in the prose, not wildcards",'eval('.sq($_->[0]).', policy_53()) =~= ('.sprintf('0x%02Xu8',$_->[1]).', '.sq($_->[2]).')') for (['/a{b}',0,'/a{b}'],['/a*',3,''],['/a?',3,''],['/a[',3,'']);
# Step D1: the table of D1.md. `pol1` is a policy whose lists are empty unless named.
sub pol1 { my %l=@_; 'Policy { '.join(', ',map{"$_: ".ls(@{$l{$_}//[]})}qw(protected safe global_deny global_allow_override allow deny)).' }' }
my @d1=([{protected=>['/demo/**']},'/demo','DENY_PROTECTED','/demo'],[{protected=>['/demo/**']},'/demo/','DENY_PROTECTED','/demo'],[{protected=>['/D?mo/**']},'/demo\n','DENY_PROTECTED','/demo\n'],
 [{protected=>['/demo/**']},'/demo\n\n','ALLOW','/demo\n\n'],[{protected=>['/demo/**']},'/demo/a\nb','ALLOW','/demo/a\nb'],[{protected=>['/demo/**/**']},'/demo','ALLOW','/demo'],[{protected=>['/demo/***']},'/demo','ALLOW','/demo'],
 [{protected=>['/demo/**']},'/a/../demo','DENY_PROTECTED','/demo'],[{protected=>['/demo/**'],safe=>['/demo']},'/demo/','DENY_PROTECTED','/demo'],[{allow=>['/demo/**']},'/demo','ALLOW','/demo'],[{global_deny=>['/demo/**']},'/demo','DENY_DENYLIST','/demo']);
for my $r (@d1){ my $l=$r->[0]; ex('D1',join(', ',map{"$_ = [`".join('`, `',@{$l->{$_}}).'`]'}sort keys %$l).": `$r->[1]` gives $r->[2]",'eval('.sq($r->[1]).', '.pol1(%$l).') =~= ('.sprintf('0x%02Xu8',$v{$r->[2]}).', '.sq($r->[3]).')'); }
ex('D1 (sentence, not a table row)',"glob `$_->[0]` on `$_->[1]`: ".($_->[2]?'match':'no match'), ($_->[2]?'':'!').'glob_match('.sq($_->[0]).', '.sq($_->[1]).')') for (['/**','',0],['/demo/****','/demo',0],['**/**','',1],['/demo/**','/demo/',1],['/demo/**','/demox',0]);
# Step D2: the table of D2.md, path /demo; global_deny, global_allow_override, allow, deny, verdict.
for my $r (['/demo','','/demo','','DENY_DENYLIST'],['/demo/**','','/x','','DENY_DENYLIST'],['/demo','','/demo','/demo','DENY_RULE',' (step D5; DENY_DENYLIST before)'],['/demo/**','/demo','/x','','DENY_NOT_ALLOWLISTED'],
 ['/demo/**','/demo/**','/demo/**','','ALLOW'],['/demo','/demo','/demo','/demo','DENY_RULE'],['','/demo','','/demo','DENY_DENYLIST',' (step D5; ALLOW before)']){ my @n=qw(global_deny global_allow_override allow deny);
 my %l=map{$r->[$_] eq ''?():($n[$_]=>[$r->[$_]])}0..3; ex('D2',join(', ',map{$l{$_}?"$_ = [`$l{$_}[0]`]":()}@n).": `/demo` gives $r->[4]".($r->[5]//''),'eval('.sq('/demo').', '.pol1(%l).') =~= ('.sprintf('0x%02Xu8',$v{$r->[4]}).', '.sq('/demo').')'); }
# Step D3: both tables of D3.md.
lexerr('D3',@$_) for (['a\x00b',12,0,'LEX_CONTROL_CHAR'],["'a\\x1Fb'",12,0x1F,'LEX_CONTROL_CHAR'],['"a\x7F"',12,0x7F,'LEX_CONTROL_CHAR'],['*"\x01',12,1,'LEX_CONTROL_CHAR'],['"\x5C\x7F"',12,0x7F,'LEX_CONTROL_CHAR'],
 ['"\x5C"\x00',1,0,'ESCAPED_DQUOTE'],['\x5C\x00',8,0x5C,'CONTROL'],[';/\x00',4,0,'SEMICOLON'],['>/dev/null\x00',6,0,'REDIRECT'],['&',3,0,'AMPERSAND']);
lexed('D3','a\tb',[['a','b']]); lexed('D3',"'a\\nb'",[['a\nb']]); lexerr('D3','a\x0Db',8,13,'CONTROL');
ex('D3',"opcode 0x03, `$_->[0]`, rawSecretHit $_->[1]: denyKind $_->[2], cause $_->[3], lexCode $_->[4]",'aggregate('.sq($_->[0]).', '.($_->[1]?'true':'false').', Seq::<u8>::empty()) == AggResult::Decided(Verdict { decision: 0, tier: 3, deny_kind: '."$_->[2], cause: $_->[3], lex_code: $_->[4], decisive: 0xFFFF })")
 for (["'\\x00'",0,2,3,12],["'\\x00'",1,1,3,12],['\x0B',0,2,2,0],['\xFF\x01',0,2,1,0]);
# Step D4: the table of D4.md. Command, raw flag, classes, then status or decision, tier, denyKind, cause, lexCode, decisive.
for my $r (['a',0,[0],2,0,0,0,0,0xFFFF],['a',1,[0],0,3,1,0,0,0xFFFF],['a\x7Cb',1,[3,1],0,3,1,0,0,0xFFFF],['a\x7Cb\x7Cc',1,[3,5,5],0,3,1,0,0,1],['a\x00',1,[5],0,3,1,3,12,0xFFFF],['\xFF',1,[],0,3,1,1,0,0xFFFF],['\x0B',1,[5],0,3,1,2,0,0xFFFF],['2>/dev/null',1,[],0,3,1,4,0,0xFFFF],['a',1,[],5]){
 my($c,$raw,$k,@v)=@$r; my $want= @v==1 ? "AggResult::Status($v[0])" : sprintf('AggResult::Decided(Verdict { decision: %d, tier: %d, deny_kind: %d, cause: %d, lex_code: %d, decisive: 0x%04X })',@v);
 ex('D4',"`$c`, rawSecretHit $raw, classes [".join(', ',@$k).']: '.(@v==1?'CLASS_COUNT_MISMATCH':sprintf('decision %d, denyKind %d, cause %d, lexCode %02X, index %04X',@v[0,2,3,4,5])),'aggregate('.sq($c).', '.($raw?'true':'false').', '.(@$k?'seq!['.join(', ',map{$_.'u8'}@$k).']':'Seq::<u8>::empty()').") == $want"); }
# Step D5: the table of D5.md, path /demo; protected, deny, global_deny, global_allow_override, allow, verdict.
for my $r (['','/demo','','/demo','','DENY_DENYLIST'],['','/demo/**','/demo/**','/demo/**','','DENY_DENYLIST'],['','/demo/**','','/demo/**','/x','DENY_RULE'],['','/demo/**','/demo/**','','/demo/**','DENY_RULE'],
 ['','','/demo/**','/demo','/x','DENY_NOT_ALLOWLISTED'],['','','/demo/**','/demo','/demo/**','ALLOW'],['/demo/**','/demo/**','','/demo/**','/demo/**','DENY_PROTECTED']){ my @n=qw(protected deny global_deny global_allow_override allow);
 my %l=map{$r->[$_] eq ''?():($n[$_]=>[$r->[$_]])}0..4; ex('D5',join(', ',map{$l{$_}?"$_ = [`$l{$_}[0]`]":()}@n).": `/demo` gives $r->[5]",'eval('.sq('/demo').', '.pol1(%l).') =~= ('.sprintf('0x%02Xu8',$v{$r->[5]}).', '.sq('/demo').')'); }
print "// GENERATED by tools/gen_examples.pl. Every printed example of sections 3, 4, 5.3, 6.2 and 6.4 of the\n// specification, evaluated on the formal definitions by the prover (`compute_only`: no SMT, no trust in the core).\n// In the comments `\\p` stands for the byte `|`.\nuse vstd::prelude::*;\nuse crate::defs::*;\nuse crate::model::*;\n\nverus! {\n\n";
print "/// The policy of section 5.3.\npub open spec fn policy_53() -> Policy {\n    ".pol([])."\n}\n\n/// The same with allow = [\"/demo/**\"].\npub open spec fn policy_53_allow() -> Policy {\n    ".pol(['/demo/**'])."\n}\n\n";
print @out, "} // verus!\n";
