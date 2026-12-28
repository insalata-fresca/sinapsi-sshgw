# Go

The container has Go 1.25.14 without network. Standard library only. `CGO_ENABLED=0`. Tests may use the testing and fuzzing of the standard toolchain. No `unsafe`, no `reflect` tricks, no generated tables of examples in the program.
