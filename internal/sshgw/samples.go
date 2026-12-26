package sshgw

import (
	"slices"
	"strings"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func sampleValue(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t\r\n'\"\x60\\$;|&(){}[]<>!#~*?") {
		return value
	}
	if strings.Contains(value, "'") && !strings.ContainsAny(value, "\"\\$\x60") {
		return `"` + value + `"`
	}
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

// The options form a set. Values follow the order of words in the command.
// Try a few spellings, never more than six. Only the core can confirm one.
// None of these commands goes to a transport.
func sampleCommands(run v.RunEntry, table v.Table) []string {
	var row v.Node
	for _, n := range table.Nodes {
		if slices.Equal(n.Path, run.Words) {
			row = n
			break
		}
	}
	var opts []v.Option
	for _, name := range run.Options {
		for _, o := range row.Options {
			if o.Name == name && !slices.ContainsFunc(opts, func(prev v.Option) bool { return prev.Name == name }) {
				opts = append(opts, o)
			}
		}
	}
	var samples []string
	add := func(options []v.Option, optional, operandFirst bool) {
		words := slices.Clone(run.Words)
		args := run.Args
		if operandFirst && len(args) > 0 {
			words = append(words, sampleValue(args[0]))
			args = args[1:]
		}
		for _, o := range options {
			word := o.Name
			if len(args) > 0 && o.Mode != v.None && (o.Mode != v.Optional || optional) {
				if o.Mode == v.Separate || o.Mode == v.Either {
					words = append(words, word)
					word = ""
				} else if strings.HasPrefix(word, "--") {
					word += "="
				}
				word += sampleValue(args[0])
				args = args[1:]
			}
			words = append(words, word)
		}
		for _, arg := range args {
			words = append(words, sampleValue(arg))
		}
		if len(opts) == 0 && len(args) == 1 && row.Min == 2 {
			words = append(words, sampleValue(args[0]))
		}
		cmd := strings.Join(words, " ")
		if !slices.Contains(samples, cmd) {
			samples = append(samples, cmd)
		}
	}
	for range 2 {
		add(opts, false, false)
		add(opts, true, false)
		if row.Flags&v.Interleave != 0 && len(opts) > 0 {
			add(opts, false, true)
		}
		for i, o := range opts {
			if o.Flags&v.Repeatable != 0 && o.Mode != v.None {
				add(slices.Insert(slices.Clone(opts), i, o), false, false)
				break
			}
		}
		if len(opts) < 2 {
			break
		}
		slices.Reverse(opts)
	}
	return samples[:min(6, len(samples))]
}
