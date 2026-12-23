#!/usr/bin/perl
# INVENTORY.tsv: every function of core/*.rs, taken from the source, matched by name in out/verify.json.
use strict; use warnings; my(%j,%d); my $bd=0;
open my $h,'<','out/verify.json' or die; while(<$h>){ if(/"function": "gate_core::([^"]+)"/){ $j{$1}=[$.,'?']; my $k=$1; while(<$h>){ if(/"success": (\w+)/){ $j{$k}[1]=$1; last } } } elsif(/^    "gate_core::([^"]+)": \{/){ $d{$1}=$. } }
print "item\tkind\tsource\tverify.json line (function breakdown)\tresult\n"; my($miss,%n)=(0);
for my $f (glob 'core/*.rs'){ my($m)=$f=~m{core/(\w+)\.rs}; $m=$m eq 'lib'?'':"${m}::"; open my $s,'<',$f; my $im='';
  while(<$s>){ $im="$1::" if /^impl (\w+)/; $im='' if /^\}/; next unless /^\s*(pub )?(open )?(proof |spec )?fn (\w+)/; my($k,$q)=(($3//'exec '),"$m$im$4"); $k=~s/ //; my $r=$j{$q};
    my($w,$res)= $r ? ($r->[0], $r->[1] eq 'true'?'verified':'FAILED') : $k eq 'spec' ? ('no obligation'.($d{$q}?" (func-details line $d{$q})":''),'definition without decreases: nothing to prove') : ('MISSING','MISSING');
    $miss++ if $res=~/MISSING|FAILED/; $n{$k}++; delete $j{$q}; print "gate_core::$q\t$k\t$f:$.\t$w\t$res\n"; } }
print STDERR "exec $n{exec}, proof $n{proof}, spec $n{spec}; missing or failed: $miss; breakdown entries without a source item: ".join(' ',sort keys %j)."\n"; exit($miss?1:0);
