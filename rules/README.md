# Gateway rules

The built-in table has four files in [table](table/). The first supplies path policy. The others describe tools, options, arguments and effects. Read the [format and examples](../spec/table-format.md) before editing.

To add a tool, start with the four matching files for your version and append a fifth file with the new rows. Include sources, trials and examples. Check the complete set in the order it will be read:

```sh
go run ./cmd/table -check rules/table/00-policy.txt rules/table/10-text.txt rules/table/20-system.txt rules/table/30-services.txt demo.txt
export SSHGW_RULES=rules/table/00-policy.txt:rules/table/10-text.txt:rules/table/20-system.txt:rules/table/30-services.txt:demo.txt
./sinapsi-sshgw check
```

Set the site and server file variables first. `SSHGW_RULES` replaces the entire built-in set. Keep it under owner control. Startup checks the format and the complete table. Use `cmd/table -check` to run the examples too.

The gateway prints each file's SHA-256. The `tableId` hashes all bytes in order, including comments and line endings, with nothing between files. The complete table must fit in a 262144-byte body. Each command carries the rows for its verbs. Server lists also take space in the command body.

A row defines what can be asked. [Standing permissions](../spec/table-format.md#5-entries-for-writes-that-run-without-asking) live in each server's `writeRuns` and `uploadPaths`. Keep them narrow. A final argument pattern repeats for additional values. A pattern on a file says nothing about its content.

To return to the embedded set, unset `SSHGW_RULES`, check and restart.
