#!/usr/bin/perl
# Brings the line numbers in CLAIMS.md and SPECMAP.md up to date: `name` file.rs:N points to the item `name`.
use strict; use warnings; my %at; my $bad=0;
for my $f (glob 'core/*.rs'){ my($b)=$f=~m{core/(\w+\.rs)}; open my $h,'<',$f or die; while(<$h>){ $at{"$b $1"}//=$. if /^\s*(?:pub )?(?:open )?(?:proof |spec )?(?:fn|enum|struct) (\w+)/; } }
sub line { my($n,$f)=@_; my $l=$at{"$f $n"}; unless($l){ print "no item $n in $f\n"; $bad=1 } $l//0 }
for my $f ('SPECMAP.md','CLAIMS.md'){ open my $h,'<',$f or die; my @l=<$h>; close $h;
  for(@l){ s/`(\w+)` (\w+\.rs):\d+/"`$1` $2:".line($1,$2)/ge;
    if($f eq 'CLAIMS.md' && /^\| `L[234]`|^\| Response/){ my($n)=/`(theorem_\w+)`/; $n//='handle'; s{core/(\w+\.rs):\d+}{"core/$1:".line($n,$1)}e; } }
  open $h,'>',$f or die; print $h @l; }
exit $bad;
