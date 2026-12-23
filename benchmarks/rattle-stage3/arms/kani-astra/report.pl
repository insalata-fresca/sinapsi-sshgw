use strict;
use warnings;
sub slurp {open my $f,'<',shift or die $!; local $/;return <$f>}
sub row {my $f=shift; print $f join("\t",@_),"\n"}
my %b=(
 raw_response=>['L2 L3 raw','9 6 - - - sym - - 3 3 3 sym','raw'],
 raw_safety=>['L2 raw','14 11 - - - sym - - 6 6 8 sym','raw'],
 fail_closed_and_secret=>['L4 I3 I4','11 3 - - - sym - - 2 2 2 excluded','03 all valid flag and class encodings; command 0..3 and classes 0..2 together'],
 protected_and_append=>['L4 I1 I2','-26 - -2 -2 -1 0,0,1,1,0 -1 -1 - - - excluded','// or /. before 26 B; after 35 B 5 globs 1,1,1,1,1; one arbitrary byte per entry'],
 default_append=>['L4 I1 I2','-31 - -1 -3 -1 1,1,1,0,1 -1 -1 - - - excluded','/ before 31 B; after 40 B 6 globs 2,2,1,0,2; one arbitrary byte per entry'],
 policy_bytes=>['L2 L3 path','-32 - -2 -4 -1 1,1,1,0,1 -1 -1 - - - excluded','/. default 32 B; also allowlist 35 B 5 globs 1,1,1,1,1; arbitrary byte per entry'],
 three_byte_paths=>['L2 L3 path','-18 - -3 - - sym - - - - - excluded','01 three arbitrary path bytes, all six lists empty'],
 wide_pipeline=>['L2 L3 L4 I3 I4','-62 -37 - - - sym - - -19 -19 -19 sym','03 nineteen copies of a joined by |; valid flag; arbitrary class bytes (bad enums only)'],
 printed_examples=>['G11 validation','- - - - - concrete - - - - - excluded','fixed example set in src/examples.rs; no symbolic frame dimensions']
);
my (%src,%counts,%assume,%cover,%uw,%solver);
for my $path (sort glob('src/*.rs'), sort glob('tests/*.rs')){
 my ($mod)=$path=~m{/([a-z_]+)\.rs$};my ($proof,$k,$sol,$name,$spec)=(0,0,'CaDiCaL','',0);
 my $line=0;
 for my $s (split /\n/,slurp($path)){
 ++$line;
 if($s=~/^#\[kani::proof/){$proof=1;$sol='CaDiCaL';$k=0}
 $k=$1 if $s=~/kani::unwind\((\d+)\)/;
 $sol='MiniSAT' if $s=~/kani::solver\(minisat\)/;
 if($proof && $s=~/^fn (\w+)\(/){
 $name=$1;die if !$k || $src{$name};$src{$name}=[$mod.'::'.$name,"$path:$line"];$uw{$name}=$k;$solver{$name}=$sol;$proof=0;
 }
 if($s=~/kani::assume\(/){push @{$assume{$name}},"$path:$line"}
 if($s=~/kani::cover!/){$cover{$name}++}
 my $bucket='Specification';
 if($mod eq 'main'){$bucket='TCB shim'}
 if($mod eq 'lower'){$bucket='Generated'}
 if($mod eq 'lib' && $line<=151 || $mod eq 'path' && $line<=220 || $mod eq 'lex'){$bucket='Executable'}
 if($mod eq 'differential' || $mod eq 'spec' || $mod eq 'path' && $line>=221 || $mod eq 'lib' && $line>=152 && $line<=153){$bucket='Tests'}
 if($mod eq 'proofs' || $mod eq 'validation' && $line>=59 || $mod eq 'lib' && $line>=162 && $line<=163){
 $spec=1 if $s=~/assert!|kani::(?:assume|cover!)|let (?:protected|allow|passed|secret|read|lex|\(valid, blank\)) =|(?:read|secret|ok) [|&]=/;
 $bucket=$spec?'Specification':'Proof or harness';
 $spec=0 if $s=~/;\s*$/;
 }
 for my $label ($bucket,($bucket=~/Tests|Generated/?():('Total')),($bucket=~/Specification|TCB shim|Executable/?('Must-read'):())){
 $counts{$label}[0]++;$counts{$label}[1]++ if $s!~/^\s*(?:\/\/|$)/;
 $counts{$label}[2]+=length($s)?int((length($s)+99)/100):1;
 }
 }
}
open my $lc,'>','LINES.tsv' or die;row($lc,qw(bucket raw net wrapped));for(sort keys %counts){row($lc,$_ ,@{$counts{$_}})}
if(@ARGV && $ARGV[0] eq "--lines"){print scalar(keys %src)," source harnesses\n";exit}
my $list=slurp('kani-list.json');die unless $list eq slurp('harness_list.json');
my @names=$list=~/"([a-z_]+::[a-z_]+)"/g;
my $log=slurp('verify.log');my $total=keys %src;
die "list or summary" unless @names==$total && $log=~/Complete - $total successfully verified harnesses, 0 failures, $total total\.\s*$/;
open my $iv,'>','INVENTORY.tsv' or die;row($iv,qw(harness source log_start log_success covers));
open my $bo,'>','BOUNDS.tsv' or die;row($bo,qw(harness claim n_body n_cmd n_path n_rules n_glob rule_split n_safe n_safe_len n_seg n_tok n_cls malformed overcap generator unwind unwind_failures assumes covers checks solver seconds peak_rss));
my ($all,$checked)=(0,0);
for my $name (sort keys %src){
 my ($full,$at)=@{$src{$name}};die $full unless grep {$_ eq $full} @names;
 my ($pre,$text)=$log=~/\A(.*?)Checking harness \Q$full\E\.\.\.(.*?)(?=Checking harness |Manual Harness Summary:|\z)/s;
 die $full unless defined $text && $text=~/VERIFICATION:- SUCCESSFUL/;
 my $start=1+($pre=~tr/\n//);my ($upto)=split /VERIFICATION:- SUCCESSFUL/,$text;
 my $end=$start+($upto=~tr/\n//);
 my %status;while($text=~/- Status: (\w+)/g){$status{$1}++}
 my $n=$cover{$name};die "covers $full" unless $n && $status{SATISFIED}==$n && $text=~/$n of $n cover properties satisfied/;
 my $ok=$status{SUCCESS}||0;my $un=$status{UNREACHABLE}||0; my $cnt=$ok+$un;
 die "checks $full" unless $text=~/0 of $cnt failed/ && $text!~/- Status: (?:FAIL|UNSAT|UNDETERMINED)/;
 my ($time)=$text=~/Verification Time: ([\d.]+)s/;die "time" unless defined $time;
 row($iv,$full,$at,$start,$end,"$n/$n");
 my ($claim,$fields,$gen)=@{$b{$name}};my @f=split / /,$fields;die $name unless @f==12;
 for my $i(0..10){next if $i==5;$f[$i]=$f[$i] eq '-'?'fixed=0':$f[$i]=~/^-(\d+)/?"fixed=$1":"sym<=$f[$i]"}
 my @a=@{$assume{$name}||[]};
 row($bo,$full,$claim,@f,'excluded',$gen,$uw{$name},0,join(' ',scalar(@a),@a),"$n/$n","$ok/0/0/$un",$solver{$name},$time,'unreported');
 $all+=$n;$checked+=$ok;
}
print "$total harnesses, $all SATISFIED covers, $checked successful checks\n";
