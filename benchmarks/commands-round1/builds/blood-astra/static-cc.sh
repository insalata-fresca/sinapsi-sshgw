#!/bin/sh
# Keep the Blood backend and runtime, asking clang to link libc statically.
exec clang -static "$@"
