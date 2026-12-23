#!/usr/bin/perl
# Line buckets of brief section 6. Output: bucket, file, raw, net, wrapped.
# defs.rs and model.rs and exported contracts are Specification; private contracts, invariants, asserts and ghost code are Proof.
use strict; use warnings; my %t; my @o=('TCB shim','Specification','Executable','Proof or harness','Tests','Generated');
sub add { my($b,$f,$l)=@_; my $r=$t{$b}{$f}//=[0,0,0]; $r->[0]++; if($l=~/\S/ && $l!~m{^\s*//}){ $r->[1]++; $r->[2]+= length($l)>100 ? int((length($l)+99)/100) : 1; } }
for my $f (@ARGV){ open my $h,'<',$f or die $f; chomp(my @l=<$h>);
  if($f=~/^shim/){ add('TCB shim',$f,$_) for @l; next } if($f=~/^tests|^tools|\.sh$/){ add('Tests',$f,$_) for @l; next }
  if($f=~/lower_table/){ add('Generated',$f,$_) for @l; next }
  my($item,$sec,$pend,$gd)=('','body','',0); my @wait;
  my $def = $f=~/defs|model/ ? 'Specification' : $f=~/validate|examples|invariants/ ? 'Proof or harness' : 'Executable';
  for my $l (@l){
    if($item eq '' && $l=~/^\s*(\/\/|$)|^\s*#/){ push @wait,$l; next }
    if($item eq ''){
      if($l=~/^(\s*)(pub )?(open )?(proof |spec )?fn (\w+)/){ my($ind,$pub,$m,$nm)=($1,$2,$4//'',$5); $item=$m=~/spec/?'spec':$m=~/proof/?($nm=~/^theorem|^match_is|^any_is/?'thm':'proof'):($pub?'pexec':'exec'); $sec='sig'; $gd=$ind; }
      else { my $b= $l=~/ensures|requires/?'Specification':$def; add($b,$f,$_) for @wait,$l; @wait=(); next }
    }
    my $b;
    if($item eq 'spec'){ $b='Specification' } elsif($item eq 'proof'){ $b='Proof or harness' }
    elsif($item eq 'thm'){ $b=$sec eq 'body2'?'Proof or harness':'Specification'; }
    else {
      if($sec eq 'sig' && $l=~/^\s*(requires|ensures)/){ $sec='contract' }
      if($sec eq 'contract' && $l!~/^\Q$gd\E\{/){ $b=$item eq 'pexec'?'Specification':'Proof or harness' }
      elsif($sec eq 'inv' && $l!~/^\s*\{\s*$/){ $b='Proof or harness' }
      elsif($sec eq 'inv'){ $sec='body'; $b='Executable' }
      elsif($pend ne ''){ $b='Proof or harness'; $pend='' if $l=~/^\Q$pend\E[\}\)]/ }
      elsif($sec eq 'body' && $l=~/^\s*invariant\b/){ $sec='inv'; $b='Proof or harness' }
      elsif($sec eq 'body' && $l=~/^(\s*)(proof \{|assert\b|assert\(|let ghost)/){ $b='Proof or harness'; my $i=$1; $pend=$i if $l!~/;\s*(\/\/.*)?$|\}\s*$/ }
      else { $b='Executable' }
    }
    add($b,$f,$_) for @wait,$l; @wait=();
    if($l=~/^\Q$gd\E\{\s*$/){ $sec=$item eq 'thm'?'body2':'body' }
    if($l=~/^\Q$gd\E\}/ || ($sec eq 'sig' && $l=~/\}\s*$/ && $l=~/^\Q$gd\E(pub |spec |open |proof |fn )/)){ $item=''; $sec='body'; $pend='' }
  }
  add($def,$f,$_) for @wait;
}
print "bucket\tfile\traw\tnet\twrapped\n"; my @s=(0,0,0); my $all=0;
for my $b (@o){ my @u=(0,0,0); for my $f (sort keys %{$t{$b}}){ my $r=$t{$b}{$f}; print join("\t",$b,$f,@$r),"\n"; $u[$_]+=$r->[$_] for 0..2 } print join("\t",$b,'SUM',@u),"\n"; $all+=$u[0]; if($b!~/Tests|Generated/){ $s[$_]+=$u[$_] for 0..2 } }
print join("\t",'Total (without Tests and Generated)','ALL',@s),"\n"; print join("\t",'Every physical line','ALL',$all,'',''),"\n";
