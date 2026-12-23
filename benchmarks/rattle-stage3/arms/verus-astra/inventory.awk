BEGIN {FS="\""; OFS="\t";print "file","line","mode","item","verify.json_lines","section"}
FNR==NR {
    if ($2=="function" && $4 ~ /^gate_core::/) {
        name=substr($4,12)
        found[name]=(length(found[name]) ? found[name] "," : "") NR
    }
    if ($2 ~ /^gate_core::/ && NF==3) detail[substr($2,12)]=NR
    next
}
/^(pub (closed )?)?(spec |proof )?fn / {
    kind=($0 ~ /spec fn / ? "spec" : ($0 ~ /proof fn / ? "proof" : "exec"))
    name=$0; sub(/^.*fn /,"",name); sub(/\(.*/,"",name)
    if(name in found) print FILENAME,FNR,kind,"gate_core::" name,found[name],"function"
    else if(kind=="spec" && name in detail) print FILENAME,FNR,kind,"gate_core::" name,detail[name],"func-details"
    else {print FILENAME,FNR,kind,name,"missing"; err=1}
}
END {exit err}
