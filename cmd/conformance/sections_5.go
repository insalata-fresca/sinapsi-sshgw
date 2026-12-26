//go:build linux

package main

import "strings"

// Questions for section 5 of the specification: the net.

func sectionNet(s *set) {
	s.q = demo()
	net := func(w int) answer { return refuse(netRefused, 0, w) }
	yes := func(l ...string) {
		for _, w := range l {
			s.cmd("say '"+w+"'", reads)
		}
	}
	no := func(l ...string) {
		for _, w := range l {
			s.cmd("say '"+w+"'", net(1))
		}
	}

	s.in("5 candidates")
	no("/demo/keys/a", "a=/demo/keys/a", "a:/demo/keys/a", "a@/demo/keys/a", "=/demo/keys/a", "a=b=/demo/keys/a", "a=b:c@/demo/keys/a", "é=/demo/keys/a")
	no("/x=secret.txt", "/x:/demo/keys/a", "/x@demo/keys/a", "/x=a=secret.txt", "x/y=/z=x.pem") // a good path in front doesn't end the search
	yes("a,/demo/keys/a", "a/demo/keys/a", "a%/demo/keys/a", "a;/demo/keys/a", "a+/demo/keys/a", "a /demo/keys/a", "a#/demo/keys/a")
	no("secret.txt", "a=secret.txt", "a:secret.txt", "a@secret.txt", "a:b:secret.txt", "SECRET.TXT", "a=x/secret.txt")
	yes("asecret.txt", "secret.txt.", "secret.tx", "a,secret.txt", "a secret.txt")
	// Letters after one dash: from the third byte to the eighth.
	no("-asecret.txt", "-abcsecret.txt", "-abcdesecret.txt", "-abcdefsecret.txt", "-Asecret.txt", "-Zzsecret.txt")
	yes("-secret.txt", "-abcdefgsecret.txt", "-1secret.txt", "-a1secret.txt", "-ab1secret.txt", "--secret.txt", "--asecret.txt", "asecret.txt", "-_secret.txt", "-ésecret.txt", "- secret.txt")
	no("--a=secret.txt", "-1=secret.txt", "-abcdefgh=secret.txt", "-ax/secret.txt")
	// After a dash, at the first "/".
	no("-1/demo/keys/a", "--/demo/keys/a", "-abcdefghi/demo/keys/a", "--x/demo/keys/a", "-/demo/keys/a", "-1,/demo/keys/a", "-a//demo/keys/a", "--x//demo/keys/a")
	yes("-1x/y/demo/keys/a", "x-1/demo/keys/a", "--x/y/demo/keys/a")
	// "//" after ":" is the address of a URL.
	yes("http://demo/keys/a", "x://demo/keys/a", "-x://demo/keys/a", "--x://demo/keys/a", "a=b://demo/keys/a", "://demo/keys/a", ":///srv/a")
	no("http:///demo/keys/a", "x:////demo/keys/a", "x=//demo/keys/a", "x@//demo/keys/a", "//demo/keys/a", "-x:///demo/keys/a", "a://b=/demo/keys/a", "a://b:/demo/keys/a", "a://b@/demo/keys/a", "-ab:///demo/keys/a")
	yes("a=://secret.tx", "a://secret.txt.demo/")
	no("a://secret.txt/") // the word itself is a candidate, and cleaned it is a:/secret.txt
	// An empty suffix is no candidate.
	all := s.q
	all.Policy = lists(map[int][]string{pPROTECTED: {"**"}})
	all.Command = "say '' \"\""
	s.ask(all, reads)
	all.Command = "say"
	s.ask(all, reads)
	all.Command = "say '' a"
	s.ask(all, net(2))
	all.Policy = lists(map[int][]string{pPROTECTED: {"/~/"}})
	all.Command = "say '' = a: b@"
	s.ask(all, reads)
	// At most 64 candidates.
	limit := func(w int) answer { return refuse(netLimit, 0, w) }
	eq := func(n int) string { return strings.Repeat("=", n) }
	yes(eq(64), eq(63)+"x", "a"+eq(63)+"x", "a"+strings.Repeat(":", 63)+"x", strings.Repeat("@", 64))
	s.all(limit(1), "say "+eq(65), "say "+eq(64)+"x", "say a"+eq(64)+"x", "say "+strings.Repeat("@:", 32)+"a", "say "+strings.Repeat("=", 200))
	yes("-a/" + eq(62) + "x")                                 // the third byte is also the first "/", and counts once
	s.cmd("say -a/"+eq(63)+"x", limit(1))                     //
	yes("-ab/" + eq(61) + "x")                                // 0, 2, 3 and 61 more
	s.cmd("say -ab/"+eq(62)+"x", limit(1))                    //
	yes("-abcdefg/"+eq(56)+"x", "a://"+eq(63)+"x")            // 0, 2 to 7, the "/" and 56 more
	s.cmd("say -abcdefg/"+eq(57)+"x", limit(1))               //
	s.cmd("say a:///"+eq(63)+"x", limit(1))                   // "///" does count
	yes("--/"+eq(62)+"x", "--"+eq(63)+"x", "-abc"+eq(60)+"x") // no letters after two dashes. 0, 2, 3, 4 and 60 more, "-abc=" isn't letters only
	// Which word, and which of the two codes.
	s.cmd("say secret.txt "+eq(65), net(1))
	s.cmd("say "+eq(65)+" secret.txt", limit(1))
	s.cmd("say secret.txt"+eq(65), limit(1))
	s.cmd("say a b "+eq(64)+" secret.txt "+eq(65), net(4))
	s.cmd("say "+repeated(254, "a", " ")+" secret.txt", net(255))
	s.cmd("say a|say b;say c d secret.txt", refuse(netRefused, 2, 3))
	s.cmd(repeated(15, "say a", ";")+";say b secret.txt", refuse(netRefused, 15, 2))
	// Word 0 isn't judged. The net doesn't ask the table.
	s.cmd("secret.txt", refuse(unknownVerb, 0, 0))
	s.cmd("/demo/keys/say a", refuse(verbDirectory, 0, 0))
	s.cmd("nope secret.txt", net(1))
	s.cmd("/x/say a secret.txt", net(2))
	s.cmd("show --nope a b c d e secret.txt", net(7))
	s.cmd("kword secret.txt", net(1))
	s.cmd("wipe secret.txt", net(1))

	s.in("5 judgement")
	// With "/" in front: EVAL.
	no("/a*", "/a?", "/a[", "/a]", "/..", "/a/../..", "/x=/*", "/demo/log/../keys/x", "/demo/keys/../x", "/x/private/y", "/demo/closed/x", "/srv/x.pem", "a=/a*", "-x/..")
	yes("/", "/demo/keys", "/demo/keys2/a", "/a/..", "/x/private/open/y", "/demo/closed/open", "/demo/keys/public.pem", "/DEMO/keys/public.PEM", "/demo/x/../y", "//", "/x/private/../y", "/srv/x.pe")
	no("/demo/keys//public.pem/", "/demo/keys/./public.pem")
	// Without any "/": a name in some folder.
	yes("keys", "a*", "..", ".", "*", "x.pe", "private", "~", "a?b", "[x]")
	no("x.pem", ".pem", "X.PEM")
	n := s.q
	try := func(l policy, w string, a answer) {
		n.Policy = l
		n.Command = "say '" + w + "'"
		s.ask(n, a)
	}
	glob := func(g string) policy { return lists(map[int][]string{pPROTECTED: {g}}) }
	try(glob("/*/name"), "name", net(1))
	try(glob("/~/name"), "name", net(1))
	try(glob("/name"), "name", reads)
	try(glob("name"), "name", reads)
	try(glob("/x/name"), "name", reads)
	try(glob("/"), "..", net(1))
	try(glob("/~"), ".", net(1))
	try(glob("/~/."), ".", net(1))
	try(glob("/~/.."), "..", net(1))
	try(lists(map[int][]string{pPROTECTED: {"**/name"}, pSAFE: {"/~/name"}}), "name", reads)
	try(lists(map[int][]string{pGLOBALDENY: {"**/name"}}), "name", net(1))
	try(lists(map[int][]string{pDENY: {"**/name"}}), "name", net(1))
	try(lists(map[int][]string{pGLOBALDENY: {"**/name"}, pOVERRIDE: {"/~/*"}}), "name", reads)
	try(lists(map[int][]string{pDENY: {"**/name"}, pOVERRIDE: {"/~/*"}}), "name", reads)
	try(lists(map[int][]string{pPROTECTED: {"**/name"}, pOVERRIDE: {"**"}}), "name", net(1))
	// With a "/" somewhere else.
	no("demo/keys/a", "./secret.txt", "../secret.txt", "../../demo/keys/a", "./.././demo/keys/a", ".//demo/keys/a", "a/../demo/keys/b", "./a/../demo/keys/b", "x/.hidden/y", "x/.hidden/../y", "x/.hidden/", "x/private/y", "a=demo/keys/a", "../../../../../../demo/keys/a", "demo//keys/./a", "demo/keys/../keys/a", "demo/keys/../../x", "..//demo/keys/a", "demo/closed/a")
	yes("x/demo/keys/a", ".../demo/keys/a", ".x/demo/keys/a", "x/private/../y", "x/private/open/y", "demo/keys", "./", "../", "../..", "a/*", "demo/closed/open", "demo/keys/public.pem", "x/..", "demo/log/..x")
	try(glob("/"), "./", net(1))
	try(glob("/"), "../../", net(1))
	try(glob("/"), "../..", net(1)) // "../" goes, ".." stays, and "/.." is "/"
	try(glob("/"), "a/..", net(1))
	try(glob("/x/y/"), "x/y/", net(1))
	try(glob("/x/./y"), "x/./y", net(1))
	try(glob("/./x/y"), "./x/y", reads)
	try(glob("/x/./y"), "./x/./y", net(1))
	try(glob("/x/./y"), ".././../x/./y", net(1))
	try(lists(map[int][]string{pGLOBALDENY: {"/x/./y"}}), "x/./y", reads) // only protected is asked with the name as it stands
	try(lists(map[int][]string{pDENY: {"/x/y"}}), "x/./y", net(1))
	// The allowlist counts for a name with "/" in front only.
	some := lists(map[int][]string{pALLOW: {"/data/**"}, pDENY: {"/data/x", "**/bad"}, pOVERRIDE: {"/data/**"}, pGLOBALDENY: {"**/gone"}})
	try(some, "/data/a", reads)
	try(some, "/other", net(1))
	try(some, "/data/x", net(1))
	try(some, "/data/gone", reads)
	try(some, "other", reads)
	try(some, "data/x", reads)
	try(some, "gone", net(1))
	try(some, "x/bad", net(1))
	// The last candidate, the last glob.
	try(lists(map[int][]string{pDENY: plus(make([]string, 1023), "**/name")}), "a=b=c:name", net(1))

	s.in("5 with a folder")
	s.q.Directory = "/demo"
	no("keys/a", "./keys/a", "a=keys/a", "-fkeys/a", "x/../keys/a", "keys//a", "closed/x", "private/x", "../demo/keys/a", "log/../keys/x", "secret.txt", "keys/public.pem")
	yes("keys", "closed", "closed/open", "/keys/a", "../keys/a", "x", "", "//keys/a", "http://keys/a", "../..", "../../../..")
	s.q.Directory = "/srv"
	yes("keys/a", "../srv/x")
	no("../demo/keys/a", "demo/keys/a", "x.pem")
	f := func(dir string, l policy, w string, a answer) {
		n.Directory = dir
		try(l, w, a)
	}
	f("/a/b", glob("/a/b/name"), "name", net(1))
	f("/a/b", glob("/a/b/name"), "x=name", net(1))
	f("/a/b", glob("/a/b/name"), "/name", reads)
	f("/a/b", glob("/a/name"), "../name", net(1))
	f("/a/b", glob("/a/b/../name"), "../name", net(1))
	f("/a/b", glob("/a/b/."), ".", net(1))
	f("/a/b", glob("/a"), "..", net(1))
	f("/a/b", glob("/name"), "name", reads)
	f("/", glob("/name"), "name", net(1))
	f("/", glob("//name"), "name", net(1))
	f("/a", lists(map[int][]string{pDENY: {"/a/*"}, pOVERRIDE: {"/a/x"}}), "x", reads)
	f("/a", lists(map[int][]string{pDENY: {"/a/*"}, pOVERRIDE: {"/a/x"}}), "y", net(1))
	f("/a", lists(map[int][]string{pALLOW: {"/data/**"}}), "x", reads)
}
