#!/bin/sh
# Entry point inside the loopback-only OpenSSH fixture.
set -eu
mkdir -p /run/sshd /fixture /srv/e2e /gateway /approver
for app in gateway approver; do
    (cd "/$app" && tar xzf "/$app.tar.gz" --strip-components=1 && sha256sum -c SHA256SUMS)
done
cd /gateway
gateway=$(./sinapsi-sshgw version)
approver=$(/approver/sshgw-approver version)
echo "$gateway"
echo "$approver"
test "${gateway% rules_sha256=*}" = "sinapsi-sshgw $VERSION commit=$COMMIT"
test "$approver" = "sshgw-approver $VERSION commit=$COMMIT"
test "$gateway" = "$(SSHGW_RULES=rules/00-policy.txt:rules/10-text.txt:rules/20-system.txt:rules/30-services.txt ./sinapsi-sshgw version)"

/demo -test.run '^TestPrepareFixtures$'
adduser -D -s /fixture/ssh/shell fixture
passwd -d fixture >/dev/null
/usr/sbin/sshd.pam -f /fixture/ssh/sshd_config
export E2E_CORE=go
exec /demo -test.v -test.timeout=90s -test.run '^TestPackagedBatch$'
