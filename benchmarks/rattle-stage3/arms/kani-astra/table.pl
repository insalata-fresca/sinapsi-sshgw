use strict;
use warnings;
print "pub fn fold(x:u16)->u16 { match x {\n";
my $n=0;
while (<>) {
 die "invalid row" unless /^([0-9A-F]{4})\t([0-9A-F]{4})$/;
 print "    0x$1 => 0x$2,\n";
 ++$n;
}
die "row count" unless $n==1172;
print "    _ => x,\n}}\n";
